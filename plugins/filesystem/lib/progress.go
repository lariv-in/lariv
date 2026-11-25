package lib

import (
	"archive/zip"
	"bytes"
	"io"
	"sync"
	"time"

	"github.com/google/uuid"
	extract "github.com/hashicorp/go-extract"
)

// Phases of an archive import, as the event stream reports them.
const (
	phaseExtracting = "extracting"
	phaseCommitting = "committing"
	phaseDone       = "done"
	phaseFailed     = "failed"
)

const (
	// progressInterval and progressStep throttle extraction events. An event is sent when this much
	// time has passed or the percentage has moved by progressStep, whichever comes first.
	progressInterval = 100 * time.Millisecond
	progressStep     = 1
	// progressGrace is how long a finished or abandoned job stays in the hub, so a late subscriber
	// still sees the final event.
	progressGrace = 30 * time.Second
)

// archiveProgress is one event on the import's progress stream. ArchiveBytes counts the archive
// bytes consumed so far, out of ArchiveTotal.
type archiveProgress struct {
	Phase          string                 `json:"phase"`
	ArchiveBytes   int64                  `json:"archive_bytes"`
	ArchiveTotal   int64                  `json:"archive_total"`
	Entries        int64                  `json:"entries"`
	ExtractedBytes int64                  `json:"extracted_bytes"`
	Error          string                 `json:"error,omitempty"`
	Telemetry      *extract.TelemetryData `json:"telemetry,omitempty"`
}

// archiveMeter turns extraction callbacks into archiveProgress events. A zip reports the
// compressed size of each entry as it is staged. Any other format reports the bytes its
// decompressor has read from the archive.
type archiveMeter struct {
	publish   func(archiveProgress)
	total     int64
	zipSizes  map[string]int64 // zip only: compressed size per entry, keyed by clean path
	input     *meteredInput    // non-zip only
	consumed  int64            // zip only: running sum of entry sizes
	entries   int64
	extracted int64
	lastEmit  time.Time
	lastPct   int64
}

func newArchiveMeter(archive []byte, publish func(archiveProgress)) *archiveMeter {
	return &archiveMeter{publish: publish, total: int64(len(archive))}
}

// source returns the reader go-extract should unpack. A zip keeps its random access, so
// go-extract does not read the whole archive ahead of extraction. Anything else is wrapped in a
// meter.
func (m *archiveMeter) source(archive []byte) io.Reader {
	if sizes, ok := zipEntrySizes(archive); ok {
		m.zipSizes = sizes
		return bytes.NewReader(archive)
	}
	m.input = &meteredInput{src: bytes.NewReader(archive)}
	return m.input
}

// entryStaged records one entry that go-extract has finished. size is the number of content bytes
// the entry wrote.
func (m *archiveMeter) entryStaged(key string, size int64) {
	m.entries++
	m.extracted += size
	if m.zipSizes != nil {
		m.consumed += m.zipSizes[key]
	}
	m.report(false)
}

// consumedBytes is the archive progress so far, never more than the archive size.
func (m *archiveMeter) consumedBytes() int64 {
	consumed := m.consumed
	if m.input != nil {
		consumed = m.input.read
	}
	if consumed > m.total {
		return m.total
	}
	return consumed
}

func (m *archiveMeter) snapshot(phase string) archiveProgress {
	return archiveProgress{
		Phase:          phase,
		ArchiveBytes:   m.consumedBytes(),
		ArchiveTotal:   m.total,
		Entries:        m.entries,
		ExtractedBytes: m.extracted,
	}
}

// report publishes an extraction event, unless one was sent recently and the percentage has not
// moved much. force bypasses the throttle.
func (m *archiveMeter) report(force bool) {
	if m.publish == nil {
		return
	}
	now := time.Now()
	pct := percentOf(m.consumedBytes(), m.total)
	if !force && now.Sub(m.lastEmit) < progressInterval && pct-m.lastPct < progressStep {
		return
	}
	m.lastEmit, m.lastPct = now, pct
	m.publish(m.snapshot(phaseExtracting))
}

func (m *archiveMeter) phase(name string) {
	if m.publish != nil {
		m.publish(m.snapshot(name))
	}
}

func (m *archiveMeter) done(telemetry extract.TelemetryData) {
	if m.publish == nil {
		return
	}
	ev := m.snapshot(phaseDone)
	ev.ArchiveBytes = m.total
	ev.Telemetry = &telemetry
	m.publish(ev)
}

func (m *archiveMeter) fail(err error) {
	if m.publish == nil {
		return
	}
	ev := m.snapshot(phaseFailed)
	ev.Error = messageFor(err)
	m.publish(ev)
}

func percentOf(part, whole int64) int64 {
	if whole <= 0 {
		return 0
	}
	return part * 100 / whole
}

// zipEntrySizes returns the compressed size of every entry in a zip, keyed by clean path. ok is
// false when archive is not a zip.
func zipEntrySizes(archive []byte) (map[string]int64, bool) {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, false
	}
	sizes := make(map[string]int64, len(reader.File))
	for _, f := range reader.File {
		sizes[archiveKey(f.Name)] = int64(f.CompressedSize64)
	}
	return sizes, true
}

// meteredInput counts the bytes a decompressor reads from a non-zip archive. ReadAt and Seek pass
// through uncounted, so formats that need random access still get a ReaderAt and go-extract does
// not read the whole archive ahead.
type meteredInput struct {
	src  *bytes.Reader
	read int64
}

func (m *meteredInput) Read(p []byte) (int, error) {
	n, err := m.src.Read(p)
	m.read += int64(n)
	return n, err
}

func (m *meteredInput) ReadAt(p []byte, off int64) (int, error) {
	return m.src.ReadAt(p, off)
}

func (m *meteredInput) Seek(offset int64, whence int) (int64, error) {
	return m.src.Seek(offset, whence)
}

// progressHub keeps the latest progress of each import, keyed by the progress_id the upload form
// carries. The upload and the event stream can arrive in either order. Whichever comes first
// creates the job, and both must come from the same user.
type progressHub struct {
	mu   sync.Mutex
	jobs map[string]*progressJob
}

type progressJob struct {
	owner    int64
	seq      int64
	latest   archiveProgress
	finished bool
	subs     map[*progressSubscriber]struct{}
}

// progressSubscriber receives the latest event of a job. Events it has not sent yet are coalesced,
// so a slow reader sees the newest state and never a backlog.
type progressSubscriber struct {
	hub     *progressHub
	job     *progressJob
	wake    chan struct{} // capacity 1
	lastSeq int64
}

func newProgressHub() *progressHub {
	return &progressHub{jobs: map[string]*progressJob{}}
}

// validProgressID reports whether id is a UUID, the only shape the server issues.
func validProgressID(id string) bool {
	_, err := uuid.Parse(id)
	return err == nil
}

// publisher returns the callback that records events for id. It returns nil when the hub is
// missing or id is not a UUID, so the import runs without progress.
func (h *progressHub) publisher(id string, owner int64) func(archiveProgress) {
	if h == nil || !validProgressID(id) {
		return nil
	}
	return func(ev archiveProgress) { h.publish(id, owner, ev) }
}

// publish stores ev as the job's latest event and wakes its subscribers. Events from a user who
// does not own the job are dropped.
func (h *progressHub) publish(id string, owner int64, ev archiveProgress) {
	h.mu.Lock()
	defer h.mu.Unlock()
	job := h.jobLocked(id, owner)
	if job == nil {
		return
	}
	job.seq++
	job.latest = ev
	if ev.Phase == phaseDone || ev.Phase == phaseFailed {
		job.finished = true
		time.AfterFunc(progressGrace, func() { h.remove(id, job) })
	}
	for sub := range job.subs {
		sub.poke()
	}
}

// subscribe attaches a reader to the job for id, creating the job if needed. It returns false when
// the job belongs to another user. The returned function detaches the reader.
func (h *progressHub) subscribe(id string, owner int64) (*progressSubscriber, func(), bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	job := h.jobLocked(id, owner)
	if job == nil {
		return nil, nil, false
	}
	sub := &progressSubscriber{hub: h, job: job, wake: make(chan struct{}, 1)}
	job.subs[sub] = struct{}{}
	if job.seq > 0 {
		sub.poke()
	}
	unsubscribe := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(job.subs, sub)
		if len(job.subs) == 0 {
			time.AfterFunc(progressGrace, func() { h.remove(id, job) })
		}
	}
	return sub, unsubscribe, true
}

// jobLocked returns the job for id, creating it for owner. It returns nil when the job exists for a
// different owner. The caller must hold h.mu.
func (h *progressHub) jobLocked(id string, owner int64) *progressJob {
	job, ok := h.jobs[id]
	if !ok {
		job = &progressJob{owner: owner, subs: map[*progressSubscriber]struct{}{}}
		h.jobs[id] = job
	}
	if job.owner != owner {
		return nil
	}
	return job
}

// remove drops job from the hub, unless the id has since been reused by a new job.
func (h *progressHub) remove(id string, job *progressJob) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.jobs[id] == job && len(job.subs) == 0 {
		delete(h.jobs, id)
	}
}

func (s *progressSubscriber) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// next returns the newest event that has not been sent yet. ok is false when nothing is new.
// finished is true when that event ends the import.
func (s *progressSubscriber) next() (ev archiveProgress, ok bool, finished bool) {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	if s.job.seq == s.lastSeq {
		return archiveProgress{}, false, false
	}
	s.lastSeq = s.job.seq
	return s.job.latest, true, s.job.finished
}

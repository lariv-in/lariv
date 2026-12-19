package lib

import (
	"archive/zip"
	"bytes"
	"io"
	"sync"
	"time"

	"github.com/google/uuid"
	extract "github.com/hashicorp/go-extract"
	syncLib "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
)

const (
	phaseExtracting = "extracting"
	phaseSyncing    = "syncing"
	phaseDone       = "done"
	phaseFailed     = "failed"
)

const (
	progressInterval = 100 * time.Millisecond
	progressStep     = 1
	progressGrace    = 30 * time.Second
)

// archiveProgress is one event on the sync's progress stream.
type archiveProgress struct {
	Phase          string                 `json:"phase"`
	ArchiveBytes   int64                  `json:"archive_bytes"`
	ArchiveTotal   int64                  `json:"archive_total"`
	Entries        int64                  `json:"entries"`
	ExtractedBytes int64                  `json:"extracted_bytes"`
	SyncProcessed  int64                  `json:"sync_processed,omitempty"`
	SyncTotal      int64                  `json:"sync_total,omitempty"`
	SyncPath       string                 `json:"sync_path,omitempty"`
	Error          string                 `json:"error,omitempty"`
	Telemetry      *extract.TelemetryData `json:"telemetry,omitempty"`
}

// archiveMeter tracks extraction and sync progress, throttling extraction events
// to at most once per progressInterval unless progress advances by progressStep percent.
type archiveMeter struct {
	publish   func(archiveProgress)
	total     int64
	zipSizes  map[string]int64
	input     *meteredInput
	consumed  int64
	entries   int64
	extracted int64
	lastEmit  time.Time
	lastPct   int64
}

func newArchiveMeter(archive []byte, publish func(archiveProgress)) *archiveMeter {
	return &archiveMeter{publish: publish, total: int64(len(archive))}
}

// source returns an io.Reader for go-extract: for zip archives it records per-entry
// compressed sizes because zip readers seek randomly rather than reading sequentially.
func (m *archiveMeter) source(archive []byte) io.Reader {
	if sizes, ok := zipEntrySizes(archive); ok {
		m.zipSizes = sizes
		return bytes.NewReader(archive)
	}
	m.input = &meteredInput{src: bytes.NewReader(archive)}
	return m.input
}

func (m *archiveMeter) entryStaged(key string, size int64) {
	m.entries++
	m.extracted += size
	if m.zipSizes != nil {
		m.consumed += m.zipSizes[key]
	}
	m.report(false)
}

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

func (m *archiveMeter) syncProgress(ev syncLib.ProgressEvent) {
	if m.publish == nil {
		return
	}
	snap := m.snapshot(phaseSyncing)
	snap.SyncProcessed = ev.Processed
	snap.SyncTotal = ev.Total
	snap.SyncPath = ev.Path
	m.publish(snap)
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

// progressHub coordinates in-memory SSE progress streams keyed by UUID and scoped
// to the initiating user's ID. Finished or drained jobs linger for progressGrace (30s)
// so late subscribers and producers can still meet.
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

type progressSubscriber struct {
	hub     *progressHub
	job     *progressJob
	wake    chan struct{}
	lastSeq int64
}

func newProgressHub() *progressHub {
	return &progressHub{jobs: map[string]*progressJob{}}
}

func validProgressID(id string) bool {
	_, err := uuid.Parse(id)
	return err == nil
}

func (h *progressHub) publisher(id string, owner int64) func(archiveProgress) {
	if h == nil || !validProgressID(id) {
		return nil
	}
	return func(ev archiveProgress) { h.publish(id, owner, ev) }
}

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

// jobLocked returns or creates the job for id if owner matches; returns nil when
// a different user attempts to access an existing job ID.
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

func (s *progressSubscriber) next() (ev archiveProgress, ok bool, finished bool) {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	if s.job.seq == s.lastSeq {
		return archiveProgress{}, false, false
	}
	s.lastSeq = s.job.seq
	return s.job.latest, true, s.job.finished
}

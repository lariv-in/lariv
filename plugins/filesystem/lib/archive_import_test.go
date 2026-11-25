package lib

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type tarItem struct {
	name     string
	mode     int64
	body     string
	typeflag byte
	link     string
}

// tarGzBytes builds a gzip-compressed tar from items.
func tarGzBytes(t *testing.T, items []tarItem) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, it := range items {
		typeflag := it.typeflag
		if typeflag == 0 {
			typeflag = tar.TypeReg
		}
		h := &tar.Header{Name: it.name, Mode: it.mode, Typeflag: typeflag, Linkname: it.link}
		if typeflag == tar.TypeReg {
			h.Size = int64(len(it.body))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if typeflag == tar.TypeReg {
			if _, err := io.WriteString(tw, it.body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type zipItem struct {
	name string
	// mode is applied with SetMode, which marks the entry as unix. Zero leaves the entry as a
	// non-unix one, which Go reads back as 0666 for files and 0777 for folders.
	mode fs.FileMode
	body string
}

// zipBytes builds a zip archive from items, in order.
func zipBytes(t *testing.T, items []zipItem) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, it := range items {
		h := &zip.FileHeader{Name: it.name, Method: zip.Deflate}
		if it.mode != 0 {
			h.SetMode(it.mode)
		}
		dst, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(it.name, "/") {
			if _, err := io.WriteString(dst, it.body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// stageArchive runs go-extract over archive into a fresh archiveTarget, without touching the
// database. The target holds the staged entries.
func stageArchive(t *testing.T, archive []byte, publish func(archiveProgress)) (*archiveTarget, ArchiveResult, error) {
	t.Helper()
	store, err := NewLocalFilestore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	meter := newArchiveMeter(archive, publish)
	target := newArchiveTarget(context.Background(), store, nil, nil, meter)
	result, err := unpackArchive(context.Background(), target, archive, meter)
	return target, result, err
}

func TestArchivePermissionDefaults(t *testing.T) {
	cases := []struct {
		name  string
		mode  fs.FileMode
		isDir bool
		want  Permissions
	}{
		{"non-unix file gets 0644", 0o666, false, ForFile()},
		{"non-unix folder gets 0755", 0o777, true, ForDirectory()},
		{"file keeps its bits", 0o640, false, UserRead | UserWrite | RoleRead},
		{"folder keeps its bits", 0o750, true, UserRead | UserWrite | UserExecute | RoleRead | RoleExecute},
		{"group and other bits map to role and other", 0o054, false, RoleRead | RoleExecute | OtherRead},
		{"owner-only executable", 0o700, false, UserRead | UserWrite | UserExecute},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := archivePermissions(tc.mode, tc.isDir); got != tc.want {
				t.Fatalf("archivePermissions(%o, dir=%v) = %b, want %b", tc.mode, tc.isDir, got, tc.want)
			}
		})
	}
}

func TestArchiveKeyAndBareName(t *testing.T) {
	keys := map[string]string{
		"docs/a.txt":   "docs/a.txt",
		"./docs/":      "docs",
		"/docs/a.txt":  "docs/a.txt",
		"docs/../x":    "x",
		"":             "",
		".":            "",
		`dir\file.txt`: `dir\file.txt`,
	}
	for in, want := range keys {
		if got := archiveKey(in); got != want {
			t.Errorf("archiveKey(%q) = %q, want %q", in, got, want)
		}
	}

	names := map[string]string{
		"notes.txt.gz": "notes.txt",
		"DATA.TXT.GZ":  "DATA.TXT",
		"report.xz":    "report",
		"plain":        "plain",
		"dir/x.bz2":    "x",
		".gz":          "decompressed",
	}
	for in, want := range names {
		if got := bareStreamName(in); got != want {
			t.Errorf("bareStreamName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTarImportStagesModesAndSkipsSymlinks(t *testing.T) {
	archive := tarGzBytes(t, []tarItem{
		{name: "docs/", typeflag: tar.TypeDir, mode: 0o750},
		{name: "docs/a.txt", mode: 0o640, body: "hello"},
		{name: "docs/run.sh", mode: 0o755, body: "echo"},
		{name: "docs/link", typeflag: tar.TypeSymlink, link: "a.txt", mode: 0o777},
	})
	target, result, err := stageArchive(t, archive, nil)
	if err != nil {
		t.Fatalf("unpack: %v", err)
	}
	if _, ok := target.entries["docs/link"]; ok {
		t.Fatal("a denied symlink must not be staged")
	}
	if result.Telemetry.UnsupportedFiles != 1 {
		t.Fatalf("symlink should count as unsupported, telemetry = %+v", result.Telemetry)
	}
	if result.Format == "" {
		t.Fatal("format should come from telemetry")
	}
	if got := target.entries["docs"]; got == nil || !got.isDir || got.mode != 0o750 {
		t.Fatalf("docs folder = %+v, want a 0750 folder", got)
	}
	if got := target.entries["docs/a.txt"]; got == nil || got.mode != 0o640 || got.blob == "" {
		t.Fatalf("a.txt = %+v, want mode 0640 with a stored blob", got)
	}
	if got := target.entries["docs/run.sh"]; got == nil || got.mode != 0o755 {
		t.Fatalf("run.sh = %+v, want mode 0755", got)
	}
	if len(target.blobs) != 2 {
		t.Fatalf("blobs written = %d, want one per file", len(target.blobs))
	}
}

func TestZipImportNormalizesNonUnixModes(t *testing.T) {
	archive := zipBytes(t, []zipItem{
		{name: "pkg/"},                     // non-unix folder: 0777
		{name: "pkg/loose.txt", body: "x"}, // non-unix file: 0666
		{name: "pkg/tool", mode: 0o755, body: "bin"},
	})
	target, _, err := stageArchive(t, archive, nil)
	if err != nil {
		t.Fatalf("unpack: %v", err)
	}
	rows, err := target.plan(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	perms := map[string]Permissions{}
	for _, r := range rows {
		perms[r.path] = r.perms
	}
	if got := perms[archivePath(t, "pkg", "loose.txt")]; got != ForFile() {
		t.Fatalf("loose.txt perms = %b, want the 0644 default %b", got, ForFile())
	}
	if got := perms[archivePath(t, "pkg")]; got != ForDirectory() {
		t.Fatalf("pkg perms = %b, want the 0755 default %b", got, ForDirectory())
	}
	if got := perms[archivePath(t, "pkg", "tool")]; got != UserRead|UserWrite|UserExecute|RoleRead|RoleExecute|OtherRead|OtherExec {
		t.Fatalf("tool perms = %b, want 0755 bits", got)
	}
}

func TestBareCompressedFileTakesUploadName(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := io.WriteString(gz, "hello"); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	target, _, err := stageArchive(t, buf.Bytes(), nil)
	if err != nil {
		t.Fatalf("unpack: %v", err)
	}
	rows, err := target.plan(nil, bareStreamName("notes.txt.gz"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if want := archivePath(t, "notes.txt"); rows[0].path != want {
		t.Fatalf("row path = %q, want %q", rows[0].path, want)
	}
	if rows[0].perms != ForFile() {
		t.Fatalf("bare file perms = %b, want ForFile", rows[0].perms)
	}
}

func TestBadArchiveNamesAreReported(t *testing.T) {
	archive := zipBytes(t, []zipItem{
		{name: "a.txt", body: "one"},
		{name: "a.txt", body: "two"},
	})
	_, _, err := stageArchive(t, archive, nil)
	if err == nil || !strings.Contains(err.Error(), "more than once") {
		t.Fatalf("duplicate entries should fail with a clear message, got %v", err)
	}
}

func TestMeterCountsZipCompressedBytes(t *testing.T) {
	archive := zipBytes(t, []zipItem{
		{name: "one.txt", mode: 0o644, body: strings.Repeat("a", 500)},
		{name: "two.txt", mode: 0o644, body: strings.Repeat("b", 500)},
	})
	target, _, err := stageArchive(t, archive, nil)
	if err != nil {
		t.Fatalf("unpack: %v", err)
	}
	if target.err != nil {
		t.Fatal(target.err)
	}
	meter := newArchiveMeter(archive, nil)
	meter.source(archive)
	if _, ok := zipEntrySizes(archive); !ok {
		t.Fatal("zip archive should report entry sizes")
	}
	sizes, _ := zipEntrySizes(archive)
	if sizes["one.txt"] == 0 || sizes["two.txt"] == 0 {
		t.Fatalf("entry sizes = %v", sizes)
	}
	meter.entryStaged("one.txt", 500)
	if meter.consumedBytes() != sizes["one.txt"] {
		t.Fatalf("consumed = %d, want the compressed size of one.txt %d", meter.consumedBytes(), sizes["one.txt"])
	}
}

func TestPercentOf(t *testing.T) {
	if got := percentOf(50, 200); got != 25 {
		t.Fatalf("percentOf(50, 200) = %d", got)
	}
	if got := percentOf(5, 0); got != 0 {
		t.Fatalf("percentOf with zero total = %d, want 0", got)
	}
}

// archivePath is the ltree path of the node a set of names creates at the import root.
func archivePath(t *testing.T, names ...string) string {
	t.Helper()
	path := ""
	for _, name := range names {
		label, err := EncodeLabel(name)
		if err != nil {
			t.Fatal(err)
		}
		path = JoinPath(path, label)
	}
	return path
}

func TestMeterThrottlesEvents(t *testing.T) {
	var got []archiveProgress
	archive := make([]byte, 1000)
	m := newArchiveMeter(archive, func(ev archiveProgress) { got = append(got, ev) })
	m.report(true)
	if len(got) != 1 {
		t.Fatalf("forced report: %d events", len(got))
	}
	m.consumed = 5 // under 1%, and no time has passed
	m.report(false)
	if len(got) != 1 {
		t.Fatalf("a sub-percent move inside the interval should not publish: %d events", len(got))
	}
	m.consumed = 10 // 1%
	m.report(false)
	if len(got) != 2 {
		t.Fatalf("a 1%% move should publish: %d events", len(got))
	}
	m.lastEmit = time.Now().Add(-time.Second)
	m.report(false)
	if len(got) != 3 {
		t.Fatalf("elapsed interval should publish even without a move: %d events", len(got))
	}
	m.consumed = 5000 // over the archive size: capped
	if m.consumedBytes() != 1000 {
		t.Fatalf("consumed should cap at the archive size, got %d", m.consumedBytes())
	}
}

func TestProgressHubReplaysLatestToOwnerOnly(t *testing.T) {
	h := newProgressHub()
	id := uuid.NewString()
	publish := h.publisher(id, 7)
	publish(archiveProgress{Phase: phaseExtracting, ArchiveBytes: 10, ArchiveTotal: 100})
	publish(archiveProgress{Phase: phaseExtracting, ArchiveBytes: 20, ArchiveTotal: 100})

	if _, _, ok := h.subscribe(id, 8); ok {
		t.Fatal("another user must not subscribe to the job")
	}
	sub, unsubscribe, ok := h.subscribe(id, 7)
	if !ok {
		t.Fatal("owner should subscribe")
	}
	defer unsubscribe()
	ev, changed, finished := sub.next()
	if !changed || finished || ev.ArchiveBytes != 20 {
		t.Fatalf("replay = %+v changed=%v finished=%v, want the latest event", ev, changed, finished)
	}
	if _, changed, _ := sub.next(); changed {
		t.Fatal("nothing new should be sent twice")
	}
}

func TestProgressHubSubscriberBeforePublisher(t *testing.T) {
	h := newProgressHub()
	id := uuid.NewString()
	sub, unsubscribe, ok := h.subscribe(id, 3)
	if !ok {
		t.Fatal("subscribe before the upload should create the job")
	}
	defer unsubscribe()
	if _, changed, _ := sub.next(); changed {
		t.Fatal("no event yet")
	}
	h.publisher(id, 3)(archiveProgress{Phase: phaseDone})
	ev, changed, finished := sub.next()
	if !changed || !finished || ev.Phase != phaseDone {
		t.Fatalf("done event = %+v changed=%v finished=%v", ev, changed, finished)
	}
}

func TestProgressHubCoalescesBacklog(t *testing.T) {
	h := newProgressHub()
	id := uuid.NewString()
	sub, unsubscribe, _ := h.subscribe(id, 1)
	defer unsubscribe()
	pub := h.publisher(id, 1)
	for i := int64(1); i <= 5; i++ {
		pub(archiveProgress{Phase: phaseExtracting, ArchiveBytes: i})
	}
	ev, changed, _ := sub.next()
	if !changed || ev.ArchiveBytes != 5 {
		t.Fatalf("slow reader should see only the newest event, got %+v", ev)
	}
}

func TestProgressPublisherRejectsBadIDs(t *testing.T) {
	h := newProgressHub()
	if h.publisher("not-a-uuid", 1) != nil {
		t.Fatal("a non-UUID id should disable progress")
	}
	var nilHub *progressHub
	if nilHub.publisher(uuid.NewString(), 1) != nil {
		t.Fatal("a nil hub should disable progress")
	}
	if validProgressID("") || !validProgressID(uuid.NewString()) {
		t.Fatal("validProgressID should accept only UUIDs")
	}
}

func TestWriteProgressEventFormat(t *testing.T) {
	rec := httptest.NewRecorder()
	ev := archiveProgress{Phase: phaseDone, ArchiveBytes: 4, ArchiveTotal: 4, Entries: 2}
	if err := writeProgressEvent(rec, ev); err != nil {
		t.Fatal(err)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "event: progress\ndata: ") || !strings.HasSuffix(body, "\n\n") {
		t.Fatalf("not a server-sent event: %q", body)
	}
	data := strings.TrimSuffix(strings.TrimPrefix(body, "event: progress\ndata: "), "\n\n")
	var back archiveProgress
	if err := json.Unmarshal([]byte(data), &back); err != nil {
		t.Fatal(err)
	}
	if back.Phase != phaseDone || back.Entries != 2 {
		t.Fatalf("round trip = %+v", back)
	}
}

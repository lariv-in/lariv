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
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	syncLib "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
)

type tarItem struct {
	name     string
	mode     int64
	body     string
	typeflag byte
	link     string
}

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
	mode fs.FileMode
	body string
}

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

func readEntryContent(t *testing.T, e syncLib.Entry) string {
	t.Helper()
	rc, err := e.Open()
	if err != nil {
		t.Fatalf("open %q: %v", e.Name, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read %q: %v", e.Name, err)
	}
	return string(b)
}

func TestArchivePermissionDefaults(t *testing.T) {
	t.Parallel()
	fileDefault := fsLib.UserRead | fsLib.UserWrite | fsLib.RoleRead | fsLib.OtherRead
	dirDefault := fsLib.UserRead | fsLib.UserWrite | fsLib.UserExecute | fsLib.RoleRead | fsLib.RoleExecute | fsLib.OtherRead | fsLib.OtherExec
	cases := []struct {
		name  string
		mode  fs.FileMode
		isDir bool
		want  fsLib.Permissions
	}{
		{"non-unix file gets 0644", 0o666, false, fileDefault},
		{"non-unix folder gets 0755", 0o777, true, dirDefault},
		{"file keeps its bits", 0o640, false, fsLib.UserRead | fsLib.UserWrite | fsLib.RoleRead},
		{"folder keeps its bits", 0o750, true, fsLib.UserRead | fsLib.UserWrite | fsLib.UserExecute | fsLib.RoleRead | fsLib.RoleExecute},
		{"group and other bits map to role and other", 0o054, false, fsLib.RoleRead | fsLib.RoleExecute | fsLib.OtherRead},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := permissionsFromMode(normalizeMode(tc.mode, tc.isDir)); got != tc.want {
				t.Fatalf("permissionsFromMode(normalizeMode(%o, dir=%v)) = %b, want %b", tc.mode, tc.isDir, got, tc.want)
			}
		})
	}
}

func TestExtractTarGzStagesTreeAndSkipsSymlinks(t *testing.T) {
	t.Parallel()
	archive := tarGzBytes(t, []tarItem{
		{name: "docs/", typeflag: tar.TypeDir, mode: 0o750},
		{name: "docs/a.txt", mode: 0o640, body: "hello"},
		{name: "docs/run.sh", mode: 0o755, body: "echo"},
		{name: "docs/link", typeflag: tar.TypeSymlink, link: "a.txt", mode: 0o777},
	})
	res, err := extractArchive(context.Background(), "docs.tar.gz", archive, newArchiveMeter(archive, nil))
	if err != nil {
		t.Fatalf("extractArchive: %v", err)
	}
	defer res.Cleanup()

	if res.Telemetry.UnsupportedFiles != 1 {
		t.Fatalf("symlink should count as unsupported, telemetry = %+v", res.Telemetry)
	}
	if len(res.Entries) != 1 || res.Entries[0].Name != "docs" || res.Entries[0].Kind != syncLib.KindDirectory {
		t.Fatalf("top entries = %+v, want single docs directory", res.Entries)
	}
	kids := res.Entries[0].Children
	if len(kids) != 2 || kids[0].Name != "a.txt" || kids[1].Name != "run.sh" {
		t.Fatalf("docs children = %+v", kids)
	}
	if got := readEntryContent(t, kids[0]); got != "hello" {
		t.Fatalf("a.txt content = %q, want hello", got)
	}
	if got := kids[0].Permissions; got != (fsLib.UserRead | fsLib.UserWrite | fsLib.RoleRead) {
		t.Fatalf("a.txt perms = %b", got)
	}
}

func TestExtractBareCompressedFileTakesUploadName(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := io.WriteString(gz, "hello"); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	res, err := extractArchive(context.Background(), "notes.txt.gz", buf.Bytes(), newArchiveMeter(buf.Bytes(), nil))
	if err != nil {
		t.Fatalf("extractArchive: %v", err)
	}
	defer res.Cleanup()

	if len(res.Entries) != 1 || res.Entries[0].Name != "notes.txt" || res.Entries[0].Kind != syncLib.KindFile {
		t.Fatalf("entries = %+v, want single notes.txt file", res.Entries)
	}
	if got := readEntryContent(t, res.Entries[0]); got != "hello" {
		t.Fatalf("content = %q, want hello", got)
	}
}

func TestExtractRejectsDuplicatesAndBadArchive(t *testing.T) {
	t.Parallel()
	dup := zipBytes(t, []zipItem{
		{name: "a.txt", body: "one"},
		{name: "a.txt", body: "two"},
	})
	if _, err := extractArchive(context.Background(), "dup.zip", dup, newArchiveMeter(dup, nil)); err == nil || !strings.Contains(err.Error(), "more than once") {
		t.Fatalf("duplicate entries should fail cleanly, got %v", err)
	}
	bad := []byte("not an archive")
	if _, err := extractArchive(context.Background(), "bad.zip", bad, newArchiveMeter(bad, nil)); err == nil || !strings.Contains(err.Error(), "not a supported archive type") {
		t.Fatalf("bad archive should fail cleanly, got %v", err)
	}
}

func TestProgressHubAndSSEFormat(t *testing.T) {
	t.Parallel()
	h := newProgressHub()
	id := uuid.NewString()
	sub, unsubscribe, ok := h.subscribe(id, 3)
	if !ok {
		t.Fatal("subscribe should create job")
	}
	defer unsubscribe()
	if _, _, denied := h.subscribe(id, 9); denied {
		t.Fatal("other user must not subscribe")
	}
	h.publisher(id, 3)(archiveProgress{Phase: phaseSyncing, SyncProcessed: 2, SyncTotal: 5, SyncPath: "a.txt"})
	ev, changed, finished := sub.next()
	if !changed || finished || ev.Phase != phaseSyncing || ev.SyncProcessed != 2 {
		t.Fatalf("unexpected event: %+v changed=%v finished=%v", ev, changed, finished)
	}

	rec := httptest.NewRecorder()
	if err := writeProgressEvent(rec, archiveProgress{Phase: phaseDone, ArchiveBytes: 4, ArchiveTotal: 4, Entries: 2}); err != nil {
		t.Fatal(err)
	}
	body := rec.Body.String()
	data := strings.TrimSuffix(strings.TrimPrefix(body, "event: progress\ndata: "), "\n\n")
	var decoded archiveProgress
	if err := json.Unmarshal([]byte(data), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Phase != phaseDone || decoded.Entries != 2 {
		t.Fatalf("decoded = %+v", decoded)
	}
	_ = time.Second
}

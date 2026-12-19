package lib

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	extract "github.com/hashicorp/go-extract"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	syncLib "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
)

const (
	defaultFileMode fs.FileMode = 0o644
	defaultDirMode  fs.FileMode = 0o755
)

var permissionBits = []struct {
	mode fs.FileMode
	perm fsLib.Permissions
}{
	{0o400, fsLib.UserRead}, {0o200, fsLib.UserWrite}, {0o100, fsLib.UserExecute},
	{0o040, fsLib.RoleRead}, {0o020, fsLib.RoleWrite}, {0o010, fsLib.RoleExecute},
	{0o004, fsLib.OtherRead}, {0o002, fsLib.OtherWrite}, {0o001, fsLib.OtherExec},
}

// normalizeMode substitutes defaultFileMode (0644) or defaultDirMode (0755) when an
// archive entry carries unset or overly permissive placeholder bits (0, 0666, or 0777 for dirs).
func normalizeMode(mode fs.FileMode, isDir bool) fs.FileMode {
	perm := mode.Perm()
	switch {
	case isDir && (perm == 0o777 || perm == 0o666 || perm == 0):
		return defaultDirMode
	case !isDir && (perm == 0o666 || perm == 0):
		return defaultFileMode
	}
	return perm
}

// permissionsFromMode converts POSIX rwx mode bits into fsLib.Permissions flags
// (group bits map to Role*, world bits map to Other*).
func permissionsFromMode(mode fs.FileMode) fsLib.Permissions {
	var bits fsLib.Permissions
	for _, pb := range permissionBits {
		if mode&pb.mode != 0 {
			bits |= pb.perm
		}
	}
	return bits
}

// archiveKey normalizes an archive entry path to a clean, slash-separated key without a
// leading slash, returning "" for root placeholders ("." or "/").
func archiveKey(name string) string {
	key := path.Clean(filepath.ToSlash(name))
	if key == "." || key == "/" {
		return ""
	}
	return strings.TrimPrefix(key, "/")
}

// ExtractResult holds the unpacked entry tree, detected archive format, go-extract telemetry,
// and a Cleanup function that removes the temporary extraction directory.
type ExtractResult struct {
	// Entries is the top-level directory/file tree ready for sync_directory.
	Entries []syncLib.Entry
	// Format is the archive format reported by go-extract telemetry (e.g. "zip", "tar.gz").
	Format string
	// Telemetry captures go-extract counters such as sizes, duration, and skipped unsupported entries.
	Telemetry extract.TelemetryData
	// Cleanup removes the temporary directory backing each file entry's Open callback.
	Cleanup func()
}

type stagedArchiveEntry struct {
	key     string
	isDir   bool
	mode    fs.FileMode
	tmpPath string
	size    int64
}

// archiveTreeTarget implements extract.Target by staging extracted files into flat
// entry-N files inside tmpDir while tracking the logical directory hierarchy in memory.
type archiveTreeTarget struct {
	tmpDir  string
	nextID  int
	meter   *archiveMeter
	entries map[string]*stagedArchiveEntry
	order   []*stagedArchiveEntry
	err     error
}

func newArchiveTreeTarget(tmpDir string, meter *archiveMeter) *archiveTreeTarget {
	return &archiveTreeTarget{
		tmpDir:  tmpDir,
		meter:   meter,
		entries: map[string]*stagedArchiveEntry{},
	}
}

func (t *archiveTreeTarget) fail(err error) error {
	if t.err == nil {
		t.err = err
	}
	return err
}

func (t *archiveTreeTarget) add(e *stagedArchiveEntry) {
	t.entries[e.key] = e
	t.order = append(t.order, e)
}

func (t *archiveTreeTarget) ensureDir(key string) (*stagedArchiveEntry, error) {
	if key == "" {
		return nil, nil
	}
	if existing, ok := t.entries[key]; ok {
		if !existing.isDir {
			return nil, t.fail(validationf("%q is a file in the archive, not a folder", key))
		}
		return existing, nil
	}
	e := &stagedArchiveEntry{key: key, isDir: true, mode: defaultDirMode}
	t.add(e)
	t.meter.entryStaged(key, 0)
	return e, nil
}

func (t *archiveTreeTarget) ensureParents(key string) error {
	segments := strings.Split(key, "/")
	for i := 1; i < len(segments); i++ {
		if _, err := t.ensureDir(strings.Join(segments[:i], "/")); err != nil {
			return err
		}
	}
	return nil
}

func (t *archiveTreeTarget) CreateFile(name string, src io.Reader, mode fs.FileMode, _ bool, maxSize int64) (int64, error) {
	key := archiveKey(name)
	if key == "" {
		return 0, t.fail(validationf("the archive has an entry with no name"))
	}
	if err := t.ensureParents(key); err != nil {
		return 0, err
	}
	if _, exists := t.entries[key]; exists {
		return 0, t.fail(validationf("%q appears more than once in the archive", key))
	}

	t.nextID++
	tmpPath := filepath.Join(t.tmpDir, fmt.Sprintf("entry-%d", t.nextID))
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, t.fail(fmt.Errorf("create temp file for %q: %w", key, err))
	}

	reader := src
	if maxSize >= 0 {
		reader = io.LimitReader(src, maxSize+1)
	}
	n, copyErr := io.Copy(f, reader)
	closeErr := f.Close()
	if copyErr != nil {
		return n, t.fail(fmt.Errorf("extract %q: %w", key, copyErr))
	}
	if closeErr != nil {
		return n, t.fail(fmt.Errorf("extract %q: %w", key, closeErr))
	}
	if maxSize >= 0 && n > maxSize {
		return n, t.fail(validationf("the archive expands beyond the extraction size limit"))
	}

	t.add(&stagedArchiveEntry{
		key:     key,
		mode:    normalizeMode(mode, false),
		tmpPath: tmpPath,
		size:    n,
	})
	t.meter.entryStaged(key, n)
	return n, nil
}

func (t *archiveTreeTarget) CreateDir(name string, mode fs.FileMode) error {
	key := archiveKey(name)
	if err := t.ensureParents(key); err != nil {
		return err
	}
	e, err := t.ensureDir(key)
	if err != nil || e == nil {
		return err
	}
	if mode != 0 {
		e.mode = normalizeMode(mode, true)
	}
	return nil
}

// CreateSymlink always fails with a validation error because archives may not create symlinks.
// Note that extractArchive sets both WithDenySymlinkExtraction(true) and
// WithContinueOnUnsupportedFiles(true), so go-extract skips symlinks as unsupported entries
// before invoking this method.
func (t *archiveTreeTarget) CreateSymlink(_ string, _ string, _ bool) error {
	return t.fail(validationf("symlinks are not supported in archives"))
}

type stagedInfo struct {
	name  string
	mode  fs.FileMode
	size  int64
	isDir bool
}

func (i stagedInfo) Name() string       { return i.name }
func (i stagedInfo) Size() int64        { return i.size }
func (i stagedInfo) Mode() fs.FileMode  { return i.mode }
func (i stagedInfo) ModTime() time.Time { return time.Time{} }
func (i stagedInfo) IsDir() bool        { return i.isDir }
func (i stagedInfo) Sys() any           { return nil }

func (t *archiveTreeTarget) Lstat(name string) (fs.FileInfo, error) {
	key := archiveKey(name)
	e, ok := t.entries[key]
	if !ok {
		return nil, &fs.PathError{Op: "lstat", Path: name, Err: fs.ErrNotExist}
	}
	mode := e.mode
	if e.isDir {
		mode |= fs.ModeDir
	}
	return stagedInfo{name: path.Base(key), mode: mode, size: e.size, isDir: e.isDir}, nil
}

func (t *archiveTreeTarget) Stat(name string) (fs.FileInfo, error) {
	return t.Lstat(name)
}

func (t *archiveTreeTarget) Chmod(name string, mode fs.FileMode) error {
	key := archiveKey(name)
	e, ok := t.entries[key]
	if !ok {
		return &fs.PathError{Op: "chmod", Path: name, Err: fs.ErrNotExist}
	}
	e.mode = normalizeMode(mode, e.isDir)
	return nil
}

func (t *archiveTreeTarget) Chtimes(string, time.Time, time.Time) error  { return nil }
func (t *archiveTreeTarget) Lchtimes(string, time.Time, time.Time) error { return nil }
func (t *archiveTreeTarget) Chown(string, int, int) error                { return nil }

var _ extract.Target = (*archiveTreeTarget)(nil)

// buildEntries converts staged entries into nested syncLib.Entry slices. Single bare
// compressed streams use go-extract's placeholder name and are renamed from uploadName.
func (t *archiveTreeTarget) buildEntries(uploadName string) []syncLib.Entry {
	if len(t.order) == 1 && !t.order[0].isDir && t.order[0].key == bareStreamPlaceholder {
		t.order[0].key = bareStreamName(uploadName)
	}

	childrenOf := make(map[string][]*stagedArchiveEntry)
	for _, e := range t.order {
		parent := path.Dir(e.key)
		if parent == "." {
			parent = ""
		}
		childrenOf[parent] = append(childrenOf[parent], e)
	}

	var build func(parentKey string) []syncLib.Entry
	build = func(parentKey string) []syncLib.Entry {
		items := childrenOf[parentKey]
		out := make([]syncLib.Entry, 0, len(items))
		for _, e := range items {
			name := path.Base(e.key)
			perms := permissionsFromMode(e.mode)
			if e.isDir {
				out = append(out, syncLib.Entry{
					Name:           name,
					Kind:           syncLib.KindDirectory,
					Children:       build(e.key),
					Permissions:    perms,
					HasPermissions: true,
				})
				continue
			}
			tmpPath := e.tmpPath
			out = append(out, syncLib.Entry{
				Name:           name,
				Kind:           syncLib.KindFile,
				Open:           func() (io.ReadCloser, error) { return os.Open(tmpPath) },
				Size:           e.size,
				Permissions:    perms,
				HasPermissions: true,
			})
		}
		return out
	}
	return build("")
}

// extractArchive unpacks archive bytes into a temporary directory using go-extract
// and returns the staged syncLib.Entry tree along with a Cleanup callback.
func extractArchive(ctx context.Context, uploadName string, archive []byte, meter *archiveMeter) (ExtractResult, error) {
	tmpDir, err := os.MkdirTemp("", "lariv-archive-sync-*")
	if err != nil {
		return ExtractResult{}, fmt.Errorf("create temp extraction directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }

	target := newArchiveTreeTarget(tmpDir, meter)
	var telemetry extract.TelemetryData
	cfg := extract.NewConfig(
		extract.WithTelemetryHook(func(_ context.Context, td *extract.TelemetryData) { telemetry = *td }),
		extract.WithDenySymlinkExtraction(true),
		extract.WithContinueOnUnsupportedFiles(true),
		extract.WithCustomDecompressFileMode(defaultFileMode),
	)
	err = extract.UnpackTo(ctx, target, "", meter.source(archive), cfg)
	if target.err != nil {
		cleanup()
		return ExtractResult{}, target.err
	}
	if err != nil {
		cleanup()
		if errors.Is(err, extract.ErrNoExtractorFound) {
			return ExtractResult{}, validationf("not a supported archive type")
		}
		return ExtractResult{}, validationf("could not read the archive: %v", err)
	}
	return ExtractResult{
		Entries:   target.buildEntries(uploadName),
		Format:    telemetry.ExtractedType,
		Telemetry: telemetry,
		Cleanup:   cleanup,
	}, nil
}

const bareStreamPlaceholder = "goextract-decompressed-content"

var compressionExts = map[string]bool{
	".gz": true, ".bz2": true, ".xz": true, ".zst": true,
	".lz4": true, ".sz": true, ".br": true, ".zz": true,
}

// bareStreamName derives a filename for a single decompressed stream by stripping one
// recognized compression extension from the uploaded basename (defaulting to "decompressed").
func bareStreamName(upload string) string {
	name := path.Base(strings.ReplaceAll(upload, `\`, "/"))
	if ext := path.Ext(name); compressionExts[strings.ToLower(ext)] {
		name = strings.TrimSuffix(name, ext)
	}
	if name == "" || name == "." || name == "/" {
		return "decompressed"
	}
	return name
}

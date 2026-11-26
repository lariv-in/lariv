package lib

import (
	"context"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"time"

	extract "github.com/hashicorp/go-extract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// Modes that stand in for an archive entry with no usable unix permission bits. Zips made by
// non-unix tools report 0666 for files and 0777 for folders. Those are not real permissions, so
// the import uses these defaults instead.
const (
	defaultFileMode fs.FileMode = 0o644
	defaultDirMode  fs.FileMode = 0o755
)

// permissionBits maps each unix permission bit to its VNode permission bit.
var permissionBits = []struct {
	mode fs.FileMode
	perm Permissions
}{
	{0o400, UserRead}, {0o200, UserWrite}, {0o100, UserExecute},
	{0o040, RoleRead}, {0o020, RoleWrite}, {0o010, RoleExecute},
	{0o004, OtherRead}, {0o002, OtherWrite}, {0o001, OtherExec},
}

// normalizeMode returns the permission bits an entry should get. An entry with no unix bits gets
// the default for its kind. A folder with 0666 has no execute bit, so it cannot be entered and
// gets the default too.
func normalizeMode(mode fs.FileMode, isDir bool) fs.FileMode {
	perm := mode.Perm()
	switch {
	case isDir && (perm == 0o777 || perm == 0o666):
		return defaultDirMode
	case !isDir && perm == 0o666:
		return defaultFileMode
	}
	return perm
}

// permissionsFromMode maps unix permission bits to VNode permissions: user bits to user, group
// bits to role, and other bits to other.
func permissionsFromMode(mode fs.FileMode) Permissions {
	var bits Permissions
	for _, pb := range permissionBits {
		if mode&pb.mode != 0 {
			bits |= pb.perm
		}
	}
	return bits
}

// archivePermissions is the VNode permission set for an archive entry with the given mode.
func archivePermissions(mode fs.FileMode, isDir bool) Permissions {
	return permissionsFromMode(normalizeMode(mode, isDir))
}

// archiveKey is the clean, slash-separated path go-extract uses for an entry. The empty string is
// the import root.
func archiveKey(name string) string {
	key := path.Clean(filepath.ToSlash(name))
	if key == "." || key == "/" {
		return ""
	}
	return strings.TrimPrefix(key, "/")
}

// archiveSegments encodes each non-empty segment of key as an ltree label, the same way
// EnsureDirectoryPath names folders.
func archiveSegments(key string) ([]string, error) {
	var labels []string
	for _, segment := range strings.Split(key, "/") {
		name := SanitizeName(segment)
		if name == "" {
			continue
		}
		label, err := EncodeLabel(name)
		if err != nil {
			return nil, err
		}
		labels = append(labels, label)
	}
	return labels, nil
}

// archiveTarget is a go-extract Target that stages entries in memory and writes each file's bytes
// to the Filestore as it arrives. Nothing in the node table changes until commit, so a failed
// import leaves the folder as it was.
type archiveTarget struct {
	ctx     context.Context
	store   Filestore
	owner   *int64
	role    *string
	meter   *archiveMeter
	entries map[string]*stagedEntry
	order   []*stagedEntry // creation order, so a folder always comes before its contents
	blobs   []string       // keys written for this import, removed if it fails
	err     error          // first failure on the target side, reported in place of go-extract's wrapper
}

// stagedEntry is one folder or file waiting to become a VNode.
type stagedEntry struct {
	key    string
	labels []string
	isDir  bool
	mode   fs.FileMode
	blob   string
	size   *int64 // the blob's size, cached on the row; nil for a folder
}

func newArchiveTarget(ctx context.Context, store Filestore, owner *int64, role *string, meter *archiveMeter) *archiveTarget {
	return &archiveTarget{
		ctx:     ctx,
		store:   store,
		owner:   owner,
		role:    role,
		meter:   meter,
		entries: map[string]*stagedEntry{},
	}
}

// fail records the first target-side failure and returns err unchanged.
func (t *archiveTarget) fail(err error) error {
	if t.err == nil {
		t.err = err
	}
	return err
}

func (t *archiveTarget) add(e *stagedEntry) {
	t.entries[e.key] = e
	t.order = append(t.order, e)
}

// ensureDir stages a folder at key, unless one is already there.
func (t *archiveTarget) ensureDir(key string) error {
	if key == "" {
		return nil
	}
	if existing, ok := t.entries[key]; ok {
		if !existing.isDir {
			return t.fail(validationf("%q is a file in the archive, not a folder", key))
		}
		return nil
	}
	labels, err := archiveSegments(key)
	if err != nil {
		return t.fail(err)
	}
	if len(labels) == 0 {
		return nil
	}
	t.add(&stagedEntry{key: key, labels: labels, isDir: true, mode: defaultDirMode})
	t.meter.entryStaged(key, 0)
	return nil
}

// ensureParents stages every folder above key, so a file never appears without its folder.
func (t *archiveTarget) ensureParents(key string) error {
	segments := strings.Split(key, "/")
	for i := 1; i < len(segments); i++ {
		if err := t.ensureDir(strings.Join(segments[:i], "/")); err != nil {
			return err
		}
	}
	return nil
}

// saveBlob streams one file into the Filestore. maxSize is the bytes still allowed, or -1 for no
// limit.
func (t *archiveTarget) saveBlob(src io.Reader, key string, maxSize int64) (string, int64, error) {
	reader := src
	if maxSize >= 0 {
		reader = io.LimitReader(src, maxSize+1)
	}
	counter := &byteCounter{r: reader}
	blob, err := t.store.Save(t.ctx, counter, filepath.Ext(key))
	if err != nil {
		return "", counter.n, t.fail(err)
	}
	t.blobs = append(t.blobs, blob)
	if maxSize >= 0 && counter.n > maxSize {
		return "", counter.n, t.fail(validationf("the archive expands beyond the extraction size limit"))
	}
	return blob, counter.n, nil
}

// CreateFile stages a file at path, writing its bytes to the Filestore.
func (t *archiveTarget) CreateFile(name string, src io.Reader, mode fs.FileMode, overwrite bool, maxSize int64) (int64, error) {
	key := archiveKey(name)
	if key == "" {
		return 0, t.fail(validationf("the archive has an entry with no name"))
	}
	if err := t.ensureParents(key); err != nil {
		return 0, err
	}
	labels, err := archiveSegments(key)
	if err != nil {
		return 0, t.fail(err)
	}
	if len(labels) == 0 {
		return 0, t.fail(validationf("the archive has an entry with no name"))
	}
	if _, exists := t.entries[key]; exists {
		return 0, t.fail(validationf("%q appears more than once in the archive", key))
	}
	blob, n, err := t.saveBlob(src, key, maxSize)
	if err != nil {
		return n, err
	}
	t.add(&stagedEntry{key: key, labels: labels, mode: normalizeMode(mode, false), blob: blob, size: &n})
	t.meter.entryStaged(key, n)
	return n, nil
}

// CreateDir stages a folder at name. A folder that already exists is left alone.
func (t *archiveTarget) CreateDir(name string, mode fs.FileMode) error {
	key := archiveKey(name)
	if err := t.ensureParents(key); err != nil {
		return err
	}
	return t.ensureDir(key)
}

// CreateSymlink refuses symlinks. The import is configured to deny them, so this is a backstop.
func (t *archiveTarget) CreateSymlink(oldname string, newname string, overwrite bool) error {
	return t.fail(validationf("symlinks are not supported in archives"))
}

// stagedInfo describes a staged entry as an fs.FileInfo.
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

// Lstat describes a staged entry. Entries that are not staged do not exist yet.
func (t *archiveTarget) Lstat(name string) (fs.FileInfo, error) {
	key := archiveKey(name)
	e, ok := t.entries[key]
	if !ok {
		return nil, &fs.PathError{Op: "lstat", Path: name, Err: fs.ErrNotExist}
	}
	mode := e.mode
	if e.isDir {
		mode |= fs.ModeDir
	}
	return stagedInfo{name: path.Base(key), mode: mode, isDir: e.isDir}, nil
}

// Stat is the same as Lstat, because the import never stages symlinks.
func (t *archiveTarget) Stat(name string) (fs.FileInfo, error) {
	return t.Lstat(name)
}

// Chmod applies the archive's permission bits to a staged entry.
func (t *archiveTarget) Chmod(name string, mode fs.FileMode) error {
	key := archiveKey(name)
	e, ok := t.entries[key]
	if !ok {
		return &fs.PathError{Op: "chmod", Path: name, Err: fs.ErrNotExist}
	}
	e.mode = normalizeMode(mode, e.isDir)
	return nil
}

// Chtimes is a no-op. VNodes do not store modification times.
func (t *archiveTarget) Chtimes(name string, atime, mtime time.Time) error {
	return nil
}

// Lchtimes is a no-op. Symlinks are never staged.
func (t *archiveTarget) Lchtimes(name string, atime, mtime time.Time) error {
	return nil
}

// Chown is a no-op. Every imported node is owned by the user who ran the import.
func (t *archiveTarget) Chown(name string, uid, gid int) error {
	return nil
}

// planRow is one VNode the commit will insert.
type planRow struct {
	path  string
	isDir bool
	perms Permissions
	blob  string
	size  *int64
}

// plan turns the staged entries into rows under parent. A lone bare compressed file takes the
// name of its upload, not the placeholder go-extract gives it.
func (t *archiveTarget) plan(parent *Node, bareName string) ([]planRow, error) {
	if len(t.order) == 1 && !t.order[0].isDir && t.order[0].key == bareStreamPlaceholder && bareName != "" {
		labels, err := archiveSegments(bareName)
		if err != nil {
			return nil, err
		}
		if len(labels) == 0 {
			return nil, validationf("the archive has no usable name")
		}
		t.order[0].labels = labels
	}
	base := parentPathOf(parent)
	seen := make(map[string]bool, len(t.order))
	rows := make([]planRow, 0, len(t.order))
	for _, e := range t.order {
		full := base
		for _, label := range e.labels {
			full = JoinPath(full, label)
		}
		if seen[full] {
			return nil, validationf("two entries in the archive map to the same name %q", e.key)
		}
		seen[full] = true
		rows = append(rows, planRow{
			path:  full,
			isDir: e.isDir,
			perms: permissionsFromMode(e.mode),
			blob:  e.blob,
			size:  e.size,
		})
	}
	return rows, nil
}

// commit replaces the children of parent with the staged entries in one transaction. The old
// children's blobs are removed only after the transaction commits.
func (t *archiveTarget) commit(ctx context.Context, m *pgdb.Model, pool *pgxpool.Pool, parent *Node, bareName string) error {
	rows, err := t.plan(parent, bareName)
	if err != nil {
		return err
	}
	var replaced []string
	err = withTx(ctx, pool, func(tx pgx.Tx) error {
		keys, err := deleteChildrenKeys(ctx, m, tx, parent)
		if err != nil {
			return err
		}
		replaced = keys
		for _, row := range rows {
			if _, err := tx.Exec(ctx, `INSERT INTO `+m.TableIdent()+`
				(path, is_directory, file_path, size_bytes, owner_id, role, permissions)
				VALUES ($1::public.ltree, $2, $3, $4, $5, $6, $7)`,
				row.path, row.isDir, row.blob, row.size, t.owner, t.role, int32(row.perms)); err != nil {
				if isUniqueViolation(err) {
					return ErrConflict
				}
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.discard(ctx)
		return err
	}
	for _, key := range replaced {
		removeBlobLogged(ctx, t.store, key)
	}
	return nil
}

// discard removes the blobs this import wrote. It runs when the import fails, so nothing is left
// that no node refers to.
func (t *archiveTarget) discard(ctx context.Context) {
	for _, key := range t.blobs {
		removeBlobLogged(ctx, t.store, key)
	}
	t.blobs = nil
}

// byteCounter counts the bytes read through it.
type byteCounter struct {
	r io.Reader
	n int64
}

func (c *byteCounter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

var _ extract.Target = (*archiveTarget)(nil)

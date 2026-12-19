package lib

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	defaultFilePerms fsLib.Permissions = fsLib.UserRead | fsLib.UserWrite | fsLib.RoleRead | fsLib.OtherRead
	defaultDirPerms  fsLib.Permissions = fsLib.UserRead | fsLib.UserWrite | fsLib.UserExecute | fsLib.RoleRead | fsLib.RoleExecute | fsLib.OtherRead | fsLib.OtherExec
)

type desiredNode struct {
	ltreePath   string
	displayPath string
	entry       Entry
}

type fileMatch struct {
	existing fsLib.Node
	desired  desiredNode
}

type syncPlan struct {
	deletes     []fsLib.Node
	keptDirs    map[string]fsLib.Node
	fileMatches map[string]fileMatch
	inserts     []desiredNode
}

type stagedUpdate struct {
	nodeID      int64
	displayPath string
	oldFilePath string
	newBlob     string
	newSize     int64
}

type stagedInsert struct {
	desired desiredNode
	blob    string
	size    *int64
	perms   fsLib.Permissions
}

// SyncDirectory merges entries into the directory identified by opts.ParentID (0 = root).
// Matching directories and files preserve their VNode IDs, owners, roles, and permissions.
// Unchanged files are untouched; changed files update only file_path, size_bytes, and updated_at.
// Absent nodes and kind-mismatched nodes are deleted.
func SyncDirectory(ctx context.Context, app *core.App, entries []Entry, opts Options) (Summary, error) {
	deps, err := loadBusDeps(app)
	if err != nil {
		return Summary{}, err
	}
	var parentPath string
	if opts.ParentID < 0 {
		return Summary{}, &SyncError{Code: ErrCodeNotFound, Message: "target folder not found"}
	}
	if opts.ParentID > 0 {
		parent, ok, err := loadNodeByID(ctx, deps.model, deps.pool, opts.ParentID)
		if err != nil {
			return Summary{}, err
		}
		if !ok {
			return Summary{}, &SyncError{Code: ErrCodeNotFound, Message: "target folder not found"}
		}
		if !parent.IsDirectory {
			return Summary{}, &SyncError{Code: ErrCodeValidation, Message: "sync target must be a directory"}
		}
		parentPath = parent.Path
	}
	if opts.EnforceAuth {
		allowed, err := deps.authorizeCreateIn(ctx, opts.ParentID, opts.Actor)
		if err != nil {
			return Summary{}, err
		}
		if !allowed {
			return Summary{}, &SyncError{Code: ErrCodeForbidden, Message: "you do not have access to this item"}
		}
	}

	desiredOrder, desiredByPath, err := normalizeTree(parentPath, "", entries, deps.sanitizeName, deps.encodeLabel)
	if err != nil {
		return Summary{}, err
	}

	existing, err := loadSubtree(ctx, deps.model, deps.pool, parentPath)
	if err != nil {
		return Summary{}, err
	}

	plan := planDiff(existing, desiredOrder, desiredByPath)
	var summary Summary
	summary.DirsKept = int64(len(plan.keptDirs))

	var toUpdate []fileMatch
	for _, d := range desiredOrder {
		m, ok := plan.fileMatches[d.ltreePath]
		if !ok {
			continue
		}
		if sameContent(ctx, deps.store, m.existing, m.desired.entry) {
			summary.FilesUnchanged++
			continue
		}
		toUpdate = append(toUpdate, m)
	}

	if opts.EnforceAuth {
		if err := verifyChangeAuth(existing, plan.deletes, toUpdate, deps.authorizeChange, opts.Actor); err != nil {
			return Summary{}, err
		}
	}

	totalStage := int64(len(toUpdate) + len(plan.inserts))
	var processed int64
	var newBlobs []string
	committed := false
	defer func() {
		if !committed {
			for _, key := range newBlobs {
				deleteBlobLogged(ctx, deps.store, key)
			}
		}
	}()

	updates := make([]stagedUpdate, 0, len(toUpdate))
	for _, m := range toUpdate {
		blob, size, err := saveEntryBlob(ctx, deps.store, m.desired.entry)
		if err != nil {
			return Summary{}, fmt.Errorf("stage update %q: %w", m.desired.displayPath, err)
		}
		newBlobs = append(newBlobs, blob)
		updates = append(updates, stagedUpdate{
			nodeID:      m.existing.ID,
			displayPath: m.desired.displayPath,
			oldFilePath: m.existing.FilePath,
			newBlob:     blob,
			newSize:     size,
		})
		processed++
		reportProgress(opts.OnProgress, "syncing", processed, totalStage, m.desired.displayPath)
	}

	inserts := make([]stagedInsert, 0, len(plan.inserts))
	for _, ins := range plan.inserts {
		item := stagedInsert{
			desired: ins,
			perms:   entryPerms(ins.entry),
		}
		if ins.entry.Kind == KindFile {
			blob, size, err := saveEntryBlob(ctx, deps.store, ins.entry)
			if err != nil {
				return Summary{}, fmt.Errorf("stage create %q: %w", ins.displayPath, err)
			}
			newBlobs = append(newBlobs, blob)
			item.blob = blob
			item.size = &size
		}
		inserts = append(inserts, item)
		processed++
		reportProgress(opts.OnProgress, "syncing", processed, totalStage, ins.displayPath)
	}

	var oldBlobs []string
	tx, err := deps.pool.Begin(ctx)
	if err != nil {
		return Summary{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	table := deps.model.TableIdent()
	for _, del := range plan.deletes {
		keys, count, err := deleteSubtreeTx(ctx, tx, table, del.Path)
		if err != nil {
			return Summary{}, fmt.Errorf("delete %q: %w", decodeDisplay(del.Path, parentPath, deps.decodeLabel), err)
		}
		oldBlobs = append(oldBlobs, keys...)
		summary.NodesDeleted += count
	}

	for _, u := range updates {
		if _, err := tx.Exec(ctx,
			`UPDATE `+table+` SET file_path = $2, size_bytes = $3, updated_at = now() WHERE id = $1`,
			u.nodeID, u.newBlob, u.newSize,
		); err != nil {
			return Summary{}, fmt.Errorf("update %q: %w", u.displayPath, err)
		}
		if u.oldFilePath != "" {
			oldBlobs = append(oldBlobs, u.oldFilePath)
		}
		summary.FilesUpdated++
	}

	for _, ins := range inserts {
		isDir := ins.desired.entry.Kind == KindDirectory
		if _, err := tx.Exec(ctx,
			`INSERT INTO `+table+` (path, is_directory, file_path, size_bytes, owner_id, role, permissions)
			 VALUES ($1::public.ltree, $2, $3, $4, $5, $6, $7)`,
			ins.desired.ltreePath, isDir, ins.blob, ins.size, opts.OwnerID, opts.Role, int32(ins.perms),
		); err != nil {
			if isUniqueViolation(err) {
				return Summary{}, &SyncError{
					Code:    ErrCodeConflict,
					Message: fmt.Sprintf("an item named %q already exists", ins.desired.displayPath),
					Err:     err,
				}
			}
			return Summary{}, fmt.Errorf("insert %q: %w", ins.desired.displayPath, err)
		}
		if isDir {
			summary.DirsCreated++
		} else {
			summary.FilesCreated++
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Summary{}, err
	}
	committed = true

	for _, key := range oldBlobs {
		deleteBlobLogged(ctx, deps.store, key)
	}
	if summary.DirsCreated+summary.FilesCreated+summary.FilesUpdated+summary.NodesDeleted > 0 {
		deps.notifyChange(ctx, fsLib.NodeChangeEvent{NodeID: opts.ParentID, Subtree: true})
	}
	return summary, nil
}

// normalizeTree validates, sanitizes, and flattens entries in pre-order (parents before children),
// rejecting both duplicate sanitized names and colliding encoded ltree labels.
func normalizeTree(parentPath, displayPrefix string, entries []Entry, sanitize fsLib.SanitizeNameFunc, encode fsLib.EncodeLabelFunc) ([]desiredNode, map[string]desiredNode, error) {
	var order []desiredNode
	byPath := make(map[string]desiredNode)
	seenLabels := make(map[string]struct{}, len(entries))
	seenNames := make(map[string]struct{}, len(entries))

	for _, entry := range entries {
		if entry.Kind != KindFile && entry.Kind != KindDirectory {
			return nil, nil, &SyncError{Code: ErrCodeValidation, Message: fmt.Sprintf("unsupported entry kind for %q", entry.Name)}
		}
		name := sanitize(entry.Name)
		if name == "" {
			return nil, nil, &SyncError{Code: ErrCodeValidation, Message: "sync tree has an entry with an empty name"}
		}
		displayPath := name
		if displayPrefix != "" {
			displayPath = displayPrefix + "/" + name
		}
		if _, dup := seenNames[name]; dup {
			return nil, nil, &SyncError{Code: ErrCodeValidation, Message: fmt.Sprintf("%q appears more than once in the sync tree", displayPath)}
		}
		seenNames[name] = struct{}{}

		label, err := encode(name)
		if err != nil {
			return nil, nil, &SyncError{Code: ErrCodeValidation, Message: err.Error(), Err: err}
		}
		if _, dup := seenLabels[label]; dup {
			return nil, nil, &SyncError{Code: ErrCodeValidation, Message: fmt.Sprintf("two entries in the sync tree map to %q", displayPath)}
		}
		seenLabels[label] = struct{}{}

		ltreePath := joinLtree(parentPath, label)
		dn := desiredNode{ltreePath: ltreePath, displayPath: displayPath, entry: entry}
		order = append(order, dn)
		byPath[ltreePath] = dn

		if entry.Kind == KindDirectory && len(entry.Children) > 0 {
			childOrder, childByPath, err := normalizeTree(ltreePath, displayPath, entry.Children, sanitize, encode)
			if err != nil {
				return nil, nil, err
			}
			order = append(order, childOrder...)
			maps.Copy(byPath, childByPath)
		}
	}
	return order, byPath, nil
}

// planDiff computes deletes (including kind flips), kept directories, matched files, and inserts.
// Descendants of a deleted root are skipped so each subtree is deleted once via ltree containment.
func planDiff(existing []fsLib.Node, desiredOrder []desiredNode, desiredByPath map[string]desiredNode) syncPlan {
	plan := syncPlan{
		keptDirs:    make(map[string]fsLib.Node),
		fileMatches: make(map[string]fileMatch),
	}
	var deletedRoots []string
	hasDeletedAncestor := func(p string) bool {
		for _, root := range deletedRoots {
			if p == root || strings.HasPrefix(p, root+".") {
				return true
			}
		}
		return false
	}

	for _, n := range existing {
		if hasDeletedAncestor(n.Path) {
			continue
		}
		desired, ok := desiredByPath[n.Path]
		if !ok || n.IsDirectory != (desired.entry.Kind == KindDirectory) {
			plan.deletes = append(plan.deletes, n)
			deletedRoots = append(deletedRoots, n.Path)
			continue
		}
		if n.IsDirectory {
			plan.keptDirs[n.Path] = n
		} else {
			plan.fileMatches[n.Path] = fileMatch{existing: n, desired: desired}
		}
	}

	for _, d := range desiredOrder {
		if _, ok := plan.keptDirs[d.ltreePath]; ok {
			continue
		}
		if _, ok := plan.fileMatches[d.ltreePath]; ok {
			continue
		}
		plan.inserts = append(plan.inserts, d)
	}
	return plan
}

// verifyChangeAuth checks authorizeChange on every updated file and every descendant of each deleted node.
func verifyChangeAuth(existing []fsLib.Node, deletes []fsLib.Node, updates []fileMatch, authorizeChange fsLib.AuthorizeChangeFunc, actor usersLib.Actor) error {
	for _, u := range updates {
		if !authorizeChange(u.existing, actor) {
			return &SyncError{Code: ErrCodeForbidden, Message: "you do not have access to this item"}
		}
	}
	for _, del := range deletes {
		prefix := del.Path + "."
		for _, n := range existing {
			if n.Path == del.Path || strings.HasPrefix(n.Path, prefix) {
				if !authorizeChange(n, actor) {
					return &SyncError{Code: ErrCodeForbidden, Message: "you do not have access to this item"}
				}
			}
		}
	}
	return nil
}

// sameContent short-circuits on empty FilePath or mismatched non-negative sizes before streaming both readers.
func sameContent(ctx context.Context, store fsLib.Filestore, existing fsLib.Node, desired Entry) bool {
	if existing.FilePath == "" {
		return false
	}
	desiredSize := int64(len(desired.Content))
	if desired.Open != nil {
		desiredSize = desired.Size
	}
	if existing.SizeBytes != nil && desiredSize >= 0 && *existing.SizeBytes != desiredSize {
		return false
	}
	rcOld, _, err := store.Open(ctx, existing.FilePath)
	if err != nil {
		return false
	}
	defer rcOld.Close()

	rcNew, err := openEntry(desired)
	if err != nil {
		return false
	}
	defer rcNew.Close()

	return readersEqual(rcOld, rcNew)
}

func readersEqual(a, b io.Reader) bool {
	const bufSize = 32 * 1024
	bufA := make([]byte, bufSize)
	bufB := make([]byte, bufSize)
	for {
		nA, errA := io.ReadFull(a, bufA)
		nB, errB := io.ReadFull(b, bufB)
		if nA != nB || !bytes.Equal(bufA[:nA], bufB[:nB]) {
			return false
		}
		eofA := errors.Is(errA, io.EOF) || errors.Is(errA, io.ErrUnexpectedEOF)
		eofB := errors.Is(errB, io.EOF) || errors.Is(errB, io.ErrUnexpectedEOF)
		if eofA && eofB {
			return true
		}
		if errA != nil || errB != nil {
			return false
		}
	}
}

func openEntry(e Entry) (io.ReadCloser, error) {
	if e.Open != nil {
		return e.Open()
	}
	return io.NopCloser(bytes.NewReader(e.Content)), nil
}

func saveEntryBlob(ctx context.Context, store fsLib.Filestore, e Entry) (string, int64, error) {
	rc, err := openEntry(e)
	if err != nil {
		return "", 0, err
	}
	defer rc.Close()

	counter := &byteCounter{r: rc}
	key, err := store.Save(ctx, counter, filepath.Ext(e.Name))
	return key, counter.n, err
}

func entryPerms(e Entry) fsLib.Permissions {
	if e.HasPermissions {
		return e.Permissions
	}
	if e.Kind == KindDirectory {
		return defaultDirPerms
	}
	return defaultFilePerms
}

func joinLtree(parent, label string) string {
	if parent == "" {
		return label
	}
	return parent + "." + label
}

func decodeDisplay(ltreePath, parentPath string, decode fsLib.DecodeLabelFunc) string {
	rel := ltreePath
	if parentPath != "" {
		rel = strings.TrimPrefix(ltreePath, parentPath+".")
	}
	parts := strings.Split(rel, ".")
	out := make([]string, 0, len(parts))
	for _, label := range parts {
		if label == "" {
			continue
		}
		name, err := decode(label)
		if err != nil {
			name = label
		}
		out = append(out, name)
	}
	return strings.Join(out, "/")
}

func reportProgress(cb func(ProgressEvent), phase string, processed, total int64, p string) {
	if cb != nil {
		cb(ProgressEvent{Phase: phase, Processed: processed, Total: total, Path: p})
	}
}

// deleteBlobLogged performs best-effort blob removal after rollback or post-commit cleanup.
func deleteBlobLogged(ctx context.Context, store fsLib.Filestore, key string) {
	if key == "" {
		return
	}
	if err := store.Delete(ctx, key); err != nil {
		log.Printf("filesystem_sync: delete blob %q: %v", key, err)
	}
}

func selectNodesSQL(m *pgdb.Model) (string, error) {
	names := []string{"id", "created_at", "updated_at", "path", "is_directory", "file_path", "size_bytes", "owner_id", "role", "permissions"}
	cols := make([]pgdb.ModelField, 0, len(names))
	for _, name := range names {
		f, ok := m.Field(name)
		if !ok {
			return "", fmt.Errorf("filesystem node model has no %q field", name)
		}
		cols = append(cols, f)
	}
	sql, _, err := m.Select(cols...).SQL()
	return sql, err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanNode(row rowScanner) (fsLib.Node, error) {
	var (
		n    fsLib.Node
		bits int32
	)
	err := row.Scan(&n.ID, &n.CreatedAt, &n.UpdatedAt, &n.Path, &n.IsDirectory, &n.FilePath, &n.SizeBytes, &n.OwnerID, &n.Role, &bits)
	n.Permissions = fsLib.Permissions(bits)
	return n, err
}

type nodeQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func loadNodeByID(ctx context.Context, m *pgdb.Model, q nodeQuerier, id int64) (fsLib.Node, bool, error) {
	sel, err := selectNodesSQL(m)
	if err != nil {
		return fsLib.Node{}, false, err
	}
	n, err := scanNode(q.QueryRow(ctx, sel+" WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return fsLib.Node{}, false, nil
	}
	if err != nil {
		return fsLib.Node{}, false, err
	}
	return n, true, nil
}

func loadSubtree(ctx context.Context, m *pgdb.Model, q nodeQuerier, parentPath string) ([]fsLib.Node, error) {
	sel, err := selectNodesSQL(m)
	if err != nil {
		return nil, err
	}
	var (
		query string
		args  []any
	)
	if parentPath == "" {
		query = sel + " ORDER BY public.nlevel(path), path"
	} else {
		query = sel + " WHERE path <@ $1::public.ltree AND path <> $1::public.ltree ORDER BY public.nlevel(path), path"
		args = []any{parentPath}
	}
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []fsLib.Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func deleteSubtreeTx(ctx context.Context, tx pgx.Tx, table, ltreePath string) ([]string, int64, error) {
	rows, err := tx.Query(ctx, `DELETE FROM `+table+` WHERE path <@ $1::public.ltree RETURNING file_path`, ltreePath)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var (
		keys  []string
		count int64
	)
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, 0, err
		}
		count++
		if key != "" {
			keys = append(keys, key)
		}
	}
	return keys, count, rows.Err()
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

type byteCounter struct {
	r io.Reader
	n int64
}

func (c *byteCounter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

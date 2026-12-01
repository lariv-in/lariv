package lib

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// NewNode describes a node to create. File is nil for folders.
type NewNode struct {
	Name        string
	Filename    string
	IsDirectory bool
	File        io.Reader
	Owner       *int64
	Role        *string
	Permissions Permissions
}

// ParentPath returns the ltree path above path, or "" for a root node.
func ParentPath(path string) string {
	i := strings.LastIndexByte(path, '.')
	if i < 0 {
		return ""
	}
	return path[:i]
}

// selectNodes returns the SELECT that scanNode reads. The columns come from the model, in the
// order scanNode expects.
func selectNodes(m *pgdb.Model) (string, error) {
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

// GetNode loads one node by ID.
func GetNode(ctx context.Context, m *pgdb.Model, q querier, id int64) (Node, bool, error) {
	sel, err := selectNodes(m)
	if err != nil {
		return Node{}, false, err
	}
	n, err := scanNode(q.QueryRow(ctx, sel+" WHERE id = $1", id))
	return found(n, err)
}

// NodeAtPath loads the node at an exact ltree path.
func NodeAtPath(ctx context.Context, m *pgdb.Model, q querier, path string) (Node, bool, error) {
	sel, err := selectNodes(m)
	if err != nil {
		return Node{}, false, err
	}
	n, err := scanNode(q.QueryRow(ctx, sel+" WHERE path = $1::public.ltree", path))
	return found(n, err)
}

func found(n Node, err error) (Node, bool, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return Node{}, false, nil
	}
	if err != nil {
		return Node{}, false, err
	}
	return n, true, nil
}

// ListChildren returns the direct children of parent (nil = root), folders first, then by
// name. A non-empty nameFilter searches every level inside parent (or the whole tree when parent
// is nil), excluding parent itself. A filter reads sizes, so it caches any size still missing,
// through store.
func ListChildren(ctx context.Context, m *pgdb.Model, q querier, store Filestore, parent *Node, onlyDirectories bool, nameFilter string) ([]Node, error) {
	var (
		sub     string
		subArgs []any
	)
	if nameFilter != "" {
		var err error
		sub, subArgs, err = nameMatchSubquery(ctx, q, store, m, nameFilter)
		if err != nil {
			return nil, err
		}
	}
	query, args, err := listChildrenSQL(m, parent, onlyDirectories, sub, subArgs)
	if err != nil {
		return nil, err
	}
	return queryNodes(ctx, q, query, args...)
}

// listChildrenSQL builds the SELECT query and arguments for ListChildren. When sub is non-empty,
// its placeholders start at $1, so subArgs must precede any argument added here.
func listChildrenSQL(m *pgdb.Model, parent *Node, onlyDirectories bool, sub string, subArgs []any) (string, []any, error) {
	sel, err := selectNodes(m)
	if err != nil {
		return "", nil, err
	}
	var (
		where []string
		args  []any
	)
	switch {
	case sub != "":
		args = append(args, subArgs...)
		where = append(where, "id IN ("+sub+")")
		if parent != nil {
			args = append(args, parent.Path)
			p := fmt.Sprintf("$%d::public.ltree", len(args))
			where = append(where, "path <@ "+p, "path <> "+p)
		}
	case parent == nil:
		where = append(where, "public.nlevel(path) = 1")
	default:
		args = append(args, parent.Path)
		where = append(where, "path <@ $1::public.ltree", "public.nlevel(path) = public.nlevel($1::public.ltree) + 1")
	}
	if onlyDirectories {
		where = append(where, "is_directory")
	}
	query := sel
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY is_directory DESC, filesystem.decode_label(path)"
	return query, args, nil
}

// Ancestors returns the path from the root down to n, including n. The order is root first.
func Ancestors(ctx context.Context, m *pgdb.Model, q querier, n Node) ([]Node, error) {
	sel, err := selectNodes(m)
	if err != nil {
		return nil, err
	}
	return queryNodes(ctx, q, sel+" WHERE path @> $1::public.ltree ORDER BY public.nlevel(path)", n.Path)
}

// Descendants returns every node below n, ordered by path, and never n itself.
func Descendants(ctx context.Context, m *pgdb.Model, q querier, n Node) ([]Node, error) {
	sel, err := selectNodes(m)
	if err != nil {
		return nil, err
	}
	return queryNodes(ctx, q, sel+" WHERE path <@ $1::public.ltree AND path <> $1::public.ltree ORDER BY path", n.Path)
}

// AllNodes returns every node in the filesystem, ordered by path.
func AllNodes(ctx context.Context, m *pgdb.Model, q querier) ([]Node, error) {
	sel, err := selectNodes(m)
	if err != nil {
		return nil, err
	}
	return queryNodes(ctx, q, sel+" ORDER BY path")
}

func queryNodes(ctx context.Context, q querier, query string, args ...any) ([]Node, error) {
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Create adds a folder or file under parent (nil = root). The blob is saved first and removed
// again if the row insert fails. A path clash returns ErrConflict.
func Create(ctx context.Context, m *pgdb.Model, pool *pgxpool.Pool, store Filestore, parent *Node, in NewNode) (Node, error) {
	if parent != nil && !parent.IsDirectory {
		return Node{}, validationf("%q is not a directory", parent.Name())
	}
	if !in.IsDirectory && in.File == nil {
		return Node{}, validationf("file upload is required")
	}
	name := SanitizeName(in.Name)
	if name == "" && in.File != nil {
		name = SanitizeName(in.Filename)
	}
	if name == "" {
		return Node{}, validationf("name is required")
	}
	label, err := EncodeLabel(name)
	if err != nil {
		return Node{}, err
	}
	path := JoinPath(parentPathOf(parent), label)
	if _, exists, err := NodeAtPath(ctx, m, pool, path); err != nil {
		return Node{}, err
	} else if exists {
		return Node{}, ErrConflict
	}

	var (
		key  string
		size *int64 // the stored blob's size, cached on the row; nil for a folder
	)
	if !in.IsDirectory {
		var stored int64
		key, stored, err = saveCounted(ctx, store, in.File, filepath.Ext(in.Filename))
		if err != nil {
			return Node{}, err
		}
		size = &stored
	}
	var id int64
	err = pool.QueryRow(ctx, `INSERT INTO `+m.TableIdent()+`
		(path, is_directory, file_path, size_bytes, owner_id, role, permissions)
		VALUES ($1::public.ltree, $2, $3, $4, $5, $6, $7) RETURNING id`,
		path, in.IsDirectory, key, size, in.Owner, in.Role, int32(in.Permissions)).Scan(&id)
	if err != nil {
		removeBlob(ctx, store, key)
		if isUniqueViolation(err) {
			return Node{}, ErrConflict
		}
		return Node{}, err
	}
	return loadCreated(ctx, m, pool, id)
}

// loadCreated reads back a row that was just inserted.
func loadCreated(ctx context.Context, m *pgdb.Model, q querier, id int64) (Node, error) {
	n, ok, err := GetNode(ctx, m, q, id)
	if err != nil {
		return Node{}, err
	}
	if !ok {
		return Node{}, fmt.Errorf("filesystem: node %d vanished after insert", id)
	}
	return n, nil
}

// Rename changes the last label of n and rewrites every descendant path. It can also replace
// a file's bytes. The old blob is removed only after the database change commits.
func Rename(ctx context.Context, m *pgdb.Model, pool *pgxpool.Pool, store Filestore, n Node, newName string, file io.Reader, filename string) (Node, error) {
	if n.IsDirectory && file != nil {
		return Node{}, validationf("cannot upload a file for a directory")
	}
	name := SanitizeName(newName)
	if name == "" {
		return Node{}, validationf("name is required")
	}
	label, err := EncodeLabel(name)
	if err != nil {
		return Node{}, err
	}
	newPath := JoinPath(ParentPath(n.Path), label)
	if newPath != n.Path {
		if _, exists, err := NodeAtPath(ctx, m, pool, newPath); err != nil {
			return Node{}, err
		} else if exists {
			return Node{}, ErrConflict
		}
	}
	var (
		newKey  string
		newSize *int64 // the new blob's size, cached with it; nil when the bytes are kept
	)
	if file != nil {
		var stored int64
		newKey, stored, err = saveCounted(ctx, store, file, filepath.Ext(filename))
		if err != nil {
			return Node{}, err
		}
		newSize = &stored
	}
	err = withTx(ctx, pool, func(tx pgx.Tx) error {
		if newPath != n.Path {
			if err := rewriteSubtree(ctx, m, tx, n.Path, newPath); err != nil {
				return err
			}
		}
		if file != nil {
			_, err := tx.Exec(ctx, "UPDATE "+m.TableIdent()+" SET file_path = $2, size_bytes = $3, updated_at = now() WHERE id = $1", n.ID, newKey, newSize)
			return err
		}
		return nil
	})
	if err != nil {
		removeBlob(ctx, store, newKey)
		if isUniqueViolation(err) {
			return Node{}, ErrConflict
		}
		return Node{}, err
	}
	if file != nil && n.FilePath != "" {
		removeBlobLogged(ctx, store, n.FilePath)
	}
	return loadCreated(ctx, m, pool, n.ID)
}

// Move reparents n under dest (nil = root). A move keeps the node's name. It is refused for a
// non-directory destination, for the node itself, and for a descendant of the node.
func Move(ctx context.Context, m *pgdb.Model, pool *pgxpool.Pool, n Node, dest *Node) (Node, error) {
	if dest != nil {
		if !dest.IsDirectory {
			return Node{}, validationf("destination must be a directory")
		}
		if dest.ID == n.ID {
			return Node{}, validationf("cannot move an item into itself")
		}
		if strings.HasPrefix(dest.Path, n.Path+".") {
			return Node{}, validationf("cannot move an item into its descendants")
		}
	}
	newPath := JoinPath(parentPathOf(dest), LastLabel(n.Path))
	if newPath == n.Path {
		return n, nil
	}
	if _, exists, err := NodeAtPath(ctx, m, pool, newPath); err != nil {
		return Node{}, err
	} else if exists {
		return Node{}, ErrConflict
	}
	err := withTx(ctx, pool, func(tx pgx.Tx) error {
		return rewriteSubtree(ctx, m, tx, n.Path, newPath)
	})
	if isUniqueViolation(err) {
		return Node{}, ErrConflict
	}
	if err != nil {
		return Node{}, err
	}
	return loadCreated(ctx, m, pool, n.ID)
}

// rewriteSubtree moves every path under oldPath to newPath, keeping the suffixes.
// ltree's subpath fails when the offset equals the path length, so the node itself is a
// separate branch of the CASE.
func rewriteSubtree(ctx context.Context, m *pgdb.Model, tx pgx.Tx, oldPath, newPath string) error {
	_, err := tx.Exec(ctx, `UPDATE `+m.TableIdent()+`
		SET path = CASE WHEN path = $1::public.ltree THEN $2::public.ltree
		                ELSE $2::public.ltree || public.subpath(path, public.nlevel($1::public.ltree)) END,
		    updated_at = now()
		WHERE path <@ $1::public.ltree`, oldPath, newPath)
	return err
}

// DeleteTree hard-deletes n and everything below it in one statement, then removes each file's
// blob. Blob failures are logged and do not fail the request.
func DeleteTree(ctx context.Context, m *pgdb.Model, pool *pgxpool.Pool, store Filestore, n Node) error {
	keys, err := deleteSubtrees(ctx, m, pool, n.Path, false)
	if err != nil {
		return err
	}
	for _, key := range keys {
		removeBlobLogged(ctx, store, key)
	}
	return nil
}

// DeleteChildren removes every direct child of parent and everything under them (nil = the root).
func DeleteChildren(ctx context.Context, m *pgdb.Model, pool *pgxpool.Pool, store Filestore, parent *Node) error {
	keys, err := deleteChildrenKeys(ctx, m, pool, parent)
	if err != nil {
		return err
	}
	for _, key := range keys {
		removeBlobLogged(ctx, store, key)
	}
	return nil
}

// deleteChildrenKeys deletes the children of parent (nil = the root) and returns the blob keys
// they held. It runs on q, so a caller can put it inside a transaction.
func deleteChildrenKeys(ctx context.Context, m *pgdb.Model, q querier, parent *Node) ([]string, error) {
	path := ""
	if parent != nil {
		path = parent.Path
	}
	return deleteSubtrees(ctx, m, q, path, true)
}

// deleteSubtrees deletes the subtree rooted at path. With strict set it deletes only the
// descendants and keeps path. An empty path with strict deletes the whole table.
func deleteSubtrees(ctx context.Context, m *pgdb.Model, q querier, path string, strict bool) ([]string, error) {
	table := m.TableIdent()
	var (
		query string
		args  []any
	)
	switch {
	case path == "" && strict:
		query = `DELETE FROM ` + table + ` RETURNING file_path`
	case strict:
		query = `DELETE FROM ` + table + ` WHERE path <@ $1::public.ltree AND path <> $1::public.ltree RETURNING file_path`
		args = append(args, path)
	default:
		query = `DELETE FROM ` + table + ` WHERE path <@ $1::public.ltree RETURNING file_path`
		args = append(args, path)
	}
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		if key != "" {
			keys = append(keys, key)
		}
	}
	return keys, rows.Err()
}

// SetAccess replaces owner, role, and bits on n. When recursive is set and n is a folder,
// the same values are written to every descendant.
func SetAccess(ctx context.Context, m *pgdb.Model, pool *pgxpool.Pool, n Node, owner *int64, role *string, bits Permissions, recursive bool) error {
	table := m.TableIdent()
	return withTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE `+table+` SET owner_id = $2, role = $3, permissions = $4, updated_at = now() WHERE id = $1`,
			n.ID, owner, role, int32(bits)); err != nil {
			return err
		}
		if !recursive || !n.IsDirectory {
			return nil
		}
		_, err := tx.Exec(ctx, `UPDATE `+table+` SET owner_id = $2, role = $3, permissions = $4, updated_at = now()
			WHERE path <@ $1::public.ltree AND path <> $1::public.ltree`, n.Path, owner, role, int32(bits))
		return err
	})
}

// SetAccessAll replaces owner, role, and bits on every node.
func SetAccessAll(ctx context.Context, m *pgdb.Model, pool *pgxpool.Pool, owner *int64, role *string, bits Permissions) error {
	_, err := pool.Exec(ctx, `UPDATE `+m.TableIdent()+` SET owner_id = $1, role = $2, permissions = $3, updated_at = now()`,
		owner, role, int32(bits))
	return err
}

// EnsureDirectoryPath walks the segments under parent, creating any folder that is missing,
// and returns the deepest folder (nil when there are no segments and parent is the root).
func EnsureDirectoryPath(ctx context.Context, m *pgdb.Model, pool *pgxpool.Pool, store Filestore, parent *Node, segments []string) (*Node, error) {
	node, _, err := ensureDirectoryPathOwned(ctx, m, pool, store, parent, segments, nil, nil)
	return node, err
}

// ensureDirectoryPathOwned is EnsureDirectoryPath that also gives each folder it creates the
// owner and role, and returns the folders it created, in order. Existing folders are untouched.
func ensureDirectoryPathOwned(ctx context.Context, m *pgdb.Model, pool *pgxpool.Pool, store Filestore, parent *Node, segments []string, owner *int64, role *string) (*Node, []Node, error) {
	current := parent
	var made []Node
	for _, segment := range segments {
		name := SanitizeName(segment)
		if name == "" {
			continue
		}
		label, err := EncodeLabel(name)
		if err != nil {
			return nil, made, err
		}
		existing, ok, err := NodeAtPath(ctx, m, pool, JoinPath(parentPathOf(current), label))
		if err != nil {
			return nil, made, err
		}
		if ok {
			if !existing.IsDirectory {
				return nil, made, ErrConflict
			}
			current = &existing
			continue
		}
		created, err := Create(ctx, m, pool, store, current, NewNode{Name: name, IsDirectory: true, Owner: owner, Role: role, Permissions: ForDirectory()})
		if err != nil {
			return nil, made, err
		}
		made = append(made, created)
		current = &created
	}
	return current, made, nil
}

// LoadPreferences returns the root row, creating the open default if it is missing.
func LoadPreferences(ctx context.Context, q querier) (Preferences, error) {
	const selectPrefs = `SELECT id, created_at, updated_at, owner_id, role, permissions FROM ` + preferencesTable + ` WHERE id = $1`
	prefs, err := scanPreferences(q.QueryRow(ctx, selectPrefs, rootPreferenceID))
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := q.Exec(ctx, `INSERT INTO `+preferencesTable+` (id, owner_id, role, permissions)
			VALUES ($1, NULL, NULL, $2) ON CONFLICT (id) DO NOTHING`, rootPreferenceID, int32(Legacy())); err != nil {
			return Preferences{}, err
		}
		return scanPreferences(q.QueryRow(ctx, selectPrefs, rootPreferenceID))
	}
	return prefs, err
}

// SavePreferences replaces owner, role, and bits on the root.
func SavePreferences(ctx context.Context, q querier, owner *int64, role *string, bits Permissions) error {
	if _, err := LoadPreferences(ctx, q); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `UPDATE `+preferencesTable+` SET owner_id = $2, role = $3, permissions = $4, updated_at = now() WHERE id = $1`,
		rootPreferenceID, owner, role, int32(bits))
	return err
}

func scanPreferences(row scanner) (Preferences, error) {
	var (
		p    Preferences
		bits int32
	)
	err := row.Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt, &p.OwnerID, &p.Role, &bits)
	p.Permissions = Permissions(bits)
	return p, err
}

func parentPathOf(n *Node) string {
	if n == nil {
		return ""
	}
	return n.Path
}

func withTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func removeBlob(ctx context.Context, store Filestore, key string) {
	if key != "" {
		_ = store.Delete(ctx, key)
	}
}

func removeBlobLogged(ctx context.Context, store Filestore, key string) {
	if err := store.Delete(ctx, key); err != nil {
		log.Printf("filesystem: delete blob %q: %v", key, err)
	}
}

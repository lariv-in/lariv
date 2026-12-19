package lib

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// accessKind selects the table that holds an item's access columns.
type accessKind struct {
	table    string
	notFound string
}

var (
	kindDocument = accessKind{table: "documents.documents", notFound: "document not found"}
	kindTemplate = accessKind{table: "documents.document_templates", notFound: "document template not found"}
)

// getAccess loads the owner, role, and bits of one item.
func getAccess(ctx context.Context, pool *pgxpool.Pool, kind accessKind, id int64) (Access, error) {
	var a Access
	var bits int32
	err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT owner_id, role, permissions FROM %s WHERE id = $1`, kind.table), id).
		Scan(&a.OwnerID, &a.Role, &bits)
	if errors.Is(err, pgx.ErrNoRows) {
		return Access{}, NotFoundError{Message: kind.notFound}
	}
	a.Permissions = Permissions(bits)
	return a, err
}

// setAccess replaces owner, role, and bits on one item.
func setAccess(ctx context.Context, pool *pgxpool.Pool, kind accessKind, id int64, a Access) error {
	tag, err := pool.Exec(ctx, fmt.Sprintf(`UPDATE %s SET owner_id = $1, role = $2, permissions = $3 WHERE id = $4`, kind.table),
		a.OwnerID, a.Role, int32(a.Permissions), id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: kind.notFound}
	}
	return nil
}

// setPermissionsAll replaces the bits on every item of a kind and keeps owner and role.
func setPermissionsAll(ctx context.Context, pool *pgxpool.Pool, kind accessKind, bits Permissions) error {
	_, err := pool.Exec(ctx, fmt.Sprintf(`UPDATE %s SET permissions = $1`, kind.table), int32(bits))
	return err
}

// DefaultAccess holds the bits new documents and new templates start with.
type DefaultAccess struct {
	// Document holds default_document_permissions from document_preferences.
	Document Permissions
	// Template holds default_template_permissions from document_preferences.
	Template Permissions
}

func loadDefaultAccess(ctx context.Context, pool *pgxpool.Pool) (DefaultAccess, error) {
	out := DefaultAccess{Document: DefaultNew(), Template: DefaultNew()}
	if pool == nil {
		return out, nil
	}
	var d, t int32
	err := pool.QueryRow(ctx, `SELECT default_document_permissions, default_template_permissions FROM documents.document_preferences WHERE id = 1`).Scan(&d, &t)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	return DefaultAccess{Document: Permissions(d), Template: Permissions(t)}, nil
}

func saveDefaultAccess(ctx context.Context, pool *pgxpool.Pool, d DefaultAccess) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO documents.document_preferences (id, created_at, updated_at, default_document_permissions, default_template_permissions)
		VALUES (1, now(), now(), $1, $2)
		ON CONFLICT (id) DO UPDATE SET
			default_document_permissions = EXCLUDED.default_document_permissions,
			default_template_permissions = EXCLUDED.default_template_permissions,
			updated_at = now()`, int32(d.Document), int32(d.Template))
	return err
}

// newAccess is the access a new item gets: the actor owns it, with the actor's role and the
// default bits. An absent actor gives an open item, for service callers.
func newAccess(actorID *int64, role string, bits Permissions) Access {
	if actorID == nil {
		return Access{Permissions: Legacy()}
	}
	a := Access{OwnerID: actorID, Permissions: bits}
	if role != "" {
		a.Role = &role
	}
	return a
}

func ownerName(ctx context.Context, pool *pgxpool.Pool, id *int64) string {
	if id == nil {
		return ""
	}
	var name string
	if err := pool.QueryRow(ctx, `SELECT name FROM users.users WHERE id = $1`, *id).Scan(&name); err != nil {
		return ""
	}
	return name
}

func ownerNames(ctx context.Context, pool *pgxpool.Pool, ids []*int64) (map[int64]string, error) {
	out := make(map[int64]string)
	if pool == nil {
		return out, nil
	}
	seen := make(map[int64]struct{})
	unique := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id == nil || *id <= 0 {
			continue
		}
		if _, ok := seen[*id]; ok {
			continue
		}
		seen[*id] = struct{}{}
		unique = append(unique, *id)
	}
	if len(unique) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `SELECT id, name FROM users.users WHERE id = ANY($1)`, unique)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

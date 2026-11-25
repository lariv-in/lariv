package lib

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	nodesTable       = "filesystem.filesystem_nodes"
	preferencesTable = "filesystem.filesystem_preferences"
	nodeNamesTable   = "filesystem_node_names"
	nodeColumns      = "id, created_at, updated_at, path::text, is_directory, file_path, owner_id, role, permissions"
	rootPreferenceID = 1
)

// Node is one VNode row. Its name is the decoded last label of Path. The hierarchy is
// the ltree path, so there is no parent foreign key.
type Node struct {
	ID          int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Path        string
	IsDirectory bool
	// FilePath is the blob key in the filestore. It is empty for folders.
	FilePath    string
	OwnerID     *int64
	Role        *string
	Permissions Permissions
}

// Name decodes the node's name from its last label. A corrupt label falls back to the raw label.
func (n Node) Name() string {
	name, err := DecodeLabel(LastLabel(n.Path))
	if err != nil {
		return LastLabel(n.Path)
	}
	return name
}

// Depth is the number of labels in the path. Root children have depth 1.
func (n Node) Depth() int {
	return labelCount(n.Path)
}

// Preferences is the singleton access row for the filesystem root (id 1).
type Preferences struct {
	ID          int64
	UpdatedAt   time.Time
	OwnerID     *int64
	Role        *string
	Permissions Permissions
}

// querier is satisfied by *pgxpool.Pool and pgx.Tx.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type scanner interface {
	Scan(dest ...any) error
}

func scanNode(row scanner) (Node, error) {
	var (
		n    Node
		bits int32
	)
	err := row.Scan(&n.ID, &n.CreatedAt, &n.UpdatedAt, &n.Path, &n.IsDirectory, &n.FilePath, &n.OwnerID, &n.Role, &bits)
	n.Permissions = Permissions(bits)
	return n, err
}

func labelCount(path string) int {
	if path == "" {
		return 0
	}
	count := 1
	for i := 0; i < len(path); i++ {
		if path[i] == '.' {
			count++
		}
	}
	return count
}

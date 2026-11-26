package lib

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

const (
	preferencesTable = "filesystem.filesystem_preferences"
	rootPreferenceID = 1
)

// Model returns the VNode column catalog stored at models / filesystem / node.
func Model(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "filesystem", "node")
	if !ok || model == nil {
		return nil, errors.New("filesystem node model not found")
	}
	return model, nil
}

// installModel registers the VNode model on the app. Its fields are the columns of
// filesystem_nodes, with two exceptions. name is an expression over path, because a name is the
// decoded ltree label. size is computed: pgdb never selects it, and Lucene totals it from the
// cached size_bytes of each file. path is read as text, because Lucene predicates need a text column.
func installModel(app *core.App) {
	id := &pgdb.Field[int64]{Column: "id", HasDef: true}
	createdAt := &pgdb.Field[time.Time]{Column: "created_at", HasDef: true}
	updatedAt := &pgdb.Field[time.Time]{Column: "updated_at", HasDef: true}
	path := &pgdb.Field[string]{Column: "path", Expression: "path::text", Required: true}
	name := &pgdb.Field[string]{Column: "name", Expression: "filesystem.decode_label(path)"}
	isDirectory := &pgdb.Field[bool]{Column: "is_directory", Required: true}
	filePath := &pgdb.Field[string]{Column: "file_path", HasDef: true}
	// sizeBytes caches a file's blob size. It is NULL for a folder, and for a file whose size is not
	// cached yet. cacheSizes fills it in from the Filestore on first read.
	sizeBytes := &pgdb.Field[*int64]{Column: "size_bytes"}
	ownerID := &pgdb.Field[*int64]{Column: "owner_id"}
	role := &pgdb.Field[*string]{Column: "role"}
	permissions := &pgdb.Field[int32]{Column: "permissions", Required: true}
	size := &pgdb.Field[pgdb.BinarySize]{
		Column:       "size",
		Computed:     true,
		ComputeNeeds: []pgdb.ModelField{path, isDirectory, sizeBytes},
		Compute:      sizeColumn(path, isDirectory, sizeBytes),
	}

	app.SetItem(&pgdb.Model{
		Schema:             "filesystem",
		Table:              "filesystem_nodes",
		DefaultSearchField: "name",
		// file_path is the internal blob key, and size_bytes is its cache. Both stay out of Lucene.
		// Lucene offers size instead, which totals folders.
		LuceneExclude: []string{"file_path", "size_bytes"},
		Fields: []pgdb.ModelField{
			id,
			createdAt,
			updatedAt,
			path,
			name,
			isDirectory,
			filePath,
			sizeBytes,
			ownerID,
			role,
			permissions,
			size,
		},
	}, "models", "filesystem", "node")
}

// Node is one VNode row. Its name is the decoded last label of Path. The hierarchy is
// the ltree path, so there is no parent foreign key.
type Node struct {
	ID          int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Path        string
	IsDirectory bool
	// FilePath is the blob key in the filestore. It is empty for folders.
	FilePath string
	// SizeBytes is the cached blob size of a file. It is nil for a folder, and for a file whose size
	// is not cached yet.
	SizeBytes   *int64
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
	CreatedAt   time.Time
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
	err := row.Scan(&n.ID, &n.CreatedAt, &n.UpdatedAt, &n.Path, &n.IsDirectory, &n.FilePath, &n.SizeBytes, &n.OwnerID, &n.Role, &bits)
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

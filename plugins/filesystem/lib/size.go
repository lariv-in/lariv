package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// sizeRow is what a node's size needs: its path, whether it is a folder, and its blob key.
type sizeRow struct {
	path  string
	isDir bool
	key   string
}

// sizeRowOf returns the size inputs of n.
func sizeRowOf(n Node) sizeRow {
	return sizeRow{path: n.Path, isDir: n.IsDirectory, key: n.FilePath}
}

// nodeSizes returns the size of each row, in order, as a pgdb.BinarySize or nil. A file's size is
// its blob's size, and nil when the blob is missing. A folder's size is the total of the blob sizes
// of every file below it. A missing blob adds nothing to its folders. rows must include every node
// below each folder it sizes.
func nodeSizes(ctx context.Context, store Filestore, rows []sizeRow) ([]any, error) {
	out := make([]any, len(rows))
	totals := map[string]pgdb.BinarySize{}
	for i, r := range rows {
		if r.isDir {
			continue
		}
		if r.key == "" {
			out[i] = pgdb.BinarySize(0)
			continue
		}
		n, err := store.Size(ctx, r.key)
		if errors.Is(err, ErrMissingBlob) {
			continue
		}
		if err != nil {
			return nil, err
		}
		size := pgdb.BinarySize(n)
		out[i] = size
		for p := ParentPath(r.path); p != ""; p = ParentPath(p) {
			totals[p] += size
		}
	}
	for i, r := range rows {
		if r.isDir {
			out[i] = totals[r.path]
		}
	}
	return out, nil
}

// sizeColumn is the Compute for the size field. Lucene passes it every row of the model, so each
// folder's total covers its whole subtree.
func sizeColumn(app *core.App, path, isDir, filePath pgdb.ModelField) func(context.Context, []pgdb.Row) ([]any, error) {
	return func(ctx context.Context, rows []pgdb.Row) ([]any, error) {
		inputs := make([]sizeRow, len(rows))
		for i, row := range rows {
			p, _ := row[path.Name()].(string)
			d, _ := row[isDir.Name()].(bool)
			k, _ := row[filePath.Name()].(string)
			inputs[i] = sizeRow{path: p, isDir: d, key: k}
		}
		store, err := StoreFromBus(app)
		if err != nil {
			return nil, err
		}
		return nodeSizes(ctx, store, inputs)
	}
}

// nodeSizeText is the human size of n. A folder's size is the total of the files below it, and
// "-" when that total cannot be read.
func (d deps) nodeSizeText(ctx context.Context, n Node) string {
	if !n.IsDirectory {
		return d.fileSizeText(ctx, n)
	}
	below, err := Descendants(ctx, d.model, d.pool, n)
	if err != nil {
		return "-"
	}
	rows := []sizeRow{sizeRowOf(n)}
	for _, b := range below {
		rows = append(rows, sizeRowOf(b))
	}
	sizes, err := nodeSizes(ctx, d.store, rows)
	if err != nil {
		return "-"
	}
	total, _ := sizes[0].(pgdb.BinarySize)
	return total.String()
}

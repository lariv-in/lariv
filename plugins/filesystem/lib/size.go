package lib

import (
	"context"
	"errors"
	"io"
	"log"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// sizeRow is what a node's size needs: its path, whether it is a folder, and its cached blob size.
type sizeRow struct {
	path  string
	isDir bool
	size  *int64
}

// sizeRowOf returns the size inputs of n.
func sizeRowOf(n Node) sizeRow {
	return sizeRow{path: n.Path, isDir: n.IsDirectory, size: n.SizeBytes}
}

// nodeSizes returns the size of each row, in order, as a pgdb.BinarySize or nil. A file's size is
// its cached blob size, and nil when none is cached. A folder's size is the total of the cached
// sizes of every file below it. A file with no cached size adds nothing to its folders. rows must
// include every node below each folder it sizes. It reads no bytes, so it never touches the Filestore.
func nodeSizes(rows []sizeRow) []any {
	out := make([]any, len(rows))
	totals := map[string]pgdb.BinarySize{}
	for i, r := range rows {
		if r.isDir || r.size == nil {
			continue
		}
		size := pgdb.BinarySize(*r.size)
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
	return out
}

// sizeColumn is the Compute for the size field. Lucene passes it every row of the model, so each
// folder's total covers its whole subtree. It reads only the cached sizes. cacheSizes fills in the
// uncached ones before Lucene runs, so Compute never needs the Filestore.
func sizeColumn(path, isDir, sizeBytes pgdb.ModelField) func(context.Context, []pgdb.Row) ([]any, error) {
	return func(_ context.Context, rows []pgdb.Row) ([]any, error) {
		inputs := make([]sizeRow, len(rows))
		for i, row := range rows {
			p, _ := row[path.Name()].(string)
			d, _ := row[isDir.Name()].(bool)
			inputs[i] = sizeRow{path: p, isDir: d, size: cachedSize(row[sizeBytes.Name()])}
		}
		return nodeSizes(inputs), nil
	}
}

// cachedSize reads a size_bytes value, which is nil when no size is cached.
func cachedSize(v any) *int64 {
	n, ok := v.(int64)
	if !ok {
		return nil
	}
	return &n
}

// sizeIndex is the size of every folder and the size of the whole filesystem, from one pass over
// the nodes.
type sizeIndex struct {
	folders map[string]pgdb.BinarySize // keyed by folder path
	total   pgdb.BinarySize
}

// sizeCache keeps the size index for one request. The listing, the detail page, and the sidebar
// all need it, so the request makes one pass over the filesystem instead of one per use.
type sizeCache struct {
	index sizeIndex
	ready bool
}

// loadSizes returns the size index, from the request's cache when it is already built.
func (d deps) loadSizes(ctx context.Context) (sizeIndex, error) {
	if d.sizes != nil && d.sizes.ready {
		return d.sizes.index, nil
	}
	if err := cacheSizes(ctx, d.model, d.pool, d.store); err != nil {
		return sizeIndex{}, err
	}
	nodes, err := AllNodes(ctx, d.model, d.pool)
	if err != nil {
		return sizeIndex{}, err
	}
	rows := make([]sizeRow, len(nodes))
	for i, n := range nodes {
		rows[i] = sizeRowOf(n)
	}
	sizes := nodeSizes(rows)
	idx := sizeIndex{folders: make(map[string]pgdb.BinarySize)}
	for i, n := range nodes {
		size, _ := sizes[i].(pgdb.BinarySize)
		if n.IsDirectory {
			idx.folders[n.Path] = size
		} else {
			idx.total += size
		}
	}
	if d.sizes != nil {
		d.sizes.index, d.sizes.ready = idx, true
	}
	return idx, nil
}

// nodeSizeText is the human size of n. A folder's size is the total of the files below it, and
// "-" when the sizes cannot be read.
func (d deps) nodeSizeText(ctx context.Context, n Node) string {
	if !n.IsDirectory {
		return d.fileSizeText(ctx, n)
	}
	idx, err := d.loadSizes(ctx)
	if err != nil {
		return "-"
	}
	return idx.folders[n.Path].String()
}

// fileSize returns the size of a file: its cached size when there is one. Otherwise it reads the
// blob's size once and caches it on the row. ok is false when the blob is missing.
func (d deps) fileSize(ctx context.Context, n Node) (int64, bool, error) {
	if n.SizeBytes != nil {
		return *n.SizeBytes, true, nil
	}
	size, ok, err := blobSize(ctx, d.store, n.FilePath)
	if err != nil || !ok {
		return 0, ok, err
	}
	if err := storeSize(ctx, d.model, d.pool, n.ID, n.FilePath, size); err != nil {
		// The size is still right. A failed cache write only means the next read asks the Filestore again.
		log.Printf("filesystem: cache size of node %d: %v", n.ID, err)
	}
	return size, true, nil
}

// cacheSizes reads the blob size of each file that has no cached size, and stores it on the row.
// It is the only path that asks the Filestore for a file's size, so every other size read is a
// cache hit. A missing blob leaves its file uncached, and that file has no size.
func cacheSizes(ctx context.Context, m *pgdb.Model, q querier, store Filestore) error {
	pending, err := uncachedFiles(ctx, m, q)
	if err != nil {
		return err
	}
	for _, f := range pending {
		size, ok, err := blobSize(ctx, store, f.key)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if err := storeSize(ctx, m, q, f.id, f.key, size); err != nil {
			return err
		}
	}
	return nil
}

// uncachedFile is a file whose size is not cached yet.
type uncachedFile struct {
	id  int64
	key string
}

// uncachedFiles lists the files with no cached size. It returns them all before any blob is read,
// so the query is closed before the caller writes to the table.
func uncachedFiles(ctx context.Context, m *pgdb.Model, q querier) ([]uncachedFile, error) {
	rows, err := q.Query(ctx, `SELECT id, file_path FROM `+m.TableIdent()+` WHERE NOT is_directory AND size_bytes IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uncachedFile
	for rows.Next() {
		var f uncachedFile
		if err := rows.Scan(&f.id, &f.key); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// blobSize returns the size of the blob at key. A file with no key holds no bytes, so its size is 0.
// ok is false when the blob is missing.
func blobSize(ctx context.Context, store Filestore, key string) (int64, bool, error) {
	if key == "" {
		return 0, true, nil
	}
	size, err := store.Size(ctx, key)
	if errors.Is(err, ErrMissingBlob) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return size, true, nil
}

// fetchFile opens the blob of a file node for reading, and refreshes the node's cached size to the
// size the Filestore reports for the bytes it opened. A failed refresh is logged, and the fetch
// still succeeds, because the bytes are right either way.
func fetchFile(ctx context.Context, m *pgdb.Model, q querier, store Filestore, n Node) (io.ReadCloser, int64, error) {
	body, size, err := store.Open(ctx, n.FilePath)
	if err != nil {
		return nil, 0, err
	}
	if err := storeSize(ctx, m, q, n.ID, n.FilePath, size); err != nil {
		log.Printf("filesystem: refresh size of node %d: %v", n.ID, err)
	}
	return body, size, nil
}

// storeSize records size as the cached size of the row id, whose blob key is key. It writes only when
// the cached value differs. It does nothing when the row's file has changed since it was read, so a
// stale read never overwrites a newer value.
func storeSize(ctx context.Context, m *pgdb.Model, q querier, id int64, key string, size int64) error {
	_, err := q.Exec(ctx, `UPDATE `+m.TableIdent()+` SET size_bytes = $2 WHERE id = $1 AND file_path = $3 AND size_bytes IS DISTINCT FROM $2`,
		id, size, key)
	return err
}

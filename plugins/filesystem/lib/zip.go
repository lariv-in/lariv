package lib

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

type zipEntry struct {
	name  string
	isDir bool
	node  *Node
}

// BuildZip archives everything under root (nil = the whole filesystem). Folders become
// "name/" entries, so empty folders survive a round trip. Returns the archive file name and bytes.
func BuildZip(ctx context.Context, m *pgdb.Model, q querier, store Filestore, root *Node) (string, []byte, error) {
	var (
		nodes []Node
		err   error
		base  int
	)
	if root == nil {
		nodes, err = AllNodes(ctx, m, q)
	} else {
		nodes, err = Descendants(ctx, m, q, *root)
		base = root.Depth()
	}
	if err != nil {
		return "", nil, err
	}
	var entries []zipEntry
	for i := range nodes {
		n := &nodes[i]
		rel, err := pathSuffix(n.Path, base)
		if err != nil {
			return "", nil, err
		}
		if n.IsDirectory {
			rel += "/"
		}
		entries = append(entries, zipEntry{name: rel, isDir: n.IsDirectory, node: n})
	}
	filename := "filesystem.zip"
	if root != nil {
		filename = root.Name() + ".zip"
	}
	data, err := writeArchive(ctx, m, q, store, entries)
	return filename, data, err
}

// BuildZipFromNodes archives a selection. Each selected folder becomes a top-level folder, and
// each selected file a top-level entry. Duplicate top-level names get a "-2" style suffix.
func BuildZipFromNodes(ctx context.Context, m *pgdb.Model, q querier, store Filestore, nodes []Node) (string, []byte, error) {
	var entries []zipEntry
	used := map[string]bool{}
	for i := range nodes {
		top := &nodes[i]
		name := allocateTopName(top.Name(), top.IsDirectory, used)
		if !top.IsDirectory {
			entries = append(entries, zipEntry{name: name, node: top})
			continue
		}
		stem := strings.TrimSuffix(name, "/")
		entries = append(entries, zipEntry{name: name, isDir: true, node: top})
		descendants, err := Descendants(ctx, m, q, *top)
		if err != nil {
			return "", nil, err
		}
		for j := range descendants {
			d := &descendants[j]
			rel, err := pathSuffix(d.Path, top.Depth())
			if err != nil {
				return "", nil, err
			}
			name := stem + "/" + rel
			if d.IsDirectory {
				name += "/"
			}
			entries = append(entries, zipEntry{name: name, isDir: d.IsDirectory, node: d})
		}
	}
	filename := "selection.zip"
	if len(nodes) == 1 {
		filename = nodes[0].Name() + ".zip"
	}
	data, err := writeArchive(ctx, m, q, store, entries)
	return filename, data, err
}

// pathSuffix decodes the labels of path after the first skip labels and joins them with "/".
func pathSuffix(path string, skip int) (string, error) {
	labels := strings.Split(path, ".")
	if skip > len(labels) {
		return "", fmt.Errorf("path %q is shorter than %d labels", path, skip)
	}
	parts := make([]string, 0, len(labels)-skip)
	for _, label := range labels[skip:] {
		name, err := DecodeLabel(label)
		if err != nil {
			return "", err
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, "/"), nil
}

// allocateTopName returns base, or base-2, base-3, ... when that name is taken.
// Folders keep a trailing slash.
func allocateTopName(base string, isDirectory bool, used map[string]bool) string {
	stem := strings.Trim(base, "/")
	format := func(n int) string {
		name := stem
		if n > 1 {
			name = fmt.Sprintf("%s-%d", stem, n)
		}
		if isDirectory {
			name += "/"
		}
		return name
	}
	for n := 1; ; n++ {
		name := format(n)
		if !used[name] {
			used[name] = true
			return name
		}
	}
}

func writeArchive(ctx context.Context, m *pgdb.Model, q querier, store Filestore, entries []zipEntry) ([]byte, error) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, entry := range entries {
		if entry.isDir {
			if _, err := writer.Create(entry.name); err != nil {
				return nil, err
			}
			continue
		}
		if err := writeFileEntry(ctx, m, q, store, writer, entry); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeFileEntry(ctx context.Context, m *pgdb.Model, q querier, store Filestore, writer *zip.Writer, entry zipEntry) error {
	dst, err := writer.Create(entry.name)
	if err != nil {
		return err
	}
	if entry.node.FilePath == "" {
		return nil
	}
	body, _, err := fetchFile(ctx, m, q, store, *entry.node)
	if err != nil {
		return err
	}
	defer body.Close()
	_, err = io.Copy(dst, body)
	return err
}

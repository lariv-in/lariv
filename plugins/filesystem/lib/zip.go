package lib

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	extract "github.com/hashicorp/go-extract"
	"github.com/jackc/pgx/v5/pgxpool"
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

// ArchiveResult is what an import reports: the detected format and go-extract's telemetry.
type ArchiveResult struct {
	Format    string
	Telemetry extract.TelemetryData
}

// ReplaceChildrenFromArchive deletes every child of parent (nil = root), then recreates them
// from an archive. The format is detected from the bytes, so zip, tar with any supported
// compression, 7z, rar, and bare compressed files all work. name is the uploaded file name,
// which names a bare compressed file: notes.txt.gz becomes notes.txt.
//
// Entries are staged, and their bytes written to the Filestore, before the node table changes.
// A bad archive therefore leaves the folder unchanged. publish, when set, receives the progress
// events for the import, ending with a done or failed event.
func ReplaceChildrenFromArchive(ctx context.Context, m *pgdb.Model, pool *pgxpool.Pool, store Filestore, parent *Node, name string, archive []byte, owner *int64, role *string, publish func(archiveProgress)) (ArchiveResult, error) {
	meter := newArchiveMeter(archive, publish)
	meter.report(true)
	target := newArchiveTarget(ctx, store, owner, role, meter)
	result, err := unpackArchive(ctx, target, archive, meter)
	if err == nil {
		meter.phase(phaseCommitting)
		err = target.commit(ctx, m, pool, parent, bareStreamName(name))
	}
	if err != nil {
		target.discard(ctx)
		meter.fail(err)
		return ArchiveResult{}, err
	}
	meter.done(result.Telemetry)
	return result, nil
}

// unpackArchive runs go-extract over archive into target and returns the telemetry it collects.
// Symlinks are denied and skipped, and each one is counted in the telemetry.
func unpackArchive(ctx context.Context, target *archiveTarget, archive []byte, meter *archiveMeter) (ArchiveResult, error) {
	var telemetry extract.TelemetryData
	cfg := extract.NewConfig(
		extract.WithTelemetryHook(func(_ context.Context, td *extract.TelemetryData) { telemetry = *td }),
		extract.WithDenySymlinkExtraction(true),
		extract.WithContinueOnUnsupportedFiles(true),
		// A bare compressed file has no permission bits of its own, so it gets the default.
		extract.WithCustomDecompressFileMode(defaultFileMode),
	)
	err := extract.UnpackTo(ctx, target, "", meter.source(archive), cfg)
	// A failure on the target side, such as a store error or a bad entry name, is reported as is.
	// go-extract only wraps it.
	if target.err != nil {
		return ArchiveResult{}, target.err
	}
	if err != nil {
		if errors.Is(err, extract.ErrNoExtractorFound) {
			return ArchiveResult{}, validationf("not a supported archive type")
		}
		return ArchiveResult{}, validationf("could not read the archive: %v", err)
	}
	return ArchiveResult{Format: telemetry.ExtractedType, Telemetry: telemetry}, nil
}

// bareStreamPlaceholder is the name go-extract gives the content of a bare compressed file. The
// library only derives a real name from a file on disk, and this input is bytes.
const bareStreamPlaceholder = "goextract-decompressed-content"

// compressionExts are the suffixes that bareStreamName removes from an upload's name.
var compressionExts = map[string]bool{
	".gz": true, ".bz2": true, ".xz": true, ".zst": true,
	".lz4": true, ".sz": true, ".br": true, ".zz": true,
}

// bareStreamName names a bare compressed file after its upload: notes.txt.gz becomes notes.txt.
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

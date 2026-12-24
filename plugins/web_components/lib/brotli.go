package lib

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/andybalholm/brotli"
)

// DecompressBrotli inflates a brotli-compressed byte slice.
func DecompressBrotli(data []byte) ([]byte, error) {
	return io.ReadAll(brotli.NewReader(bytes.NewReader(data)))
}

// ReadAsset reads filePath from fsys, transparently decompressing it when its
// name ends in ".br".
func ReadAsset(fsys fs.FS, filePath string) ([]byte, error) {
	data, err := fs.ReadFile(fsys, filePath)
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(filePath, ".br") {
		return data, nil
	}
	dec, err := DecompressBrotli(data)
	if err != nil {
		return nil, fmt.Errorf("decompress %s: %w", filePath, err)
	}
	return dec, nil
}

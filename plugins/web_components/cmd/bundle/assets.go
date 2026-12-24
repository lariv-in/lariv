package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/andybalholm/brotli"
)

// assetSpec pins one non-npm file. It is downloaded once and verified against SHA256.
type assetSpec struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Path   string `json:"path"`
}

// fetchAssets reads web/assets.json when present and ensures each pinned file exists
// with the expected SHA-256. Files that already match are not downloaded again.
func fetchAssets(root string, client *http.Client) error {
	data, err := os.ReadFile(filepath.Join(root, "web", "assets.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var specs []assetSpec
	if err := json.Unmarshal(data, &specs); err != nil {
		return fmt.Errorf("parse assets.json: %w", err)
	}
	for _, spec := range specs {
		if err := fetchAsset(root, spec, client); err != nil {
			return err
		}
	}
	return nil
}

// fetchAsset validates HTTPS and SHA-256 format, skips downloading when the
// destination already matches the pinned digest, and verifies the response before writing.
func fetchAsset(root string, spec assetSpec, client *http.Client) error {
	if !strings.HasPrefix(spec.URL, "https://") {
		return fmt.Errorf("asset %s: url must be https", spec.Path)
	}
	if len(spec.SHA256) != sha256.Size*2 {
		return fmt.Errorf("asset %s: sha256 must be 64 hex characters", spec.Path)
	}
	dest, err := pluginPath(root, spec.Path)
	if err != nil {
		return err
	}
	compress := strings.HasSuffix(dest, ".br")
	if existing, err := os.ReadFile(dest); err == nil {
		if compress {
			if dec, err := io.ReadAll(brotli.NewReader(bytes.NewReader(existing))); err == nil && digestHex(dec) == spec.SHA256 {
				return nil
			}
		} else if digestHex(existing) == spec.SHA256 {
			return nil
		}
	}
	fmt.Fprintf(os.Stderr, "asset %s\n", spec.Path)
	body, err := get(client, spec.URL, "")
	if err != nil {
		return fmt.Errorf("download %s: %w", spec.Path, err)
	}
	if got := digestHex(body); got != spec.SHA256 {
		return fmt.Errorf("asset %s: sha256 mismatch: got %s, want %s", spec.Path, got, spec.SHA256)
	}
	if compress {
		body, err = compressBrotli(body)
		if err != nil {
			return fmt.Errorf("brotli %s: %w", spec.Path, err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dest, body, 0o644)
}

func digestHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

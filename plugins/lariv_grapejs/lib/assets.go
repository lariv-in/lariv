package lib

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

//go:embed js/* vendor/*
var bundleFS embed.FS

const (
	componentFile     = "js/lariv-grapejs.js"
	assetsPlaceholder = `"__LARIV_GRAPEJS_ASSETS__"`
	cssKey            = "grapes.min.css"
	jsKey             = "grapes.min.js"
	cacheImmutable    = "public, max-age=31536000, immutable"
	cacheNoCache      = "no-cache"
)

// Tag is the custom element registered by this plugin.
const Tag = "lariv-grapejs"

type staticAsset struct {
	data        []byte
	contentType string
	version     string
}

type assetIndex map[string]staticAsset

type assetRefs struct {
	CSS string `json:"css"`
	JS  string `json:"js"`
}

// loadIndex builds and caches the vendored GrapesJS CSS/JS index once per process.
var loadIndex = sync.OnceValues(buildIndex)

func buildIndex() (assetIndex, error) {
	idx := assetIndex{}
	err := fs.WalkDir(bundleFS, "vendor", func(filePath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := bundleFS.ReadFile(filePath)
		if err != nil {
			return fmt.Errorf("read %s: %w", filePath, err)
		}
		key := strings.TrimPrefix(filePath, "vendor/")
		sum := sha256.Sum256(data)
		idx[key] = staticAsset{
			data:        data,
			contentType: contentTypeFor(filePath),
			version:     hex.EncodeToString(sum[:]),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, required := range []string{cssKey, jsKey} {
		if _, ok := idx[required]; !ok {
			return nil, fmt.Errorf("missing embedded asset %s; run go generate", required)
		}
	}
	return idx, nil
}

func contentTypeFor(filePath string) string {
	switch path.Ext(filePath) {
	case ".css":
		return "text/css; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

func assetURL(app *core.App, idx assetIndex, key string) (string, error) {
	a, ok := idx[key]
	if !ok {
		return "", fmt.Errorf("missing embedded asset %s", key)
	}
	href, err := httplib.Path(app, routeOwner, nameAsset, key)
	if err != nil {
		return "", err
	}
	return href + "?v=" + a.version, nil
}

// ComponentSource returns the lariv-grapejs bundle with the served GrapesJS CSS and JS URLs filled in.
func ComponentSource(app *core.App) (string, error) {
	src, err := bundleFS.ReadFile(componentFile)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", componentFile, err)
	}
	if !bytes.Contains(src, []byte(assetsPlaceholder)) {
		return "", fmt.Errorf("%s has no %s placeholder; run go generate", componentFile, assetsPlaceholder)
	}
	idx, err := loadIndex()
	if err != nil {
		return "", err
	}
	cssURL, err := assetURL(app, idx, cssKey)
	if err != nil {
		return "", err
	}
	jsURL, err := assetURL(app, idx, jsKey)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(assetRefs{CSS: cssURL, JS: jsURL})
	if err != nil {
		return "", err
	}
	literal, err := json.Marshal(string(payload))
	if err != nil {
		return "", err
	}
	return strings.Replace(string(src), assetsPlaceholder, string(literal), 1), nil
}

// AssetHandler serves the embedded GrapesJS CSS and JS under /grapejs/.
func AssetHandler() (http.Handler, error) {
	idx, err := loadIndex()
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("file")
		a, ok := idx[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		v := r.URL.Query().Get("v")
		switch {
		case v == "":
			w.Header().Set("Cache-Control", cacheNoCache)
		case v != a.version:
			http.NotFound(w, r)
			return
		default:
			w.Header().Set("Cache-Control", cacheImmutable)
		}
		w.Header().Set("Content-Type", a.contentType)
		w.Header().Set("ETag", `"`+a.version+`"`)
		http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(a.data))
	}), nil
}

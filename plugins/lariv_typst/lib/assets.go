package lib

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/* wasm/* fonts/*
var assetFS embed.FS

const (
	componentFile     = "js/lariv-typst.js.br"
	assetsPlaceholder = `"__LARIV_TYPST_ASSETS__"`
	compilerKey       = "typst_ts_web_compiler_bg.wasm"
	rendererKey       = "typst_ts_renderer_bg.wasm"
	fontsPrefix       = "fonts/"
	cacheImmutable    = "public, max-age=31536000, immutable"
	cacheNoCache      = "no-cache"
)

// Tag is the custom element this plugin registers.
const Tag = "lariv-typst"

// asset is one embedded file served under the asset route.
type asset struct {
	data        []byte // as stored; brotli-compressed when brotli is set
	contentType string
	brotli      bool   // data is a brotli stream, served with Content-Encoding: br
	version     string // hex SHA-256 of data; used as the ?v= query and the ETag
}

// assetIndex maps a file under the asset route ("typst_ts_web_compiler_bg.wasm", "fonts/X.otf") to its asset.
type assetIndex map[string]asset

// assetRefs is the JSON the component reads from its ASSETS literal.
type assetRefs struct {
	Compiler string   `json:"compiler"`
	Renderer string   `json:"renderer"`
	Fonts    []string `json:"fonts"`
}

// loadIndex builds and caches the embedded WASM and font asset index once per process.
var loadIndex = sync.OnceValues(buildIndex)

func buildIndex() (assetIndex, error) {
	idx := assetIndex{}
	for _, dir := range []string{"wasm", "fonts"} {
		err := fs.WalkDir(assetFS, dir, func(filePath string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			data, err := assetFS.ReadFile(filePath)
			if err != nil {
				return fmt.Errorf("read %s: %w", filePath, err)
			}
			key := filePath
			if dir == "wasm" {
				key = strings.TrimPrefix(filePath, "wasm/")
			}
			// "x.wasm.br" is served as "x.wasm" with Content-Encoding: br.
			isBrotli := path.Ext(key) == ".br"
			if isBrotli {
				key = strings.TrimSuffix(key, ".br")
			}
			sum := sha256.Sum256(data)
			idx[key] = asset{
				data:        data,
				contentType: contentTypeFor(key),
				brotli:      isBrotli,
				version:     hex.EncodeToString(sum[:]),
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	for _, required := range []string{compilerKey, rendererKey} {
		if _, ok := idx[required]; !ok {
			return nil, fmt.Errorf("missing embedded asset %s; run go generate", required)
		}
	}
	return idx, nil
}

type appAssets struct {
	mu  sync.RWMutex
	idx assetIndex
}

// ensureAppAssets returns the per-app mutable asset store cloned from the embedded index.
// When app is nil it returns an unattached clone (used by AssetHandler).
func ensureAppAssets(app *core.App) (*appAssets, error) {
	if app != nil {
		if store, ok := app.GetItem[*appAssets](routeOwner, "assets"); ok && store != nil {
			return store, nil
		}
	}
	base, err := loadIndex()
	if err != nil {
		return nil, err
	}
	store := &appAssets{idx: maps.Clone(base)}
	if app != nil {
		app.SetItem(store, routeOwner, "assets")
	}
	return store, nil
}

// mergeFonts adds extra fonts to the store, prefixing colliding filenames with 8 SHA-256 hex chars.
func (s *appAssets) mergeFonts(extra assetIndex) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, a := range extra {
		key := k
		if _, exists := s.idx[key]; exists {
			base := strings.TrimPrefix(k, fontsPrefix)
			key = fontsPrefix + a.version[:8] + "-" + base
		}
		s.idx[key] = a
	}
}

func (s *appAssets) snapshot() assetIndex {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return maps.Clone(s.idx)
}

func contentTypeFor(filePath string) string {
	switch strings.ToLower(path.Ext(filePath)) {
	case ".wasm":
		return "application/wasm"
	case ".otf":
		return "font/otf"
	case ".ttf":
		return "font/ttf"
	case ".ttc", ".otc":
		return "font/collection"
	default:
		return "application/octet-stream"
	}
}

// assetURL returns the cache-busted URL for one index key, resolved from the asset route.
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

// ComponentSource returns the lariv-typst bundle with the WASM and font URLs filled in.
// The asset route must already be registered on app. The version of the result is the SHA-256
// of this string, so a changed asset changes the script URL.
func ComponentSource(app *core.App) (string, error) {
	src, err := webcomponents.ReadAsset(assetFS, componentFile)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", componentFile, err)
	}
	if !bytes.Contains(src, []byte(assetsPlaceholder)) {
		return "", fmt.Errorf("%s has no %s placeholder; run go generate", componentFile, assetsPlaceholder)
	}
	store, err := ensureAppAssets(app)
	if err != nil {
		return "", err
	}
	idx := store.snapshot()
	compiler, err := assetURL(app, idx, compilerKey)
	if err != nil {
		return "", err
	}
	renderer, err := assetURL(app, idx, rendererKey)
	if err != nil {
		return "", err
	}
	fontKeys := make([]string, 0)
	for key := range idx {
		if strings.HasPrefix(key, fontsPrefix) {
			fontKeys = append(fontKeys, key)
		}
	}
	sort.Strings(fontKeys)
	refs := assetRefs{Compiler: compiler, Renderer: renderer, Fonts: make([]string, 0, len(fontKeys))}
	for _, key := range fontKeys {
		url, err := assetURL(app, idx, key)
		if err != nil {
			return "", err
		}
		refs.Fonts = append(refs.Fonts, url)
	}
	payload, err := json.Marshal(refs)
	if err != nil {
		return "", err
	}
	// Re-encode the JSON as a JS string literal so it can sit inside JSON.parse("...").
	literal, err := json.Marshal(string(payload))
	if err != nil {
		return "", err
	}
	return strings.Replace(string(src), assetsPlaceholder, string(literal), 1), nil
}

// AssetHandler serves the embedded WASM and font files under /typst/.
// A matching ?v= uses an immutable cache. A missing ?v= uses no-cache. A stale ?v= returns 404.
func AssetHandler() (http.Handler, error) {
	return AssetHandlerFor(nil)
}

// AssetHandlerFor serves embedded WASM/fonts plus any configured fonts registered on app.
func AssetHandlerFor(app *core.App) (http.Handler, error) {
	store, err := ensureAppAssets(app)
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("file")
		idx := store.snapshot()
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
		if a.brotli {
			w.Header().Set("Content-Encoding", "br")
		}
		// ServeContent handles If-None-Match, HEAD, and Range requests.
		http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(a.data))
	}), nil
}

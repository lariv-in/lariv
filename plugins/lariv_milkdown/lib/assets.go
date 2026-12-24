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
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/* css/*
var assetFS embed.FS

const (
	componentFile      = "js/lariv-milkdown.js.br"
	crepeComponentFile = "js/lariv-milkdown-crepe.js.br"
	assetsPlaceholder  = `"__LARIV_MILKDOWN_ASSETS__"`
	cacheImmutable     = "public, max-age=31536000, immutable"
	cacheNoCache       = "no-cache"
)

// Tag is the custom element this plugin registers.
const Tag = "lariv-milkdown"

// CrepeTag is the preconfigured Milkdown Crepe custom element this plugin registers.
const CrepeTag = "lariv-milkdown-crepe"

// cssOrder controls the stylesheet load order inside the shadow root so theme-nord overrides
// base ProseMirror and table styles.
var cssOrder = []string{
	"css/prosemirror.css",
	"css/tables.css",
	"css/theme-nord.css",
}

// crepeCSSOrder controls the stylesheet load order inside the Crepe shadow root.
var crepeCSSOrder = []string{
	"css/crepe.css",
}

// asset is one embedded file served under the asset route.
type asset struct {
	data        []byte // as stored; brotli-compressed when brotli is set
	contentType string
	brotli      bool   // data is a brotli stream, served with Content-Encoding: br
	version     string // hex SHA-256 of data; used as the ?v= query and the ETag
}

// assetIndex maps a file under the asset route ("css/theme-nord.css") to its asset.
type assetIndex map[string]asset

// assetRefs is the JSON the component reads from its ASSETS literal.
type assetRefs struct {
	CSS []string `json:"css"`
}

// loadIndex builds and caches the embedded CSS asset index once per process.
var loadIndex = sync.OnceValues(buildIndex)

func buildIndex() (assetIndex, error) {
	idx := assetIndex{}
	// Only css/ is served over HTTP; js/ bundles are embedded for ComponentSource injection.
	err := fs.WalkDir(assetFS, "css", func(filePath string, d fs.DirEntry, err error) error {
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
	for _, required := range append(append([]string{}, cssOrder...), crepeCSSOrder...) {
		if _, ok := idx[required]; !ok {
			return nil, fmt.Errorf("missing embedded asset %s; run go generate", required)
		}
	}
	return idx, nil
}

func contentTypeFor(filePath string) string {
	switch strings.ToLower(path.Ext(filePath)) {
	case ".css":
		return "text/css; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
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

// ComponentSource returns the lariv-milkdown bundle with the CSS asset URLs filled in.
// The asset route must already be registered on app. The version of the result is the SHA-256
// of this string, so a changed asset changes the script URL.
func ComponentSource(app *core.App) (string, error) {
	return componentSource(app, componentFile, cssOrder)
}

// CrepeComponentSource returns the lariv-milkdown-crepe bundle with the CSS asset URLs filled in.
// The asset route must already be registered on app.
func CrepeComponentSource(app *core.App) (string, error) {
	return componentSource(app, crepeComponentFile, crepeCSSOrder)
}

func componentSource(app *core.App, file string, cssKeys []string) (string, error) {
	src, err := webcomponents.ReadAsset(assetFS, file)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", file, err)
	}
	if !bytes.Contains(src, []byte(assetsPlaceholder)) {
		return "", fmt.Errorf("%s has no %s placeholder; run go generate", file, assetsPlaceholder)
	}
	idx, err := loadIndex()
	if err != nil {
		return "", err
	}
	refs := assetRefs{CSS: make([]string, 0, len(cssKeys))}
	for _, key := range cssKeys {
		u, err := assetURL(app, idx, key)
		if err != nil {
			return "", err
		}
		refs.CSS = append(refs.CSS, u)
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

// AssetHandler serves the embedded CSS files under /milkdown/.
// A matching ?v= uses an immutable cache. A missing ?v= uses no-cache. A stale ?v= returns 404.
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
		if a.brotli {
			w.Header().Set("Content-Encoding", "br")
		}
		// ServeContent handles If-None-Match, HEAD, and Range requests.
		http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(a.data))
	}), nil
}

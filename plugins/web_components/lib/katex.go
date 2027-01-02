package lib

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// KaTeX is served from this plugin so rendered Markdown math needs no CDN request.
// katex.css references url(fonts/KaTeX_*.woff2) relative to itself, so every asset
// lives under /web-components/katex/{name...}.
//
//go:embed vendor/katex/*
var katexFS embed.FS

type katexAsset struct {
	body        []byte
	contentType string
	brotli      bool
	version     string
}

var katexBundle, katexVersion = loadKatex()

func loadKatex() (map[string]katexAsset, string) {
	out := make(map[string]katexAsset)
	err := fs.WalkDir(katexFS, "vendor/katex", func(filePath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(filePath, "vendor/katex/")
		if rel == "LICENSE" {
			return nil
		}
		body, err := katexFS.ReadFile(filePath)
		if err != nil {
			return err
		}
		isBrotli := strings.HasSuffix(rel, ".br")
		servedName := strings.TrimSuffix(rel, ".br")
		contentType := katexContentType(servedName)
		if contentType == "" {
			return nil
		}
		sum := sha256.Sum256(body)
		out[servedName] = katexAsset{
			body:        body,
			contentType: contentType,
			brotli:      isBrotli,
			version:     hex.EncodeToString(sum[:8]),
		}
		return nil
	})
	if err != nil {
		panic("web_components: load embedded katex assets: " + err.Error())
	}
	jsAsset, ok := out["katex.min.js"]
	if !ok {
		panic("web_components: embedded katex asset missing: katex.min.js")
	}
	cssAsset, ok := out["katex.css"]
	if !ok {
		panic("web_components: embedded katex asset missing: katex.css")
	}
	return out, jsAsset.version + cssAsset.version
}

func katexContentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".woff2":
		return "font/woff2"
	default:
		return ""
	}
}

// KatexVersion identifies the embedded KaTeX JS and CSS bundle.
func KatexVersion() string {
	return katexVersion
}

// KatexHandler serves GET /web-components/katex/{name...}.
func KatexHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		asset, ok := katexBundle[r.PathValue("name")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		etag := `"` + asset.version + `"`
		w.Header().Set("Content-Type", asset.contentType)
		if asset.brotli {
			w.Header().Set("Content-Encoding", "br")
		}
		w.Header().Set("ETag", etag)
		if r.URL.Query().Get("v") == KatexVersion() {
			w.Header().Set("Cache-Control", cacheControlImmutable)
		} else {
			w.Header().Set("Cache-Control", cacheControlNoCache)
		}
		if match := r.Header.Get("If-None-Match"); match != "" && etagMatches(match, etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(asset.body)
	})
}

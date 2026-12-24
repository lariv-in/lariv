package lib

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"net/http"
)

// MapLibre GL JS is served from this plugin so the map components need no CDN script. The
// library loads its worker from "./maplibre-gl-worker.mjs" beside the module, so every file
// lives under one route.
//
//go:embed vendor/maplibre/*
var maplibreFS embed.FS

// maplibreAssets maps a served file name to its content type.
var maplibreAssets = map[string]string{
	"maplibre-gl.mjs":        "text/javascript; charset=utf-8",
	"maplibre-gl-worker.mjs": "text/javascript; charset=utf-8",
	"maplibre-gl.css":        "text/css; charset=utf-8",
}

type maplibreAsset struct {
	body        []byte
	contentType string
	version     string
}

var maplibreBundle = loadMaplibre()

// loadMaplibre reads and hashes all embedded MapLibre files once at package init,
// panicking if any expected asset is missing from vendor/maplibre/.
func loadMaplibre() map[string]maplibreAsset {
	out := make(map[string]maplibreAsset, len(maplibreAssets))
	for name, contentType := range maplibreAssets {
		body, err := maplibreFS.ReadFile("vendor/maplibre/" + name + ".br")
		if err != nil {
			panic("web_components: embedded maplibre asset missing: " + name)
		}
		sum := sha256.Sum256(body)
		out[name] = maplibreAsset{body: body, contentType: contentType, version: hex.EncodeToString(sum[:8])}
	}
	return out
}

// MaplibreVersion identifies the embedded MapLibre bundle. Browsers add it as ?v= to the
// module and stylesheet URLs, so a library update never serves a stale immutable copy.
func MaplibreVersion() string {
	return maplibreBundle["maplibre-gl.mjs"].version + maplibreBundle["maplibre-gl.css"].version
}

// MaplibreHandler serves GET /web-components/maplibre/{name}.
// A request whose ?v= equals MaplibreVersion is cached as immutable. The worker is requested
// with a version string chosen by MapLibre itself, so any other request revalidates by ETag.
func MaplibreHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		asset, ok := maplibreBundle[r.PathValue("name")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		etag := `"` + asset.version + `"`
		w.Header().Set("Content-Type", asset.contentType)
		w.Header().Set("Content-Encoding", "br")
		w.Header().Set("ETag", etag)
		if r.URL.Query().Get("v") == MaplibreVersion() {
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

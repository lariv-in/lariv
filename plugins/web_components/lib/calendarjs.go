package lib

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"net/http"
)

// CalendarJS stylesheet is served from this plugin so <lariv-calendar> needs no CDN link.
//
//go:embed vendor/calendarjs/*
var calendarjsFS embed.FS

var calendarjsAssets = map[string]string{
	"style.css": "text/css; charset=utf-8",
}

type calendarjsAsset struct {
	body        []byte
	contentType string
	version     string
}

var calendarjsBundle = loadCalendarJS()

func loadCalendarJS() map[string]calendarjsAsset {
	out := make(map[string]calendarjsAsset, len(calendarjsAssets))
	for name, contentType := range calendarjsAssets {
		body, err := calendarjsFS.ReadFile("vendor/calendarjs/" + name + ".br")
		if err != nil {
			panic("web_components: embedded calendarjs asset missing: " + name)
		}
		sum := sha256.Sum256(body)
		out[name] = calendarjsAsset{body: body, contentType: contentType, version: hex.EncodeToString(sum[:8])}
	}
	return out
}

// CalendarJSVersion identifies the embedded CalendarJS stylesheet bundle.
func CalendarJSVersion() string {
	return calendarjsBundle["style.css"].version
}

// CalendarJSHandler serves GET /web-components/calendarjs/{name}.
func CalendarJSHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		asset, ok := calendarjsBundle[r.PathValue("name")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		etag := `"` + asset.version + `"`
		w.Header().Set("Content-Type", asset.contentType)
		w.Header().Set("Content-Encoding", "br")
		w.Header().Set("ETag", etag)
		if r.URL.Query().Get("v") == CalendarJSVersion() {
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

package lib

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"html/template"
	"net/http"
	"regexp"
	"sync"

	tableroutline "github.com/dimmerz92/go-icons/tabler-outline"
)

var iconName = regexp.MustCompile(`^[a-z0-9-]+$`)

type cachedIcon struct {
	body string
	etag string
}

var (
	iconMu    sync.Mutex
	iconCache = map[string]cachedIcon{}
)

// IconSVG renders one Tabler outline icon and caches the result in memory indefinitely.
// name is the icon's kebab-case file name, such as "menu-2". The bool is false for an
// invalid or unknown name.
func IconSVG(name string) (body, etag string, ok bool) {
	if !iconName.MatchString(name) {
		return "", "", false
	}
	iconMu.Lock()
	defer iconMu.Unlock()
	if hit, found := iconCache[name]; found {
		return hit.body, hit.etag, true
	}
	rendered, err := renderIcon(name)
	if err != nil {
		return "", "", false
	}
	sum := sha256.Sum256([]byte(rendered))
	hit := cachedIcon{body: rendered, etag: `"` + hex.EncodeToString(sum[:]) + `"`}
	iconCache[name] = hit
	return hit.body, hit.etag, true
}

func renderIcon(name string) (string, error) {
	t, err := template.ParseFS(tableroutline.Templates, name+".html")
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, nil); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// IconHandler serves GET /web-components/icons/{name} as image/svg+xml.
func IconHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		body, etag, ok := IconSVG(r.PathValue("name"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", cacheControlNoCache)
		if match := r.Header.Get("If-None-Match"); match != "" && etagMatches(match, etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write([]byte(body))
	})
}

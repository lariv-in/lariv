package lib

import (
	"net/http"
	"strings"
)

const cacheControlImmutable = "public, max-age=31536000, immutable"
const cacheControlNoCache = "no-cache"

// Handler serves registered component JavaScript.
// A matching ?v= version uses immutable cache headers.
// A missing ?v= serves the current source with Cache-Control: no-cache
// so relative imports such as ./lariv-runtime.js resolve.
func Handler(reg Registry) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}

		name := r.PathValue("name")
		tag, ok := strings.CutSuffix(name, ".js")
		if !ok || tag == "" || strings.Contains(tag, "/") {
			http.NotFound(w, r)
			return
		}

		c, ok := reg[tag]
		if !ok {
			http.NotFound(w, r)
			return
		}

		v := r.URL.Query().Get("v")
		etag := `"` + c.Version + `"`
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("ETag", etag)

		if v == "" {
			w.Header().Set("Cache-Control", cacheControlNoCache)
		} else if v != c.Version {
			http.NotFound(w, r)
			return
		} else {
			w.Header().Set("Cache-Control", cacheControlImmutable)
			if match := r.Header.Get("If-None-Match"); match != "" && etagMatches(match, etag) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}

		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write([]byte(c.Source))
	})
}

func etagMatches(header, etag string) bool {
	for part := range strings.SplitSeq(header, ",") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "W/") {
			part = strings.TrimSpace(strings.TrimPrefix(part, "W/"))
		}
		if part == etag || part == "*" {
			return true
		}
	}
	return false
}

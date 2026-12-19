package lib

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
)

const cacheControlImmutable = "public, max-age=31536000, immutable"
const cacheControlNoCache = "no-cache"

// Handler serves registered component JavaScript.
// A matching ?v= version uses immutable cache headers and honors If-None-Match (304).
// A mismatched ?v= returns 404. A missing ?v= serves the current source with
// Cache-Control: no-cache so relative imports such as ./lariv-runtime.js resolve.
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
		_, _ = w.Write([]byte(rewriteImports(c.Source, reg)))
	})
}

// relativeImport matches a same-directory module specifier, "./lariv-input-text.js".
var relativeImport = regexp.MustCompile(`\./[a-z0-9-]+\.js`)

// rewriteImports pins relative imports to the dependency's versioned URL.
// The page loads each component as tag.js?v=<hash>. An unversioned import is a
// second module of the same file, so customElements.define runs twice.
func rewriteImports(source string, reg Registry) string {
	return rewriteImportVersions(source, func(name string) string {
		dep, ok := reg[name]
		if !ok {
			return ""
		}
		return dep.Version
	})
}

// pinVersions sets each version to the hash of the body Handler serves.
// That body includes dependency versions, so an icon change changes the URL of
// every component that imports it. An immutable cache of the old URL then
// cannot keep a stale copy registered.
func pinVersions(reg Registry) {
	done := map[string]string{}
	visiting := map[string]bool{}
	var version func(string) string
	version = func(name string) string {
		if v, ok := done[name]; ok {
			return v
		}
		c, ok := reg[name]
		if !ok {
			return ""
		}
		if visiting[name] {
			return c.Version
		}
		visiting[name] = true
		sum := sha256.Sum256([]byte(rewriteImportVersions(c.Source, version)))
		v := hex.EncodeToString(sum[:])
		done[name] = v
		delete(visiting, name)
		return v
	}
	for name, c := range reg {
		c.Version = version(name)
		reg[name] = c
	}
}

// rewriteImportVersions appends ?v=<version> to unversioned relative imports.
// Specifiers already followed by '?' are left untouched to avoid double query strings.
func rewriteImportVersions(source string, version func(string) string) string {
	locs := relativeImport.FindAllStringIndex(source, -1)
	if len(locs) == 0 {
		return source
	}
	var b strings.Builder
	last := 0
	for _, loc := range locs {
		start, end := loc[0], loc[1]
		b.WriteString(source[last:start])
		match := source[start:end]
		if end < len(source) && source[end] == '?' {
			b.WriteString(match)
			last = end
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(match, "./"), ".js")
		if v := version(name); v != "" {
			b.WriteString(match + "?v=" + v)
		} else {
			b.WriteString(match)
		}
		last = end
	}
	b.WriteString(source[last:])
	return b.String()
}

// etagMatches reports whether an If-None-Match header matches etag, stripping
// weak-validator ("W/") prefixes and honoring "*".
func etagMatches(header, etag string) bool {
	for part := range strings.SplitSeq(header, ",") {
		part = strings.TrimSpace(part)
		if after, ok := strings.CutPrefix(part, "W/"); ok {
			part = strings.TrimSpace(after)
		}
		if part == etag || part == "*" {
			return true
		}
	}
	return false
}

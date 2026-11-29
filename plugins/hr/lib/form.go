package lib

import (
	"maps"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
)

// requestValues reads form values for GET, QUERY (urlencoded/multipart), POST/PUT.
func requestValues(r *http.Request) url.Values {
	vals, _ := requestForm(r)
	return vals
}

// requestForm reads form values and uploaded file headers (first file per field) for GET, QUERY, POST/PUT.
func requestForm(r *http.Request) (url.Values, map[string]*multipart.FileHeader) {
	vals := url.Values{}
	files := map[string]*multipart.FileHeader{}
	// URL query params first (for, exclude on action URL, etc.)
	maps.Copy(vals, r.URL.Query())
	ct := r.Header.Get("Content-Type")
	if r.Method == http.MethodGet {
		return vals, files
	}
	if strings.HasPrefix(ct, "multipart/form-data") {
		mr, err := multipart.NewReader(r.Body, boundary(ct)).ReadForm(32 << 20)
		if err == nil {
			for k, v := range mr.Value {
				vals[k] = append(vals[k], v...)
			}
			for k, fhs := range mr.File {
				if len(fhs) > 0 && fhs[0] != nil && fhs[0].Filename != "" {
					files[k] = fhs[0]
				}
			}
		}
		return vals, files
	}
	if err := r.ParseForm(); err == nil {
		for k, v := range r.PostForm {
			vals[k] = append(vals[k], v...)
		}
	}
	return vals, files
}

func boundary(ct string) string {
	for part := range strings.SplitSeq(ct, ";") {
		part = strings.TrimSpace(part)
		if after, ok := strings.CutPrefix(part, "boundary="); ok {
			return strings.Trim(after, `"`)
		}
	}
	return ""
}

func first(vals url.Values, key string) string {
	if v := vals[key]; len(v) > 0 {
		return strings.TrimSpace(v[0])
	}
	return ""
}

func checkbox(vals url.Values, key string) bool {
	v := first(vals, key)
	return v == "1" || v == "true" || v == "on" || v == "yes"
}

func nullable(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

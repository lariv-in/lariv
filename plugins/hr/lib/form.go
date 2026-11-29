package lib

import (
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
)

// requestValues reads form values for GET, QUERY (urlencoded/multipart), POST/PUT.
func requestValues(r *http.Request) url.Values {
	vals := url.Values{}
	// URL query params first (for, exclude on action URL, etc.)
	for k, v := range r.URL.Query() {
		vals[k] = v
	}
	ct := r.Header.Get("Content-Type")
	if r.Method == http.MethodGet {
		return vals
	}
	if strings.HasPrefix(ct, "multipart/form-data") {
		mr, err := multipart.NewReader(r.Body, boundary(ct)).ReadForm(32 << 20)
		if err == nil {
			for k, v := range mr.Value {
				vals[k] = append(vals[k], v...)
			}
		}
		return vals
	}
	if err := r.ParseForm(); err == nil {
		for k, v := range r.PostForm {
			vals[k] = append(vals[k], v...)
		}
	}
	return vals
}

func boundary(ct string) string {
	for _, part := range strings.Split(ct, ";") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "boundary=") {
			return strings.Trim(strings.TrimPrefix(part, "boundary="), `"`)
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

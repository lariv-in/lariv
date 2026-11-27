package lib

import (
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func wantsDocument(r *http.Request) bool {
	if r.Method == httplib.MethodQuery {
		return false
	}
	dest := r.Header.Get("Sec-Fetch-Dest")
	return dest == "" || dest == "document"
}

func requestValues(r *http.Request) url.Values {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return r.URL.Query()
	}
	if r.Method == httplib.MethodQuery {
		ct := r.Header.Get("Content-Type")
		if strings.HasPrefix(ct, "multipart/form-data") {
			if mr, err := r.MultipartReader(); err == nil {
				vals := url.Values{}
				for {
					p, err := mr.NextPart()
					if err == io.EOF {
						break
					}
					if err != nil {
						break
					}
					b, _ := io.ReadAll(io.LimitReader(p, 1<<20))
					vals.Add(p.FormName(), string(b))
					_ = p.Close()
				}
				for k, v := range r.URL.Query() {
					if !vals.Has(k) {
						vals[k] = v
					}
				}
				return vals
			}
		}
		if body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)); err == nil {
			if vals, err := url.ParseQuery(string(body)); err == nil {
				for k, v := range r.URL.Query() {
					if !vals.Has(k) {
						vals[k] = v
					}
				}
				return vals
			}
		}
		return r.URL.Query()
	}
	_ = r.ParseForm()
	return r.Form
}

func parsePositiveInt64(raw string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

func parsePage(vals url.Values) (int, int) {
	page := 1
	if p, err := strconv.Atoi(strings.TrimSpace(vals.Get("page"))); err == nil && p > 0 {
		page = p
	}
	size := 25
	if s, err := strconv.Atoi(strings.TrimSpace(vals.Get("page_size"))); err == nil && s > 0 && s <= 200 {
		size = s
	}
	return page, size
}

func checkboxChecked(vals url.Values, key string) bool {
	if !vals.Has(key) {
		return false
	}
	v := strings.ToLower(strings.TrimSpace(vals.Get(key)))
	return v == "" || v == "1" || v == "true" || v == "on" || v == "yes"
}

var _ = (*multipart.Reader)(nil)

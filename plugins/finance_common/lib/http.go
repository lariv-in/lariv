package lib

import (
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// ParseRequestForm parses application/x-www-form-urlencoded or multipart/form-data request bodies.
func ParseRequestForm(r *http.Request) error {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		return r.ParseMultipartForm(32 << 20)
	}
	return r.ParseForm()
}

// RequestValues extracts form or query values from GET, POST, PUT, or QUERY requests.
// For QUERY requests, it parses the request body (bounded at 1 MiB) and fills any
// missing keys from URL query parameters.
func RequestValues(r *http.Request) url.Values {
	if r.Method == httplib.MethodQuery {
		vals := queryBodyValues(r)
		for k, v := range r.URL.Query() {
			if _, exists := vals[k]; !exists {
				vals[k] = v
			}
		}
		return vals
	}
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		_ = ParseRequestForm(r)
		if len(r.PostForm) > 0 {
			return r.PostForm
		}
		return r.Form
	}
	return r.URL.Query()
}

func queryBodyValues(r *http.Request) url.Values {
	if r.Body == nil {
		return url.Values{}
	}
	const maxBytes = 1 << 20
	ct := r.Header.Get("Content-Type")
	if mediaType, params, err := mime.ParseMediaType(ct); err == nil {
		if mediaType == "multipart/form-data" {
			boundary := params["boundary"]
			if boundary == "" {
				return url.Values{}
			}
			reader := multipart.NewReader(io.LimitReader(r.Body, maxBytes+1), boundary)
			form, err := reader.ReadForm(maxBytes)
			if err != nil {
				return url.Values{}
			}
			return form.Value
		}
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBytes))
	if err != nil || len(body) == 0 {
		return url.Values{}
	}
	vals, err := url.ParseQuery(string(body))
	if err != nil {
		return url.Values{}
	}
	return vals
}

// RoutePath resolves a route path, supporting both positional placeholder values and ("key", "value") pairs.
func RoutePath(app *core.App, owner, name string, values ...string) string {
	if p, err := httplib.Path(app, owner, name, values...); err == nil {
		return p
	}
	if len(values) >= 2 && len(values)%2 == 0 {
		pos := make([]string, 0, len(values)/2)
		for i := 1; i < len(values); i += 2 {
			pos = append(pos, values[i])
		}
		if p, err := httplib.Path(app, owner, name, pos...); err == nil {
			return p
		}
	}
	return ""
}

// ParseDatetime parses RFC3339 or HTML datetime-local / date strings into time.Time
// using loc for inputs without an explicit timezone offset.
func ParseDatetime(raw string, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}
	s := strings.TrimSpace(raw)
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date/time %q", raw)
}

// FormatDatetimeLocal formats a time.Time in loc for HTML <input type="datetime-local">.
func FormatDatetimeLocal(t time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	return t.In(loc).Format("2006-01-02T15:04")
}

// ParseOptionalDate parses an optional YYYY-MM-DD date string, returning nil when blank.
func ParseOptionalDate(raw string) (*time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil, fmt.Errorf("invalid date %q (expected YYYY-MM-DD)", raw)
	}
	return &t, nil
}

// FormatOptionalDate formats an optional date as YYYY-MM-DD, returning "" when nil.
func FormatOptionalDate(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

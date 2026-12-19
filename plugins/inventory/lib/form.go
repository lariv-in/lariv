package lib

import (
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// requestValues extracts form values by HTTP method: QUERY reads the bounded
// request body (1 MiB) and fills missing keys from the URL query string;
// POST/PUT parse form/multipart data; GET reads the URL query string.
func requestValues(r *http.Request) url.Values {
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
		ct := r.Header.Get("Content-Type")
		if strings.HasPrefix(ct, "multipart/form-data") {
			_ = r.ParseMultipartForm(32 << 20)
		} else {
			_ = r.ParseForm()
		}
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
	if mediaType, params, err := mime.ParseMediaType(ct); err == nil && mediaType == "multipart/form-data" {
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

func routePath(app *core.App, name string, values ...string) string {
	if p, err := httplib.Path(app, routeOwner, name, values...); err == nil {
		return p
	}
	if len(values) >= 2 && len(values)%2 == 0 {
		pos := make([]string, 0, len(values)/2)
		for i := 1; i < len(values); i += 2 {
			pos = append(pos, values[i])
		}
		if p, err := httplib.Path(app, routeOwner, name, pos...); err == nil {
			return p
		}
	}
	return ""
}

func externalPath(app *core.App, owner, name string, values ...string) string {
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

func parsePositiveInt64(raw string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func parseIDList(values []string) []int64 {
	var out []int64
	for _, raw := range values {
		for _, part := range strings.Split(raw, ",") {
			if id := parsePositiveInt64(part); id > 0 {
				out = append(out, id)
			}
		}
	}
	return dedupeIDs(out)
}

func parseDatetime(raw string, loc *time.Location) (time.Time, error) {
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

func formatDatetimeLocal(t time.Time, loc *time.Location) string {
	if t.IsZero() {
		return ""
	}
	if loc == nil {
		loc = time.UTC
	}
	return t.In(loc).Format("2006-01-02T15:04")
}

func parsePage(vals url.Values) (int, int) {
	return webcomponents.ParsePage(vals.Get("page")), webcomponents.ParsePageSize(vals.Get("page_size"))
}

func optionalTime(raw string, loc *time.Location) (*time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	t, err := parseDatetime(raw, loc)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func idString(id *int64) string {
	if id == nil || *id <= 0 {
		return ""
	}
	return strconv.FormatInt(*id, 10)
}

func pageHref(action string, page, size int, q, sort string, cols []webcomponents.ColumnOption, extra url.Values) string {
	vals := url.Values{}
	if q != "" {
		vals.Set("q", q)
	}
	if sort != "" {
		vals.Set("sort", sort)
	}
	if page > 1 {
		vals.Set("page", strconv.Itoa(page))
	}
	if size != webcomponents.ParsePageSize("") {
		vals.Set("page_size", strconv.Itoa(size))
	}
	var enabled []string
	for _, col := range cols {
		if col.Enabled {
			enabled = append(enabled, col.Key)
		}
	}
	if len(enabled) > 0 {
		vals.Set("columns", strings.Join(enabled, ","))
	}
	for k, vs := range extra {
		for _, v := range vs {
			vals.Add(k, v)
		}
	}
	if len(vals) == 0 {
		return action
	}
	return action + "?" + vals.Encode()
}

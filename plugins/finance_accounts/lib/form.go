package lib

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// requestValues extracts form or query values across GET, HEAD, POST, and RFC 10008
// QUERY requests, capping QUERY body/part reads at 1 MiB and falling back to URL query keys.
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
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		_ = r.ParseMultipartForm(32 << 20)
	} else {
		_ = r.ParseForm()
	}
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
	return webcomponents.ParsePage(vals.Get("page")), webcomponents.ParsePageSize(vals.Get("page_size"))
}

func checkboxChecked(vals url.Values, key string) bool {
	if !vals.Has(key) {
		return false
	}
	v := strings.ToLower(strings.TrimSpace(vals.Get(key)))
	return v == "" || v == "1" || v == "true" || v == "on" || v == "yes"
}

var _ = (*multipart.Reader)(nil)

func friendlyDBError(err error) string {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pgErr.Code {
		case "23505":
			switch pgErr.ConstraintName {
			case "accounts_code_key":
				return "An account with that code already exists."
			case "currencies_code_key":
				return "A currency with that code already exists."
			default:
				return "A record with that value already exists."
			}
		case "23503", "23001":
			return "This record is referenced by existing entries and cannot be deleted."
		}
	}
	return err.Error()
}

package lib

import (
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// forIDPattern matches a foreign-key widget id safe to echo into HTML and a query string.
var forIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// SanitizeForID returns id when it is a safe widget id, and "" otherwise.
func SanitizeForID(id string) string {
	id = strings.TrimSpace(id)
	if !forIDPattern.MatchString(id) {
		return ""
	}
	return id
}

// ForID reads the picker target from the for query, then the target_input alias.
func ForID(r *http.Request) string {
	if r == nil || r.URL == nil {
		return ""
	}
	id := SanitizeForID(r.URL.Query().Get("for"))
	if id == "" {
		id = SanitizeForID(r.URL.Query().Get("target_input"))
	}
	return id
}

// QueryName is the typed typeahead text passed to a create form as Name.
func QueryName(r *http.Request) string {
	if r == nil || r.URL == nil {
		return ""
	}
	return strings.TrimSpace(r.URL.Query().Get("Name"))
}

// PrefilledName keeps current when it is non-empty, otherwise the Name query.
func PrefilledName(current string, r *http.Request) string {
	if strings.TrimSpace(current) != "" {
		return current
	}
	return QueryName(r)
}

// AppendQuery sets key=value on rawURL. An empty key or value leaves rawURL unchanged.
func AppendQuery(rawURL, key, value string) string {
	if key == "" || value == "" {
		return rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	return u.String()
}

// pickerStateKeys are the query parameters that tie a picker to its target and mode. A pager link
// has to carry them or page two stops reporting its selection to the widget that opened the picker.
var pickerStateKeys = []string{"for", "multi", "exclude", "group", "leaf", "journal_id", "job_id"}

// PickerBase returns base with the picker state found in vals (see pickerStateKeys) set on its
// query. Hand the result to a pager href builder so every page link keeps the picker state.
// The for value is sanitized, and an empty value is dropped.
func PickerBase(base string, vals url.Values) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	q := u.Query()
	for _, key := range pickerStateKeys {
		v := strings.TrimSpace(vals.Get(key))
		if key == "for" {
			v = SanitizeForID(v)
		}
		if v != "" {
			q.Set(key, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// WithFor appends the request's picker target onto rawURL.
func WithFor(rawURL string, r *http.Request) string {
	return AppendQuery(rawURL, "for", ForID(r))
}

// RespondFkeyCreated writes the picker success element. It returns false, and writes
// nothing, when forID is not a safe widget id — the caller then redirects.
func RespondFkeyCreated(w http.ResponseWriter, forID, value, display string, extra map[string]string) bool {
	return respondFkeyCreated(w, nil, nil, forID, value, display, extra)
}

// RespondFkeyCreatedRequest writes the picker success element, including the lariv-fk-created
// module script tag when r carries the app on its context. It returns false, and writes nothing,
// when ForID(r) is not a safe widget id.
func RespondFkeyCreatedRequest(w http.ResponseWriter, r *http.Request, value, display string, extra map[string]string) bool {
	var app *core.App
	var ctx context.Context
	if r != nil {
		ctx = r.Context()
		if a, ok := httplib.AppFromContext(ctx); ok {
			app = a
		}
	}
	return respondFkeyCreated(w, app, ctx, ForID(r), value, display, extra)
}

func respondFkeyCreated(w http.ResponseWriter, app *core.App, ctx context.Context, forID, value, display string, extra map[string]string) bool {
	forID = SanitizeForID(forID)
	if forID == "" {
		return false
	}
	var b strings.Builder
	b.WriteString("<lariv-fk-created")
	writeAttr(&b, "for", forID)
	writeAttr(&b, "value", value)
	writeAttr(&b, "display", display)
	if encoded := encodeExtras(extra); encoded != "" {
		writeAttr(&b, "extras", encoded)
	}
	b.WriteString("></lariv-fk-created>")
	body := []byte(b.String())
	if app != nil {
		if ctx == nil {
			ctx = context.Background()
		}
		if reg, err := FromApp(app); err == nil {
			if enriched, err := fillSlot(app, ctx, body, reg, templ.GetNonce(ctx)); err == nil {
				body = enriched
			}
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
	return true
}

// FinishFkeyOrRedirect fills the picker field when r carries a target, and otherwise
// redirects to detailURL.
func FinishFkeyOrRedirect(w http.ResponseWriter, r *http.Request, value, display, detailURL string, extra map[string]string) {
	if RespondFkeyCreatedRequest(w, r, value, display, extra) {
		return
	}
	http.Redirect(w, r, detailURL, http.StatusSeeOther)
}

func writeAttr(b *strings.Builder, name, value string) {
	b.WriteByte(' ')
	b.WriteString(name)
	b.WriteString(`="`)
	b.WriteString(html.EscapeString(value))
	b.WriteByte('"')
}

func encodeExtras(extra map[string]string) string {
	if len(extra) == 0 {
		return ""
	}
	clean := make(map[string]string, len(extra))
	for k, v := range extra {
		if k == "" {
			continue
		}
		clean[k] = v
	}
	if len(clean) == 0 {
		return ""
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return ""
	}
	return string(raw)
}

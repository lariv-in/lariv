package lib

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_products/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func installFragments(app *core.App) error {
	if err := httplib.Register(app, fragments.FragDocument, httplib.HTMLFragFunc(renderDocument)); err != nil {
		return err
	}
	if err := httplib.Register(app, fragments.FragNav, httplib.HTMLFragFunc(renderNav)); err != nil {
		return err
	}
	return httplib.Register(app, fragments.FragBody, httplib.HTMLFragFunc(renderBody))
}

func renderDocument(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Shell(app, ctx, fragments.PageFrom(ctx)))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Nav(fragments.PageFrom(ctx)))
}

func renderBody(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Body(fragments.PageFrom(ctx)))
}

func wantsDocument(r *http.Request) bool {
	if r.Method == httplib.MethodQuery {
		return false
	}
	dest := r.Header.Get("Sec-Fetch-Dest")
	return dest == "" || dest == "document"
}

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if httplib.IsPartial(r) || !wantsDocument(r) {
		name = fragments.FragBody
	}
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	httplib.HTMLFragHandler(name).ServeHTTP(w, r.WithContext(ctx))
}

func renderFormError(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	page.Modal = false
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	var doc templ.Component
	if httplib.IsPartial(r) || !wantsDocument(r) {
		doc = renderBody(app, ctx)
	} else {
		doc = renderDocument(app, ctx)
	}
	var buf bytes.Buffer
	if err := doc.Render(ctx, &buf); err != nil {
		log.Printf("finance_products: render error fragment: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_, _ = w.Write(buf.Bytes())
}

func accountingSidebar(app *core.App) templ.Component {
	items := collectAccountingSidebar(app)
	sec := fragments.SidebarSection{Title: "Accounting"}
	for _, it := range items {
		href, err := httplib.PathForKey(app, it.RouteKey)
		if err != nil || href == "" {
			continue
		}
		sec.Items = append(sec.Items, fragments.SidebarItem{
			Title:  it.Label,
			Href:   href,
			Active: it.Key == "products",
		})
	}
	return fragments.Sidebar(fragments.SidebarView{Sections: []fragments.SidebarSection{sec}})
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

func parseIDList(raw string) []int64 {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	seen := map[int64]bool{}
	var out []int64
	for _, part := range strings.Split(raw, ",") {
		if id := parsePositiveInt64(part); id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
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

func formatID(id int64) string { return strconv.FormatInt(id, 10) }

func luceneSchema(app *core.App) string {
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "product")
	if !ok || m == nil {
		return "{}"
	}
	s, err := m.LuceneSchema()
	if err != nil {
		return "{}"
	}
	return s
}

func buildPaginationHrefs(base string, page, pages int, query, sort string, cols []webcomponents.ColumnOption) (string, string) {
	mk := func(p int) string {
		params := fmt.Sprintf("page=%d", p)
		if query != "" {
			params += "&q=" + url.QueryEscape(query)
		}
		if sort != "" {
			params += "&sort=" + url.QueryEscape(sort)
		}
		var enabled []string
		for _, c := range cols {
			if c.Enabled {
				enabled = append(enabled, c.Key)
			}
		}
		if len(enabled) > 0 {
			params += "&columns=" + url.QueryEscape(strings.Join(enabled, ","))
		}
		if strings.Contains(base, "?") {
			return base + "&" + params
		}
		return base + "?" + params
	}
	var prev, next string
	if page > 1 {
		prev = mk(page - 1)
	}
	if page < pages {
		next = mk(page + 1)
	}
	return prev, next
}

func internalError(w http.ResponseWriter, action string, err error) {
	log.Printf("finance_products: %s: %v", action, err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

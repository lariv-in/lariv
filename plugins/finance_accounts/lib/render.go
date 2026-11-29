package lib

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_accounts/lib/fragments"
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

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	w.Header().Set("Cache-Control", "no-store")
	isPartial := httplib.IsPartial(r)
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if isPartial {
		name = fragments.FragBody
	}
	page.Modal = page.Modal && r.Method == http.MethodGet && isPartial
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	httplib.HTMLFragHandler(name).ServeHTTP(w, r.WithContext(ctx))
}

func renderFormError(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	page.Modal = false
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	var doc templ.Component
	if httplib.IsPartial(r) {
		doc = renderBody(app, ctx)
	} else {
		doc = renderDocument(app, ctx)
	}
	var buf bytes.Buffer
	if err := doc.Render(ctx, &buf); err != nil {
		log.Printf("finance_accounts: render error fragment: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_, _ = w.Write(buf.Bytes())
}

func resolveAccountingSidebarItem(app *core.App, it SidebarItem, activeKey string) (fragments.SidebarItem, bool) {
	if len(it.Children) > 0 {
		out := fragments.SidebarItem{Title: it.Label}
		for _, ch := range it.Children {
			resolved, ok := resolveAccountingSidebarItem(app, ch, activeKey)
			if !ok {
				continue
			}
			if resolved.Active {
				out.Open = true
			}
			out.Children = append(out.Children, resolved)
		}
		if len(out.Children) == 0 {
			return fragments.SidebarItem{}, false
		}
		return out, true
	}
	href, err := httplib.PathForKey(app, it.RouteKey)
	if err != nil || href == "" {
		return fragments.SidebarItem{}, false
	}
	return fragments.SidebarItem{
		Title:  it.Label,
		Href:   href,
		Active: it.Key == activeKey,
	}, true
}

func accountingSidebar(app *core.App, activeKey string) templ.Component {
	items := collectSidebarItems(app)
	sec := fragments.SidebarSection{Title: "Accounting"}
	for _, it := range items {
		if resolved, ok := resolveAccountingSidebarItem(app, it, activeKey); ok {
			sec.Items = append(sec.Items, resolved)
		}
	}
	return fragments.Sidebar(fragments.SidebarView{Sections: []fragments.SidebarSection{sec}})
}

func luceneSchema(app *core.App, modelName string) string {
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, modelName)
	if !ok || m == nil {
		return "{}"
	}
	s, err := m.LuceneSchema()
	if err != nil {
		return "{}"
	}
	return s
}

func formatID(id int64) string {
	return strconv.FormatInt(id, 10)
}

func pageHref(base string, page int, query, sort string, cols []webcomponents.ColumnOption) string {
	params := fmt.Sprintf("page=%d", page)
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

func buildPaginationHrefs(base string, page, pages int, query, sort string, cols []webcomponents.ColumnOption) (string, string) {
	var prev, next string
	if page > 1 {
		prev = pageHref(base, page-1, query, sort, cols)
	}
	if page < pages {
		next = pageHref(base, page+1, query, sort, cols)
	}
	return prev, next
}

func buildPageLinks(base string, page, pages int, query, sort string, cols []webcomponents.ColumnOption) []fragments.PageLink {
	if pages <= 1 {
		return nil
	}
	links := make([]fragments.PageLink, 0, pages)
	for p := 1; p <= pages; p++ {
		links = append(links, fragments.PageLink{
			Label:   strconv.Itoa(p),
			Href:    pageHref(base, p, query, sort, cols),
			Current: p == page,
		})
	}
	return links
}

func modelByName(app *core.App, name string) (*pgdb.Model, error) {
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, name)
	if !ok || m == nil {
		return nil, fmt.Errorf("model %s not found", name)
	}
	return m, nil
}

func internalError(w http.ResponseWriter, action string, err error) {
	log.Printf("finance_accounts: %s: %v", action, err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

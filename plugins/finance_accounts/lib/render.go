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
		log.Printf("finance_accounts: render error fragment: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_, _ = w.Write(buf.Bytes())
}

func accountingSidebar(app *core.App, activeKey string) templ.Component {
	items := collectSidebarItems(app)
	sec := fragments.SidebarSection{Title: "Accounting"}
	for _, it := range items {
		href, err := httplib.PathForKey(app, it.RouteKey)
		if err != nil || href == "" {
			continue
		}
		sec.Items = append(sec.Items, fragments.SidebarItem{
			Title:  it.Label,
			Href:   href,
			Active: it.Key == activeKey,
		})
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

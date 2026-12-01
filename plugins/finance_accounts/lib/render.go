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
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		view := fragments.SidebarView{Sections: []fragments.SidebarSection{accountingSection(app, ctx, activeKey)}}
		return fragments.Sidebar(view).Render(ctx, w)
	})
}

func journalEntryCrumbs(app *core.App, journalID int64, journalName string, entryID int64) []fragments.Crumb {
	return []fragments.Crumb{
		{Label: "Journals", Href: routePath(app, nameJournalsList)},
		{Label: fmt.Sprintf("%s (#%d)", strings.TrimSpace(journalName), journalID), Href: routePath(app, nameJournalDetail, "id", formatID(journalID))},
		{Label: "#" + formatID(entryID)},
	}
}

func recordTitle(prefix, name string, id int64) string {
	label := strings.TrimSpace(name)
	if label == "" {
		label = "#" + formatID(id)
	}
	return prefix + label
}

func namedRecordSidebar(app *core.App, moduleKey, menuTitle, itemTitle, href string) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		view := fragments.SidebarView{Sections: []fragments.SidebarSection{
			{
				Title: menuTitle,
				Items: []fragments.SidebarItem{{Title: itemTitle, Href: href, Active: true}},
			},
			accountingSection(app, ctx, moduleKey),
		}}
		return fragments.Sidebar(view).Render(ctx, w)
	})
}

func accountRecordSidebar(app *core.App, id int64, name, active string) templ.Component {
	label := strings.TrimSpace(name)
	if label == "" {
		label = "#" + formatID(id)
	}
	idStr := formatID(id)
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		view := fragments.SidebarView{Sections: []fragments.SidebarSection{
			{
				Title: "Account: " + label,
				Items: []fragments.SidebarItem{
					{Title: "Account Detail", Href: routePath(app, nameAccountDetail, "id", idStr), Active: active == "detail"},
					{Title: "Journal Entries", Href: routePath(app, nameAccountJournalEntries, "id", idStr), Active: active == "journal-entries"},
					{Title: "Journal Entry Items", Href: routePath(app, nameAccountJournalItems, "id", idStr), Active: active == "journal-entry-items"},
				},
			},
			accountingSection(app, ctx, "accounts"),
		}}
		return fragments.Sidebar(view).Render(ctx, w)
	})
}

func accountingSection(app *core.App, ctx context.Context, activeKey string) fragments.SidebarSection {
	sec := fragments.SidebarSection{Title: "Accounting"}
	for _, it := range collectSidebarItems(app) {
		if !SidebarVisible(app, ctx, it) {
			continue
		}
		if resolved, ok := resolveAccountingSidebarItem(app, it, activeKey); ok {
			sec.Items = append(sec.Items, resolved)
		}
	}
	return sec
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

func pageHref(base string, page, size int, query, sort string, cols []webcomponents.ColumnOption) string {
	params := fmt.Sprintf("page=%d", page)
	if size != webcomponents.ParsePageSize("") {
		params += fmt.Sprintf("&page_size=%d", size)
	}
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

func buildPaginationHrefs(base string, page, pages, size int, query, sort string, cols []webcomponents.ColumnOption) (string, string) {
	var prev, next string
	if page > 1 {
		prev = pageHref(base, page-1, size, query, sort, cols)
	}
	if page < pages {
		next = pageHref(base, page+1, size, query, sort, cols)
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

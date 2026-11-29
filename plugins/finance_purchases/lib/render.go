package lib

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	"github.com/lariv-in/lariv/plugins/finance_purchases/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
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
		log.Printf("finance_purchases: render error fragment: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_, _ = w.Write(buf.Bytes())
}

func resolveAccountingSidebarItem(app *core.App, it financeaccounts.SidebarItem, activeKey string) (fragments.SidebarItem, bool) {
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

func accountingSidebar(app *core.App, activeKeys ...string) templ.Component {
	activeKey := "purchases"
	if len(activeKeys) > 0 && activeKeys[0] != "" {
		activeKey = activeKeys[0]
	}
	items := collectAccountingSidebar(app)
	sec := fragments.SidebarSection{Title: "Accounting"}
	for _, it := range items {
		if resolved, ok := resolveAccountingSidebarItem(app, it, activeKey); ok {
			sec.Items = append(sec.Items, resolved)
		}
	}
	return fragments.Sidebar(fragments.SidebarView{Sections: []fragments.SidebarSection{sec}})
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
	for part := range strings.SplitSeq(raw, ",") {
		if id := parsePositiveInt64(part); id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func internalError(w http.ResponseWriter, action string, err error) {
	log.Printf("finance_purchases: %s: %v", action, err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

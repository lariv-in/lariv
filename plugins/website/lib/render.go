package lib

import (
	"bytes"
	"context"
	"log"
	"net/http"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
	"github.com/lariv-in/lariv/plugins/website/lib/fragments"
)

type pageCtxKey struct{}
type builderCtxKey struct{}

func withPage(ctx context.Context, p fragments.Page) context.Context {
	return context.WithValue(ctx, pageCtxKey{}, p)
}

func pageFromCtx(ctx context.Context) fragments.Page {
	p, _ := ctx.Value(pageCtxKey{}).(fragments.Page)
	return p
}

func withBuilderView(ctx context.Context, v fragments.BuilderView) context.Context {
	return context.WithValue(ctx, builderCtxKey{}, v)
}

func builderViewFromCtx(ctx context.Context) fragments.BuilderView {
	v, _ := ctx.Value(builderCtxKey{}).(fragments.BuilderView)
	return v
}

func installFragments(app *core.App) error {
	if err := httplib.Register(app, fragments.FragDocument, httplib.HTMLFragFunc(renderDocument)); err != nil {
		return err
	}
	if err := httplib.Register(app, fragments.FragNav, httplib.HTMLFragFunc(renderNav)); err != nil {
		return err
	}
	if err := httplib.Register(app, fragments.FragBody, httplib.HTMLFragFunc(renderBody)); err != nil {
		return err
	}
	return httplib.Register(app, fragments.FragBuilderDocument, httplib.HTMLFragFunc(renderBuilderDocument))
}

func renderDocument(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.ErrorPage("Error", err.Error())
	}
	return webcomponents.Document(app, reg, fragments.Shell(app, ctx, pageFromCtx(ctx)))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.ErrorPage("Error", err.Error())
	}
	return webcomponents.Document(app, reg, fragments.Nav(pageFromCtx(ctx)))
}

func renderBody(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.ErrorPage("Error", err.Error())
	}
	return webcomponents.Document(app, reg, fragments.Body(pageFromCtx(ctx)))
}

func renderBuilderDocument(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.ErrorPage("Error", err.Error())
	}
	return webcomponents.Document(app, reg, fragments.BuilderDocument(builderViewFromCtx(ctx)))
}

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, status int, page fragments.Page) {
	isPartial := httplib.IsPartial(r)
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if isPartial {
		name = fragments.FragBody
	}
	page.Modal = page.Modal && r.Method == http.MethodGet && isPartial
	reqCtx := httplib.ContextWithApp(withPage(r.Context(), page), app)
	if status == http.StatusOK {
		httplib.HTMLFragHandler(name).ServeHTTP(w, r.WithContext(reqCtx))
		return
	}
	var comp templ.Component
	switch name {
	case fragments.FragDocument:
		comp = renderDocument(app, reqCtx)
	case fragments.FragNav:
		comp = renderNav(app, reqCtx)
	default:
		comp = renderBody(app, reqCtx)
	}
	var buf bytes.Buffer
	if err := comp.Render(reqCtx, &buf); err != nil {
		log.Printf("website: render %s: %v", name, err)
		http.Error(w, "render failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func websiteAdminSidebar(app *core.App, activeKey string, extra ...fragments.SidebarSection) templ.Component {
	listHref, _ := httplib.Path(app, routeOwner, nameRoutesList)
	prefsHref, _ := httplib.Path(app, routeOwner, namePrefsGet)
	sections := make([]fragments.SidebarSection, 0, len(extra)+1)
	sections = append(sections, extra...)
	sections = append(sections, fragments.SidebarSection{
		Title: "Website Admin",
		Items: []fragments.SidebarItem{
			{Title: "Routes", Href: listHref, Active: activeKey == "routes"},
			{Title: "Preferences", Href: prefsHref, Active: activeKey == "preferences"},
		},
	})
	return fragments.Sidebar(fragments.SidebarView{Sections: sections})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("website: %v", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

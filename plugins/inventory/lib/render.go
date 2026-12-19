package lib

import (
	"bytes"
	"context"
	"log"
	"net/http"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/inventory/lib/fragments"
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
	return fragments.Shell(app, ctx, fragments.PageFrom(ctx))
}

func renderNav(_ *core.App, ctx context.Context) templ.Component {
	return fragments.Nav(fragments.PageFrom(ctx))
}

func renderBody(_ *core.App, ctx context.Context) templ.Component {
	return fragments.Body(fragments.PageFrom(ctx))
}

// renderPage selects the full document, nav, or body fragment based on the
// request path. HTTP 200 responses delegate to httplib.HTMLFragHandler; non-200
// statuses render directly so validation status codes (e.g. 422) are preserved.
// Modal framing is enabled only for GET partial requests.
func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, status int, page fragments.Page) {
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
	if status == http.StatusOK {
		httplib.HTMLFragHandler(name).ServeHTTP(w, r.WithContext(ctx))
		return
	}
	var doc templ.Component
	if name == fragments.FragNav {
		doc = renderNav(app, ctx)
	} else if name == fragments.FragBody {
		doc = renderBody(app, ctx)
	} else {
		doc = renderDocument(app, ctx)
	}
	var buf bytes.Buffer
	if err := doc.Render(ctx, &buf); err != nil {
		log.Printf("inventory: render status %d: %v", status, err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func renderFormError(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	page.Modal = false
	renderPage(app, w, r, http.StatusUnprocessableEntity, page)
}

func internalError(w http.ResponseWriter, action string, err error) {
	log.Printf("inventory: %s: %v", action, err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

package lib

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// installFragments registers the document and body fragments. Handlers put a fragments.Page
// on the request context and then call the fragment by name.
func installFragments(app *core.App) error {
	if err := httplib.Register(app, fragments.FragDocument, httplib.HTMLFragFunc(renderDocument)); err != nil {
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

// renderBody wraps a fetched fragment in the component loader, so the scripts for the components
// it uses reach the client. fetchFragment moves them into the head when it inserts the fragment.
func renderBody(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Body(fragments.PageFrom(ctx)))
}

// wantsDocument is true for a browser navigation and false for a fetch from a form or picker.
func wantsDocument(r *http.Request) bool {
	if r.Method == httplib.MethodQuery {
		return false
	}
	dest := r.Header.Get("Sec-Fetch-Dest")
	return dest == "" || dest == "document"
}

// renderPage writes a page. A 200 response goes through the registered fragment handler.
// Other statuses are rendered directly, so a form can show its errors with a 422.
func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, status int, page fragments.Page) {
	name := fragments.FragBody
	if wantsDocument(r) {
		name = fragments.FragDocument
	}
	// A modal form is only a dialog when a GET fetches it. The POST that re-renders it with a
	// 422 replaces the form in place, so it must not add a second dialog.
	page.Modal = page.Modal && r.Method == http.MethodGet && !wantsDocument(r)
	req := r.WithContext(httplib.ContextWithApp(fragments.WithPage(r.Context(), page), app))
	if status == http.StatusOK {
		httplib.HTMLFragHandler(name).ServeHTTP(w, req)
		return
	}
	reg, err := httplib.FromApp(app)
	if err != nil {
		serverError(w, err)
		return
	}
	frag, ok := reg[name]
	if !ok || frag == nil {
		serverError(w, fmt.Errorf("html fragment %q is not registered", name))
		return
	}
	component := frag.Render(app, req.Context())
	if component == nil {
		serverError(w, fmt.Errorf("html fragment %q rendered a nil component", name))
		return
	}
	var buf bytes.Buffer
	if err := component.Render(req.Context(), &buf); err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("filesystem: %v", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

// statusFor maps a service error to the HTTP status a form or page should return.
func statusFor(err error) int {
	var validation ValidationError
	switch {
	case errors.As(err, &validation):
		return http.StatusUnprocessableEntity
	case errors.Is(err, ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, ErrConflict):
		return http.StatusConflict
	case errors.Is(err, errNotFound), errors.Is(err, ErrMissingBlob):
		return http.StatusNotFound
	default:
		return http.StatusInternalServerError
	}
}

// messageFor is the user-facing text for an error. Internal errors are hidden.
func messageFor(err error) string {
	if statusFor(err) == http.StatusInternalServerError {
		return "Something went wrong. Try again."
	}
	return err.Error()
}

// sidebarFor builds the sidebar. folder selects the folder's directory items; nil selects the root.
func sidebarFor(app *core.App, ctx context.Context, actor Actor, folder *Node) templ.Component {
	view := fragments.SidebarView{
		ShowPermissions: canAdmin(actor),
	}
	if href, err := routePath(app, nameRoot); err == nil {
		view.ListHref = href
	}
	if href, err := routePath(app, namePermissions); err == nil {
		view.PermissionsHref = href
	}
	active := view.ListHref
	if folder == nil {
		for _, item := range SidebarItems(app) {
			if item.Root != nil {
				view.Extras = append(view.Extras, item.Root(app, ctx, active))
			}
		}
	} else {
		for _, item := range SidebarItems(app) {
			if item.Directory != nil {
				view.Extras = append(view.Extras, item.Directory(app, ctx, folder.ID, active))
			}
		}
	}
	return fragments.Sidebar(view)
}

// canAdmin is true for admins and superusers, the same gate as the permission routes.
func canAdmin(actor Actor) bool {
	return actor.Superuser || actor.Role == adminRole
}

// itoa64 formats an int64 for URLs and attributes.
func itoa64(n int64) string {
	return strconv.FormatInt(n, 10)
}

// isTypst reports whether a node is a Typst source file.
func isTypst(name string, isDirectory bool) bool {
	return !isDirectory && strings.HasSuffix(strings.ToLower(name), ".typ")
}

// codeLanguages maps a lowercase file extension to the code editor language that highlights it.
// These names must match the languages the lariv.codemirror plugin ships. Any other extension
// edits as plain text.
var codeLanguages = map[string]string{
	".css":  "css",
	".htm":  "html",
	".html": "html",
	".js":   "js",
	".cjs":  "js",
	".mjs":  "js",
	".svg":  "svg",
	".typ":  "typst",
}

// codeLanguage returns the code editor language for a file name, or "" for plain text.
func codeLanguage(name string) string {
	return codeLanguages[strings.ToLower(filepath.Ext(name))]
}

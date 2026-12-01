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
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// installFragments registers the document and body fragments. Handlers put a fragments.Page
// on the request context and then call the fragment by name.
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

// renderBody wraps a fetched fragment in the component loader, so the scripts for the components
// it uses reach the client. fetchFragment moves them into the head when it inserts the fragment.
func renderBody(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Body(fragments.PageFrom(ctx)))
}

// renderPage writes a page. A 200 response goes through the registered fragment handler.
// Other statuses are rendered directly, so a form can show its errors with a 422.
func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, status int, page fragments.Page) {
	isPartial := httplib.IsPartial(r)
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if isPartial {
		name = fragments.FragBody
	}
	// A modal form is only a dialog when a partial GET fetches it. The POST that re-renders it with a
	// 422 replaces the form in place, so it must not add a second dialog.
	page.Modal = page.Modal && r.Method == http.MethodGet && isPartial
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

// messageFor is the user-facing text for an error.
func messageFor(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// reportError logs internal errors with their action context and returns the user-facing message.
func reportError(action string, err error) string {
	if err == nil {
		return ""
	}
	if statusFor(err) == http.StatusInternalServerError {
		log.Printf("filesystem: %s: %v", action, err)
	}
	return messageFor(err)
}

// sidebarFor builds the sidebar for the open item. current is the open item, and nil is the root.
// currentPath is the request path, which marks the active entry.
func (d deps) sidebarFor(ctx context.Context, current *Node, currentPath string) templ.Component {
	currentPath = pagePath(currentPath)
	sections, err := d.sidebarSections(ctx, current, currentPath)
	if err != nil {
		log.Printf("filesystem: sidebar: %v", err)
	}
	return fragments.Sidebar(fragments.SidebarView{Sections: sections})
}

// sidebarSections is one menu for the open item, then one for each ancestor the viewer can see,
// the parent first, then one for the root. Each menu lists that item's own entries. An ancestor
// the viewer cannot see is left out, so its name never reaches the page.
func (d deps) sidebarSections(ctx context.Context, current *Node, currentPath string) ([]fragments.SidebarSection, error) {
	top, err := d.sidebarSection(ctx, current, currentPath)
	if err != nil {
		return nil, err
	}
	sections := []fragments.SidebarSection{top}
	if current == nil {
		return sections, nil
	}
	chain, err := Ancestors(ctx, d.model, d.pool, *current)
	if err != nil {
		return sections, err
	}
	for i := len(chain) - 2; i >= 0; i-- {
		ancestor := chain[i]
		if AuthorizeView(ancestor, d.actor) != nil {
			continue
		}
		section, err := d.sidebarSection(ctx, &ancestor, currentPath)
		if err != nil {
			return sections, err
		}
		sections = append(sections, section)
	}
	prefs, err := LoadPreferences(ctx, d.pool)
	if err != nil {
		return sections, err
	}
	if AuthorizeViewRoot(prefs, d.actor) == nil {
		root, err := d.sidebarSection(ctx, nil, currentPath)
		if err != nil {
			return sections, err
		}
		sections = append(sections, root)
	}
	return sections, nil
}

// pagePath is the public path of a request. In-app navigation and partial fetches are served
// under /nav and /partials, but sidebar links use the public path. Matching the raw request
// path leaves every entry unselected after a click.
func pagePath(path string) string {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	for _, prefix := range []string{httplib.NavPrefix, httplib.PartialPrefix} {
		rest, ok := strings.CutPrefix(path, prefix)
		if ok && (rest == "" || strings.HasPrefix(rest, "/")) {
			path = rest
			break
		}
	}
	if path == "" {
		return "/"
	}
	if len(path) > 1 {
		path = strings.TrimRight(path, "/")
	}
	return path
}

// sidebarSection is the menu for one item: its title, its entries, and its addon entries. A nil
// item is the root.
func (d deps) sidebarSection(ctx context.Context, item *Node, currentPath string) (fragments.SidebarSection, error) {
	title := filesystemCrumb
	if item != nil {
		title = item.Name()
	}
	entries, extras, err := d.sidebarEntries(ctx, item, currentPath)
	return fragments.SidebarSection{Title: title, Items: entries, Extras: extras}, err
}

// sidebarEntries lists the entries for the open item: uploads when the viewer may create in it,
// permissions when the viewer may change them, and the addon entries from the bus.
func (d deps) sidebarEntries(ctx context.Context, current *Node, currentPath string) ([]fragments.MenuEntry, []templ.Component, error) {
	app := d.app
	var entries []fragments.MenuEntry
	parentID := int64(0)
	if current != nil {
		parentID = current.ID
	}
	// Every node's menu links to its own detail page, and the root's menu links to the root's.
	if current != nil {
		contents, err := nodeHref(app, *current)
		if err != nil {
			return nil, nil, err
		}
		entries = append(entries, fragments.MenuEntry{Href: contents, Title: "Contents", Active: contents == currentPath})
	} else {
		contents, err := routePath(app, nameRoot)
		if err != nil {
			return nil, nil, err
		}
		entries = append(entries, fragments.MenuEntry{Href: contents, Title: "Contents", Active: contents == currentPath})
	}
	if current == nil || current.IsDirectory {
		prefs, err := LoadPreferences(ctx, d.pool)
		if err != nil {
			return nil, nil, err
		}
		if AuthorizeCreateIn(current, prefs, d.actor) == nil {
			upload, err := d.childRoute(nameUpload, nameUploadIn, parentID)
			if err != nil {
				return nil, nil, err
			}
			entries = append(entries,
				fragments.MenuEntry{Href: upload, Title: "Upload files", Modal: true})
		}
	}
	permissions, err := d.permissionsHref(ctx, current)
	if err != nil {
		return nil, nil, err
	}
	if permissions != "" {
		entries = append(entries, fragments.MenuEntry{Href: permissions, Title: "Permissions", Active: permissions == currentPath})
	}
	var extras []templ.Component
	if current == nil {
		for _, item := range SidebarItems(app) {
			if item.Root != nil {
				if comp := item.Root(app, ctx, currentPath); comp != nil {
					extras = append(extras, comp)
				}
			}
		}
	} else if current.IsDirectory {
		for _, item := range SidebarItems(app) {
			if item.Directory != nil {
				if comp := item.Directory(app, ctx, current.ID, currentPath); comp != nil {
					extras = append(extras, comp)
				}
			}
		}
	}
	return entries, extras, nil
}

// permissionsHref is the access form for the open item, or "" when the viewer may not change it.
// A nil item is the root, whose access only an admin may change.
func (d deps) permissionsHref(ctx context.Context, current *Node) (string, error) {
	if !canAdmin(d.actor) {
		return "", nil
	}
	if current == nil {
		prefs, err := LoadPreferences(ctx, d.pool)
		if err != nil {
			return "", err
		}
		if AuthorizeSetRootAccess(prefs, d.actor) != nil {
			return "", nil
		}
		return routePath(d.app, namePermissions)
	}
	if AuthorizeSetAccess(*current, d.actor) != nil {
		return "", nil
	}
	return d.childRouteFor(nameNodePermissions, current.ID)
}

// canAdmin is true for admins and superusers, the same gate as the permission routes.
func canAdmin(actor usersLib.Actor) bool {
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
	".css":      "css",
	".htm":      "html",
	".html":     "html",
	".js":       "js",
	".cjs":      "js",
	".mjs":      "js",
	".markdown": "markdown",
	".md":       "markdown",
	".svg":      "svg",
	".typ":      "typst",
}

// codeLanguage returns the code editor language for a file name, or "" for plain text.
func codeLanguage(name string) string {
	return codeLanguages[strings.ToLower(filepath.Ext(name))]
}

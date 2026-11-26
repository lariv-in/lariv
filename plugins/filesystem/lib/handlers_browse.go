package lib

import (
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
)

// listPage is the root listing: the top-level children that the viewer can see.
func listPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	prefs, err := LoadPreferences(r.Context(), d.pool)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := AuthorizeViewRoot(prefs, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	d.renderListing(w, r, nil, nil)
}

// browsePage is a folder listing. chain is the folder's ancestors, root first.
func browsePage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	folder, err := d.nodeFromPath(r.Context(), r, "parent_id")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !folder.IsDirectory {
		d.fail(w, r, validationf("%q is not a folder", folder.Name()))
		return
	}
	if err := AuthorizeOpen(folder, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	if err := AuthorizeView(folder, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	chain, err := ancestorsOf(d, r, folder)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.renderListing(w, r, &folder, chain)
}

// ancestorsOf returns the folder's chain from the root down to the folder itself.
func ancestorsOf(d deps, r *http.Request, folder Node) ([]Node, error) {
	return Ancestors(r.Context(), d.model, d.pool, folder)
}

// renderListing writes a listing. folder is nil for the root.
func (d deps) renderListing(w http.ResponseWriter, r *http.Request, folder *Node, chain []Node) {
	ctx := r.Context()
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	children, err := ListChildren(ctx, d.model, d.pool, folder, false, query)
	// A bad search query shows in the filter form, with no rows. Other failures are real errors.
	var searchErr error
	if err != nil {
		var validation ValidationError
		if !errors.As(err, &validation) {
			d.fail(w, r, err)
			return
		}
		searchErr = err
		children = nil
	}
	var visible []Node
	for _, child := range children {
		if AuthorizeView(child, d.actor) == nil {
			visible = append(visible, child)
		}
	}
	page, pages := pageOf(r, len(visible))
	slice := visible[(page-1)*pageSize : min(page*pageSize, len(visible))]
	rows, err := d.rows(ctx, slice)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	base, err := d.browseURL(folder)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view, err := d.listView(r, folder, base, query, page, pages, rows)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	status := http.StatusOK
	if searchErr != nil {
		view.Error = messageFor(searchErr)
		status = http.StatusUnprocessableEntity
	}
	var crumbs []fragments.Crumb
	if folder == nil {
		crumbs, err = folderTrail(d.app, nil, d.actor)
	} else {
		crumbs, err = folderTrail(d.app, chain, d.actor)
	}
	if err != nil {
		d.fail(w, r, err)
		return
	}
	title := "Filesystem"
	if folder != nil {
		title = folder.Name()
	}
	renderPage(d.app, w, r, status, d.page(r, title, crumbs, folder, fragments.ListPage(view)))
}

// listView assembles the toolbar links, bulk actions, and paging for a listing.
func (d deps) listView(r *http.Request, folder *Node, base, query string, page, pages int, rows []fragments.Row) (fragments.ListView, error) {
	ctx := r.Context()
	prefs, err := LoadPreferences(ctx, d.pool)
	if err != nil {
		return fragments.ListView{}, err
	}
	canCreate := AuthorizeCreateIn(folder, prefs, d.actor) == nil
	schema, err := d.model.LuceneSchema()
	if err != nil {
		return fragments.ListView{}, err
	}
	view := fragments.ListView{
		Query:        query,
		Schema:       schema,
		FilterAction: base,
		Rows:         rows,
		Page:         page,
		Pages:        pages,
		CanCreate:    canCreate,
		CanBulk:      len(rows) > 0,
	}
	paths := []struct {
		target *string
		name   string
	}{
		{&view.BulkDeleteHref, nameBulkDelete},
		{&view.BulkMoveHref, nameBulkMove},
		{&view.BulkDownloadHref, nameBulkDownload},
	}
	for _, p := range paths {
		href, err := routePath(d.app, p.name)
		if err != nil {
			return fragments.ListView{}, err
		}
		*p.target = href
	}
	if canCreate {
		parentID := int64(0)
		if folder != nil {
			parentID = folder.ID
		}
		if view.CreateHref, err = d.childRoute(nameCreate, nameCreateIn, parentID); err != nil {
			return fragments.ListView{}, err
		}
	}
	if page > 1 {
		view.PrevHref = pageHref(base, query, page-1)
	}
	if page < pages {
		view.NextHref = pageHref(base, query, page+1)
	}
	return view, nil
}

// childRoute picks the "in folder" route when parentID is set, and the plain route otherwise.
func (d deps) childRoute(plain, within string, parentID int64) (string, error) {
	if parentID == 0 {
		return routePath(d.app, plain)
	}
	return routePathFor(d.app, within, parentID)
}

// pageOf reads ?page= and returns the clamped page and the page count.
func pageOf(r *http.Request, total int) (int, int) {
	pages := (total + pageSize - 1) / pageSize
	if pages < 1 {
		pages = 1
	}
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	return page, pages
}

// pageHref is the link to another page of the same listing, keeping the search text.
func pageHref(base, query string, page int) string {
	values := url.Values{}
	if query != "" {
		values.Set("q", query)
	}
	values.Set("page", strconv.Itoa(page))
	return base + "?" + values.Encode()
}

// detailPage is the page for one node.
func detailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	n, err := d.nodeFromPath(ctx, r, "id")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := AuthorizeView(n, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	chain, err := Ancestors(ctx, d.model, d.pool, n)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view, err := d.detailView(r, n)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	crumbs, err := nodeTrail(d.app, chain, d.actor)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	var folder *Node
	if n.IsDirectory {
		folder = &n
	}
	renderPage(app, w, r, http.StatusOK, d.page(r, n.Name(), crumbs, folder, fragments.DetailPage(view)))
}

// detailView builds the detail page. Write links appear only for viewers who can change the node.
func (d deps) detailView(r *http.Request, n Node) (fragments.DetailView, error) {
	ctx := r.Context()
	names, err := ownerNames(ctx, d.pool, []*int64{n.OwnerID})
	if err != nil {
		return fragments.DetailView{}, err
	}
	canWrite := AuthorizeChange(n, d.actor) == nil
	view := fragments.DetailView{
		ID:          n.ID,
		Name:        n.Name(),
		Kind:        "File",
		Size:        d.nodeSizeText(ctx, n),
		Role:        derefString(n.Role),
		Access:      n.Permissions.Summary(),
		Modified:    n.UpdatedAt.UTC().Format("2006-01-02 15:04"),
		IsDirectory: n.IsDirectory,
	}
	if n.OwnerID != nil {
		view.Owner = names[*n.OwnerID]
	}
	if n.IsDirectory {
		view.Kind = "Directory"
	}
	if view.DownloadHref, err = d.childRouteFor(nameDownload, n.ID); err != nil {
		return fragments.DetailView{}, err
	}
	if canWrite {
		if view.EditHref, err = d.childRouteFor(nameEdit, n.ID); err != nil {
			return fragments.DetailView{}, err
		}
		if view.MoveHref, err = d.childRouteFor(nameMove, n.ID); err != nil {
			return fragments.DetailView{}, err
		}
		if view.DeleteHref, err = d.childRouteFor(nameDelete, n.ID); err != nil {
			return fragments.DetailView{}, err
		}
	}
	if canAdmin(d.actor) && AuthorizeSetAccess(n, d.actor) == nil {
		if view.PermissionsHref, err = d.childRouteFor(nameNodePermissions, n.ID); err != nil {
			return fragments.DetailView{}, err
		}
	}
	if isTypst(n.Name(), n.IsDirectory) {
		if view.PdfHref, err = d.childRouteFor(namePDF, n.ID); err != nil {
			return fragments.DetailView{}, err
		}
	}
	if !n.IsDirectory {
		content, editable, err := d.readText(ctx, n)
		if err != nil {
			return fragments.DetailView{}, err
		}
		view.EditableText = editable && canWrite
		view.Content = content
		view.Language = codeLanguage(n.Name())
		if view.EditableText {
			if view.ContentHref, err = d.childRouteFor(nameContent, n.ID); err != nil {
				return fragments.DetailView{}, err
			}
		}
	}
	for _, action := range DetailActions(d.app) {
		if action.Render != nil {
			view.Extras = append(view.Extras, action.Render(d.app, ctx, n, canWrite))
		}
	}
	return view, nil
}

// childRouteFor resolves a route that has an {id} placeholder.
func (d deps) childRouteFor(name string, id int64) (string, error) {
	return routePathFor(d.app, name, id)
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// downloadNode streams a file, or zips a folder. A folder needs open on it, and view on everything under it.
func downloadNode(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	n, err := d.nodeFromPath(ctx, r, "id")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if n.IsDirectory {
		if err := AuthorizeOpen(n, d.actor); err != nil {
			d.fail(w, r, err)
			return
		}
		descendants, err := Descendants(ctx, d.model, d.pool, n)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		if err := AuthorizeViewTree(append([]Node{n}, descendants...), d.actor); err != nil {
			d.fail(w, r, err)
			return
		}
		name, data, err := BuildZip(ctx, d.model, d.pool, d.store, &n)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		zipHeaders(w, name, len(data))
		_, _ = w.Write(data)
		return
	}
	if err := AuthorizeView(n, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	d.streamFile(w, r, n)
}

// streamFile sends one file's bytes as an attachment.
func (d deps) streamFile(w http.ResponseWriter, r *http.Request, n Node) {
	if n.FilePath == "" {
		blobHeaders(w, n.Name(), 0)
		return
	}
	body, size, err := d.store.Open(r.Context(), n.FilePath)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	defer body.Close()
	blobHeaders(w, n.Name(), size)
	if _, err := io.Copy(w, body); err != nil {
		log.Printf("filesystem: stream %q: %v", n.Name(), err)
	}
}

// downloadRoot zips the whole filesystem. Every top-level tree must be readable.
func downloadRoot(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	prefs, err := LoadPreferences(ctx, d.pool)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := AuthorizeViewRoot(prefs, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	all, err := AllNodes(ctx, d.model, d.pool)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := AuthorizeViewTree(all, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	name, data, err := BuildZip(ctx, d.model, d.pool, d.store, nil)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	zipHeaders(w, name, len(data))
	_, _ = w.Write(data)
}

// bulkDownload zips a selection. Folders need open and view on everything under them.
func bulkDownload(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	_ = r.ParseForm()
	nodes, err := d.loadNodes(ctx, parseIDs(r.Form["id"]))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	for _, n := range nodes {
		if err := AuthorizeView(n, d.actor); err != nil {
			d.fail(w, r, err)
			return
		}
		if !n.IsDirectory {
			continue
		}
		if err := AuthorizeOpen(n, d.actor); err != nil {
			d.fail(w, r, err)
			return
		}
		descendants, err := Descendants(ctx, d.model, d.pool, n)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		if err := AuthorizeViewTree(descendants, d.actor); err != nil {
			d.fail(w, r, err)
			return
		}
	}
	name, data, err := BuildZipFromNodes(ctx, d.model, d.pool, d.store, nodes)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	zipHeaders(w, name, len(data))
	_, _ = w.Write(data)
}

// pdfPage shows a Typst source compiled in the browser by the lariv-typst element.
func pdfPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	n, err := d.nodeFromPath(ctx, r, "id")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := AuthorizeView(n, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	if !isTypst(n.Name(), n.IsDirectory) {
		d.fail(w, r, validationf("only .typ files can be previewed as PDF"))
		return
	}
	source, readable, err := d.readText(ctx, n)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !readable {
		d.fail(w, r, validationf("this file is too large or is not UTF-8 text"))
		return
	}
	back, err := nodeHref(d.app, n)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	chain, err := Ancestors(ctx, d.model, d.pool, n)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	crumbs, err := nodeTrail(d.app, chain, d.actor, fragments.Crumb{Label: "PDF"})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view := fragments.PDFView{Title: n.Name() + " PDF", Source: source, Back: back, Args: "{}"}
	renderPage(app, w, r, http.StatusOK, d.page(r, view.Title, crumbs, nil, fragments.PDFPage(view)))
}

package lib

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// rootPage is the root's detail page: the filesystem's fields and its top-level contents.
func rootPage(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	d.renderFolder(w, r, nil, nil)
}

// renderFolder writes the detail page of a folder, or of the root when folder is nil. The page
// shows the folder's fields and its contents. chain is the folder's ancestors, root first, ending
// with the folder itself. A QUERY replaces only the contents form in place.
func (d deps) renderFolder(w http.ResponseWriter, r *http.Request, folder *Node, chain []Node) {
	contents, status, err := d.folderContents(r, folder)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	list := fragments.ListContents(contents)
	if r.Method == httplib.MethodQuery {
		renderPage(d.app, w, r, status, fragments.Page{Title: filesystemCrumb, Main: list})
		return
	}
	view, err := d.folderView(r, folder)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view.Contents = list
	crumbs, err := folderTrail(d.app, chain, d.actor)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	title := filesystemCrumb
	if folder != nil {
		title = folder.Name()
	}
	renderPage(d.app, w, r, status, d.page(r, title, crumbs, folder, fragments.DetailPage(view)))
}

// folderContents builds the contents of a folder, or of the root when folder is nil: the rows the
// viewer can see, with the search and the paging. A bad search query keeps the page and returns 422.
func (d deps) folderContents(r *http.Request, folder *Node) (fragments.ListView, int, error) {
	ctx := r.Context()
	values, err := requestValues(r)
	if err != nil {
		return fragments.ListView{}, 0, err
	}
	query := strings.TrimSpace(values.Get("q"))
	children, err := ListChildren(ctx, d.model, d.pool, d.store, folder, false, query)
	// A bad search query shows in the filter form, with no rows. Other failures are real errors.
	var searchErr error
	if err != nil {
		if _, ok := errors.AsType[ValidationError](err); !ok {
			return fragments.ListView{}, 0, err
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
	sortSpec := normalizeFsSort(values.Get("sort"))
	d.sortNodes(ctx, visible, sortSpec)
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(values.Get("columns"), fsColumnSpecs)
	pageSize := webcomponents.ParsePageSize(values.Get("page_size"))
	page, pages := pageOf(values, len(visible), pageSize)
	slice := visible[(page-1)*pageSize : min(page*pageSize, len(visible))]
	rows, err := d.rows(ctx, slice, colEnabled)
	if err != nil {
		return fragments.ListView{}, 0, err
	}
	base, err := d.browseURL(folder)
	if err != nil {
		return fragments.ListView{}, 0, err
	}
	view, err := d.listView(r, folder, base, query, sortSpec, page, pages, pageSize, rows, colOpts, colEnabled, colEncoded)
	if err != nil {
		return fragments.ListView{}, 0, err
	}
	status := http.StatusOK
	if searchErr != nil {
		view.Error = messageFor(searchErr)
		status = http.StatusUnprocessableEntity
	}
	return view, status, nil
}

// folderView builds the fields of a folder's detail page. A nil folder is the root.
func (d deps) folderView(r *http.Request, folder *Node) (fragments.DetailView, error) {
	if folder != nil {
		return d.detailView(r, *folder)
	}
	return d.rootView(r)
}

// rootView builds the fields of the root's detail page, with the links the viewer may use.
func (d deps) rootView(r *http.Request) (fragments.DetailView, error) {
	ctx := r.Context()
	prefs, err := LoadPreferences(ctx, d.pool)
	if err != nil {
		return fragments.DetailView{}, err
	}
	idx, err := d.loadSizes(ctx)
	if err != nil {
		return fragments.DetailView{}, err
	}
	ownerName, ownerHref, err := d.ownerDetail(ctx, prefs.OwnerID)
	if err != nil {
		return fragments.DetailView{}, err
	}
	access := prefs.Permissions.Describe()
	view := fragments.DetailView{
		Name:             filesystemCrumb,
		Kind:             "Directory",
		Size:             idx.total.String(),
		Owner:            ownerName,
		OwnerHref:        ownerHref,
		Role:             roleTitle(d.app, prefs.Role),
		UserPermissions:  access.Owner,
		RolePermissions:  access.Role,
		OtherPermissions: access.Others,
		AllPermissions:   access.All,
		Created:          d.timeText(r.Context(), prefs.CreatedAt),
		IsDirectory:      true,
	}
	if view.DownloadHref, err = routePath(d.app, nameDownloadRoot); err != nil {
		return fragments.DetailView{}, err
	}
	if canAdmin(d.actor) && AuthorizeSetRootAccess(prefs, d.actor) == nil {
		if view.PermissionsHref, err = routePath(d.app, namePermissions); err != nil {
			return fragments.DetailView{}, err
		}
	}
	return view, nil
}

// listView assembles the toolbar links, bulk actions, and paging for a listing.
func (d deps) listView(r *http.Request, folder *Node, base, query, sortSpec string, page, pages, pageSize int, rows []fragments.Row, colOpts []webcomponents.ColumnOption, colEnabled map[string]bool, colEncoded string) (fragments.ListView, error) {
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
	sortHref := func(nextSort string) string {
		return pageHref(base, query, nextSort, colEncoded, 1, pageSize)
	}
	view := fragments.ListView{
		Query:        query,
		Schema:       schema,
		FilterAction: base,
		Sort:         sortSpec,
		SortName:     fsSortHeader(sortSpec, "Name", "Name", sortHref),
		SortKind:     fsSortHeader(sortSpec, "Kind", "Type", sortHref),
		SortSize:     fsSortHeader(sortSpec, "Size", "Size", sortHref),
		SortOwner:    fsSortHeader(sortSpec, "Owner", "Owner", sortHref),
		SortModified: fsSortHeader(sortSpec, "Modified", "Modified", sortHref),
		Columns:      colOpts,
		Enabled:      colEnabled,
		Rows:         rows,
		Page:         page,
		Pages:        pages,
		PageSize:     pageSize,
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
		view.PrevHref = pageHref(base, query, sortSpec, colEncoded, page-1, pageSize)
	}
	if page < pages {
		view.NextHref = pageHref(base, query, sortSpec, colEncoded, page+1, pageSize)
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
func pageOf(values url.Values, total, pageSize int) (int, int) {
	pages := webcomponents.PageCount(int64(total), pageSize)
	return min(webcomponents.ParsePage(values.Get("page")), pages), pages
}

// pageHref is the link to another page of the same listing, keeping the search text, sort, and columns.
func pageHref(base, query, sortSpec, columns string, page, pageSize int) string {
	values := url.Values{}
	if query != "" {
		values.Set("q", query)
	}
	if sortSpec != "" {
		values.Set("sort", sortSpec)
	}
	if columns != "" {
		values.Set("columns", columns)
	}
	if pageSize != webcomponents.ParsePageSize("") {
		values.Set("page_size", strconv.Itoa(pageSize))
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	enc := values.Encode()
	if enc == "" {
		return base
	}
	return base + "?" + enc
}

// detailPage is the page for one node. A folder shows its fields and its contents.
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
	if n.IsDirectory {
		if err := AuthorizeOpen(n, d.actor); err != nil {
			d.fail(w, r, err)
			return
		}
		d.renderFolder(w, r, &n, chain)
		return
	}
	if r.Method == httplib.MethodQuery {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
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
	renderPage(app, w, r, http.StatusOK, d.page(r, n.Name(), crumbs, &n, fragments.DetailPage(view)))
}

// ownerDetail returns the owner's display name and detail URL when ownerID is set.
func (d deps) ownerDetail(ctx context.Context, ownerID *int64) (string, string, error) {
	if ownerID == nil {
		return "", "", nil
	}
	names, err := ownerNames(ctx, d.pool, []*int64{ownerID})
	if err != nil {
		return "", "", err
	}
	href, err := httplib.Path(d.app, "users", "user", itoa64(*ownerID))
	if err != nil {
		// If the users detail route is not mounted, still show the owner's name as plain text.
		href = ""
	}
	return names[*ownerID], href, nil
}

// detailView builds the detail page. Write links appear only for viewers who can change the node.
func (d deps) detailView(r *http.Request, n Node) (fragments.DetailView, error) {
	ctx := r.Context()
	ownerName, ownerHref, err := d.ownerDetail(ctx, n.OwnerID)
	if err != nil {
		return fragments.DetailView{}, err
	}
	access := n.Permissions.Describe()
	canWrite := AuthorizeChange(n, d.actor) == nil
	view := fragments.DetailView{
		ID:               n.ID,
		Name:             n.Name(),
		Kind:             "File",
		Size:             d.nodeSizeText(ctx, n),
		Owner:            ownerName,
		OwnerHref:        ownerHref,
		Role:             roleTitle(d.app, n.Role),
		UserPermissions:  access.Owner,
		RolePermissions:  access.Role,
		OtherPermissions: access.Others,
		AllPermissions:   access.All,
		Created:          d.timeText(r.Context(), n.CreatedAt),
		Modified:         d.timeText(r.Context(), n.UpdatedAt),
		IsDirectory:      n.IsDirectory,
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
		content, editable, missing, err := d.readFile(ctx, n)
		if err != nil {
			return fragments.DetailView{}, err
		}
		view.Missing = missing
		view.EditableText = editable && canWrite && !missing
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
			if comp := action.Render(d.app, ctx, n, canWrite); comp != nil {
				view.Extras = append(view.Extras, comp)
			}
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

func roleTitle(app *core.App, role *string) string {
	if role == nil || *role == "" {
		return ""
	}
	return usersLib.TitleOf(app, *role)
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
	body, size, err := fetchFile(r.Context(), d.model, d.pool, d.store, n)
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
	renderPage(app, w, r, http.StatusOK, d.page(r, view.Title, crumbs, &n, fragments.PDFPage(view)))
}

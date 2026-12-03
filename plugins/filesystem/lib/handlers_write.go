package lib

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// pickerURL is a picker route with the foreign-key element's id in the "for" query.
func pickerURL(app *core.App, name, forID string) (string, error) {
	href, err := routePath(app, name)
	if err != nil {
		return "", err
	}
	return href + "?for=" + forID, nil
}

// formPage builds the crumbs for a folder-level form, ending in label.
func (d deps) formPage(r *http.Request, folder *Node, label string, main templ.Component) (fragments.Page, error) {
	var chain []Node
	if folder != nil {
		var err error
		if chain, err = Ancestors(r.Context(), d.model, d.pool, *folder); err != nil {
			return fragments.Page{}, err
		}
	}
	crumbs, err := folderTrail(d.app, chain, d.actor)
	if err != nil {
		return fragments.Page{}, err
	}
	crumbs = append(crumbs, fragments.Crumb{Label: label})
	page := d.page(r, label, crumbs, folder, main)
	page.Modal = true
	return page, nil
}

// nodePage builds the crumbs for a node-level form: the node's trail, then label.
func (d deps) nodePage(r *http.Request, n Node, label string, main templ.Component) (fragments.Page, error) {
	chain, err := Ancestors(r.Context(), d.model, d.pool, n)
	if err != nil {
		return fragments.Page{}, err
	}
	crumbs, err := nodeTrail(d.app, chain, d.actor, fragments.Crumb{Label: label})
	if err != nil {
		return fragments.Page{}, err
	}
	page := d.page(r, label, crumbs, &n, main)
	page.Modal = true
	return page, nil
}

// parentIDOf is the parent_id a route expects: 0 for the root.
func parentIDOf(parent *Node) int64 {
	if parent == nil {
		return 0
	}
	return parent.ID
}

// parentNode returns the folder that holds n, or nil when n sits at the root.
func (d deps) parentNode(ctx context.Context, n Node) (*Node, error) {
	parentPath := ParentPath(n.Path)
	if parentPath == "" {
		return nil, nil
	}
	p, ok, err := NodeAtPath(ctx, d.model, d.pool, parentPath)
	if err != nil || !ok {
		return nil, err
	}
	return &p, nil
}

// parentForRequest reads the folder from the path (the "in" routes) or from the parent_id field.
func (d deps) parentForRequest(ctx context.Context, r *http.Request) (*Node, error) {
	if r.PathValue("parent_id") != "" {
		return d.parentFromPath(ctx, r)
	}
	raw := strings.TrimSpace(r.FormValue("parent_id"))
	if raw == "" {
		return nil, nil
	}
	return d.parentFromID(ctx, raw)
}

// destinationFromForm reads destination_id. A blank or zero value means the root.
func (d deps) destinationFromForm(ctx context.Context, r *http.Request) (*Node, error) {
	raw := strings.TrimSpace(r.FormValue("destination_id"))
	if raw == "" {
		return nil, nil
	}
	return d.parentFromID(ctx, raw)
}

// authorizeCreate requires create rights in folder (nil = root).
func (d deps) authorizeCreate(ctx context.Context, folder *Node) error {
	prefs, err := LoadPreferences(ctx, d.pool)
	if err != nil {
		return err
	}
	return AuthorizeCreateIn(folder, prefs, d.actor)
}

// createRoutes returns the form action and the cancel link for create under parent.
func (d deps) createRoutes(parent *Node, forID string, fromPicker bool) (string, string, error) {
	cancel, err := d.browseURL(parent)
	if err != nil {
		return "", "", err
	}
	action, err := d.childRoute(nameCreate, nameCreateIn, parentIDOf(parent))
	if err != nil {
		return "", "", err
	}
	if forID != "" {
		action = webcomponents.AppendQuery(action, "for", forID)
	} else if fromPicker {
		action += "?picker=1"
	}
	return action, cancel, nil
}

// createFormView is the form for a folder or an optional file, inside parent (nil = root).
func (d deps) createFormView(ctx context.Context, parent *Node, showParent bool, action, cancel, name, errMsg string) (fragments.FormView, error) {
	view := fragments.FormView{
		Title:      "New folder or file",
		Action:     action,
		Submit:     "Create",
		Error:      errMsg,
		Name:       name,
		Cancel:     cancel,
		ShowName:   true,
		ShowFile:   true,
		FileName:   "file",
		FileLabel:  "File (leave empty to create a folder)",
		ShowParent: showParent,
	}
	if showParent {
		href, err := pickerURL(d.app, nameSelect, "parent")
		if err != nil {
			return fragments.FormView{}, err
		}
		view.Parent = d.fieldFor(parent, href)
		choices, err := d.folderChoicesJSON(ctx, nil)
		if err != nil {
			return fragments.FormView{}, err
		}
		view.Parent.Choices = choices
	}
	return view, nil
}

// createForm shows the new folder or file form.
func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	parent, err := d.parentFromPath(ctx, r)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := d.authorizeCreate(ctx, parent); err != nil {
		d.fail(w, r, err)
		return
	}
	forID := webcomponents.ForID(r)
	action, cancel, err := d.createRoutes(parent, forID, forID != "" || r.URL.Query().Get("picker") == "1")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view, err := d.createFormView(r.Context(), parent, parent == nil, action, cancel, webcomponents.QueryName(r), "")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	page, err := d.formPage(r, parent, "New folder or file", fragments.NodeForm(view))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	renderPage(app, w, r, http.StatusOK, page)
}

// createSubmit creates a folder, or a file when a file is attached.
func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := parseForm(r); err != nil {
		d.fail(w, r, err)
		return
	}
	parent, err := d.parentForRequest(ctx, r)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := d.authorizeCreate(ctx, parent); err != nil {
		d.fail(w, r, err)
		return
	}
	in := NewNode{Name: r.FormValue("name"), Owner: d.ownerFor()}
	file, filename, hasFile, err := formFile(r, "file")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if hasFile {
		defer file.Close()
		in.Filename, in.File, in.Permissions = filename, file, ForFile()
	} else {
		in.IsDirectory, in.Permissions = true, ForDirectory()
	}
	created, err := Create(ctx, d.model, d.pool, d.store, parent, in)
	if err != nil {
		d.rerenderCreate(w, r, parent, in.Name, err)
		return
	}
	notifyNodeChange(app, ctx, NodeChangeEvent{NodeID: created.ID, Subtree: false})
	if webcomponents.ForID(r) != "" {
		webcomponents.FinishFkeyOrRedirect(w, r, itoa64(created.ID), created.Name(), "", nil)
		return
	}
	if r.URL.Query().Get("picker") == "1" && httplib.IsPartial(r) {
		renderPage(app, w, r, http.StatusOK, fragments.Page{
			Title: "New folder or file",
			Main:  fragments.PickerRefresh(),
		})
		return
	}
	target, err := d.browseURL(parent)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	redirectTo(w, r, target)
}

// rerenderCreate shows the create form again with err.
func (d deps) rerenderCreate(w http.ResponseWriter, r *http.Request, parent *Node, name string, err error) {
	action, cancel, routeErr := d.createRoutes(parent, webcomponents.ForID(r), r.URL.Query().Get("picker") == "1" || webcomponents.ForID(r) != "")
	if routeErr != nil {
		d.fail(w, r, routeErr)
		return
	}
	msg := reportError("create", err)
	view, viewErr := d.createFormView(r.Context(), parent, r.PathValue("parent_id") == "", action, cancel, name, msg)
	if viewErr != nil {
		d.fail(w, r, viewErr)
		return
	}
	page, pageErr := d.formPage(r, parent, "New folder or file", fragments.NodeForm(view))
	if pageErr != nil {
		d.fail(w, r, pageErr)
		return
	}
	d.sendForm(w, r, formStatus(msg), page)
}

// uploadForm shows the multi-file upload form.
func uploadForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	parent, err := d.parentFromPath(r.Context(), r)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.renderUploadForm(w, r, parent, "")
}

func (d deps) renderUploadForm(w http.ResponseWriter, r *http.Request, parent *Node, errMsg string) {
	if err := d.authorizeCreate(r.Context(), parent); err != nil {
		d.fail(w, r, err)
		return
	}
	cancel, err := d.browseURL(parent)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	action, err := d.childRoute(nameUpload, nameUploadIn, parentIDOf(parent))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if forID := webcomponents.ForID(r); forID != "" {
		action = webcomponents.AppendQuery(action, "for", forID)
	} else if r.URL.Query().Get("picker") == "1" {
		action = webcomponents.AppendQuery(action, "picker", "1")
	}
	view := fragments.FormView{
		Title:        "Upload files",
		Action:       action,
		Submit:       "Upload",
		Error:        errMsg,
		Cancel:       cancel,
		ShowFile:     true,
		FileName:     "files",
		FileLabel:    "Files",
		FileRequired: true,
		MultiFile:    true,
	}
	page, err := d.formPage(r, parent, "Upload files", fragments.NodeForm(view))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.sendForm(w, r, formStatus(errMsg), page)
}

// formStatus is 422 when a form is shown with an error, and 200 otherwise.
func formStatus(errMsg string) int {
	if errMsg != "" {
		return http.StatusUnprocessableEntity
	}
	return http.StatusOK
}

// uploadSubmit stores every attached file as a file under parent.
func uploadSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := parseForm(r); err != nil {
		d.fail(w, r, err)
		return
	}
	parent, err := d.parentForRequest(ctx, r)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	headers, err := formFiles(r, "files")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if len(headers) == 0 {
		d.renderUploadForm(w, r, parent, "Choose at least one file.")
		return
	}
	uploaded := make([]Node, 0, len(headers))
	for _, header := range headers {
		node, err := d.storeUpload(ctx, parent, header)
		if err != nil {
			d.renderUploadForm(w, r, parent, fmt.Sprintf("%s: %s", header.Filename, reportError("upload "+header.Filename, err)))
			return
		}
		uploaded = append(uploaded, node)
	}
	notifyNodeChange(app, ctx, NodeChangeEvent{NodeID: parentIDOf(parent), Subtree: true})
	if webcomponents.ForID(r) != "" && len(uploaded) == 1 {
		webcomponents.FinishFkeyOrRedirect(w, r, itoa64(uploaded[0].ID), uploaded[0].Name(), "", nil)
		return
	}
	if (webcomponents.ForID(r) != "" || r.URL.Query().Get("picker") == "1") && httplib.IsPartial(r) {
		renderPage(app, w, r, http.StatusOK, fragments.Page{
			Title: "Upload files",
			Main:  fragments.PickerRefresh(),
		})
		return
	}
	target, err := d.browseURL(parent)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	redirectTo(w, r, target)
}

// storeUpload creates one file from an uploaded part.
func (d deps) storeUpload(ctx context.Context, parent *Node, header *multipart.FileHeader) (Node, error) {
	file, err := header.Open()
	if err != nil {
		return Node{}, err
	}
	defer file.Close()
	if err := d.authorizeCreate(ctx, parent); err != nil {
		return Node{}, err
	}
	return Create(ctx, d.model, d.pool, d.store, parent, NewNode{
		Filename:    header.Filename,
		File:        file,
		Owner:       d.ownerFor(),
		Permissions: ForFile(),
	})
}

// editForm shows the rename form, with a file replacement for files.
func editForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	n, err := d.nodeFromPath(r.Context(), r, "id")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := AuthorizeChange(n, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	d.renderEdit(w, r, n, "")
}

func (d deps) renderEdit(w http.ResponseWriter, r *http.Request, n Node, errMsg string) {
	action, err := d.childRouteFor(nameEdit, n.ID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	cancel, err := nodeHref(d.app, n)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	// The edit form is only reached by a viewer who may change the node, and that same viewer may
	// delete it, so the delete link is always offered here.
	deleteHref, err := d.childRouteFor(nameDelete, n.ID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view := fragments.FormView{
		Title:      "Edit",
		Action:     action,
		Submit:     "Save",
		Error:      errMsg,
		Name:       n.Name(),
		Cancel:     cancel,
		DeleteHref: deleteHref,
		ShowName:   true,
		ShowFile:   !n.IsDirectory,
		FileName:   "file",
		FileLabel:  "Replace the file (optional)",
	}
	page, err := d.nodePage(r, n, "Edit", fragments.NodeForm(view))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.sendForm(w, r, formStatus(errMsg), page)
}

// editSubmit renames a node and, for a file, can replace its bytes.
func editSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	if err := AuthorizeChange(n, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	if err := parseForm(r); err != nil {
		d.fail(w, r, err)
		return
	}
	var (
		body     io.Reader
		filename string
	)
	file, name, hasFile, err := formFile(r, "file")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if hasFile && !n.IsDirectory {
		defer file.Close()
		body, filename = file, name
	}
	updated, err := Rename(ctx, d.model, d.pool, d.store, n, r.FormValue("name"), body, filename)
	if err != nil {
		d.renderEdit(w, r, n, reportError("edit", err))
		return
	}
	notifyNodeChange(app, ctx, NodeChangeEvent{NodeID: updated.ID, Subtree: updated.IsDirectory})
	target, err := nodeHref(d.app, updated)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	redirectTo(w, r, target)
}

// contentSubmit saves the text editor's contents to a file.
func contentSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	if err := AuthorizeChange(n, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	if n.IsDirectory {
		d.fail(w, r, validationf("a folder has no contents to edit"))
		return
	}
	if err := parseForm(r); err != nil {
		d.fail(w, r, err)
		return
	}
	content := r.FormValue("content")
	if len(content) > MaxTextBytes {
		d.fail(w, r, validationf("content is %d bytes; text writes are limited to %d bytes", len(content), MaxTextBytes))
		return
	}
	if _, err := Rename(ctx, d.model, d.pool, d.store, n, n.Name(), strings.NewReader(content), n.Name()); err != nil {
		d.fail(w, r, err)
		return
	}
	notifyNodeChange(app, ctx, NodeChangeEvent{NodeID: n.ID, Subtree: false})
	target, err := nodeHref(d.app, n)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	redirectTo(w, r, target)
}

// deleteForm asks for confirmation before a node and its contents are removed.
func deleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	n, err := d.nodeFromPath(r.Context(), r, "id")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := AuthorizeChange(n, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	action, err := d.childRouteFor(nameDelete, n.ID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	cancel, err := nodeHref(d.app, n)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view := fragments.FormView{
		Title:    "Delete",
		Action:   action,
		Submit:   "Delete",
		Message:  fmt.Sprintf("Delete %q? Folders delete everything inside them.", n.Name()),
		Cancel:   cancel,
		IsDelete: true,
	}
	page, err := d.nodePage(r, n, "Delete", fragments.DeleteConfirm(view))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	renderPage(app, w, r, http.StatusOK, page)
}

// deleteSubmit deletes a node and everything under it, then returns to the folder that held it.
func deleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	if err := AuthorizeChange(n, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	parent, err := d.parentNode(ctx, n)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := DeleteTree(ctx, d.model, d.pool, d.store, n); err != nil {
		d.fail(w, r, err)
		return
	}
	notifyNodeChange(app, ctx, NodeChangeEvent{NodeID: n.ID, Subtree: n.IsDirectory})
	target, err := d.browseURL(parent)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	redirectTo(w, r, target)
}

// moveForm shows the destination picker for one node.
func moveForm(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	if err := AuthorizeChange(n, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	current, err := d.parentNode(ctx, n)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.renderMove(w, r, []Node{n}, current, "")
}

// renderMove shows the move form for nodes. current is the folder they sit in now (nil = root).
func (d deps) renderMove(w http.ResponseWriter, r *http.Request, nodes []Node, current *Node, errMsg string) {
	pickHref, err := pickerURL(d.app, nameMoveSelect, "destination")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	var exclude *Node
	if len(nodes) == 1 && nodes[0].IsDirectory {
		exclude = &nodes[0]
		pickHref += "&exclude=" + itoa64(nodes[0].ID)
	}
	ids := make([]int64, len(nodes))
	for i, n := range nodes {
		ids[i] = n.ID
	}
	action, cancel, title, err := d.moveRoutes(nodes)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	dest := d.fieldFor(current, pickHref)
	choices, err := d.folderChoicesJSON(r.Context(), exclude)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	dest.Choices = choices
	view := fragments.FormView{
		Title:       title,
		Action:      action,
		Submit:      "Move",
		Error:       errMsg,
		Cancel:      cancel,
		ShowMove:    true,
		Destination: dest,
		IDs:         idTexts(ids),
	}
	var page fragments.Page
	if len(nodes) == 1 {
		page, err = d.nodePage(r, nodes[0], "Move", fragments.NodeForm(view))
	} else {
		page, err = d.formPage(r, nil, title, fragments.NodeForm(view))
	}
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.sendForm(w, r, formStatus(errMsg), page)
}

// moveRoutes returns the action, the cancel link, and the title for a move of nodes.
func (d deps) moveRoutes(nodes []Node) (string, string, string, error) {
	if len(nodes) == 1 {
		action, err := d.childRouteFor(nameMove, nodes[0].ID)
		if err != nil {
			return "", "", "", err
		}
		cancel, err := nodeHref(d.app, nodes[0])
		return action, cancel, "Move", err
	}
	action, err := routePath(d.app, nameBulkMoveSubmit)
	if err != nil {
		return "", "", "", err
	}
	cancel, err := d.browseURL(nil)
	return action, cancel, "Move selected", err
}

// moveSubmit moves a node into the chosen folder.
func moveSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	if err := AuthorizeChange(n, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	if err := parseForm(r); err != nil {
		d.fail(w, r, err)
		return
	}
	dest, err := d.destinationFromForm(ctx, r)
	if err != nil {
		d.renderMove(w, r, []Node{n}, nil, reportError("move", err))
		return
	}
	if err := d.authorizeCreate(ctx, dest); err != nil {
		d.fail(w, r, err)
		return
	}
	moved, err := Move(ctx, d.model, d.pool, n, dest)
	if err != nil {
		d.renderMove(w, r, []Node{n}, dest, reportError("move", err))
		return
	}
	notifyNodeChange(app, ctx, NodeChangeEvent{NodeID: moved.ID, Subtree: moved.IsDirectory})
	target, err := nodeHref(d.app, moved)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	redirectTo(w, r, target)
}

// bulkDeleteForm asks for confirmation before deleting the selected nodes.
func bulkDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	nodes, err := d.loadNodes(r.Context(), parseIDs(r.Form["id"]))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	for _, n := range nodes {
		if err := AuthorizeChange(n, d.actor); err != nil {
			d.fail(w, r, err)
			return
		}
	}
	action, err := routePath(d.app, nameBulkDeleteSubmit)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	cancel, err := d.browseURL(nil)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	ids := make([]int64, len(nodes))
	for i, n := range nodes {
		ids[i] = n.ID
	}
	view := fragments.FormView{
		Title:    "Delete selected",
		Action:   action,
		Submit:   "Delete",
		Message:  fmt.Sprintf("Delete %d selected items? Folders delete everything inside them.", len(nodes)),
		Cancel:   cancel,
		IDs:      idTexts(ids),
		IsDelete: true,
	}
	page, err := d.formPage(r, nil, "Delete selected", fragments.DeleteConfirm(view))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	renderPage(app, w, r, http.StatusOK, page)
}

// bulkDeleteSubmit deletes every selected node after checking all of them.
func bulkDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := parseForm(r); err != nil {
		d.fail(w, r, err)
		return
	}
	nodes, err := d.loadNodes(ctx, parseIDs(r.Form["id"]))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	for _, n := range nodes {
		if err := AuthorizeChange(n, d.actor); err != nil {
			d.fail(w, r, err)
			return
		}
	}
	for _, n := range nodes {
		if err := DeleteTree(ctx, d.model, d.pool, d.store, n); err != nil {
			d.fail(w, r, err)
			return
		}
	}
	notifyNodeChange(app, ctx, NodeChangeEvent{NodeID: 0, Subtree: true})
	target, err := d.browseURL(nil)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	redirectTo(w, r, target)
}

// bulkMoveForm shows the destination picker for the selected nodes.
func bulkMoveForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	nodes, err := d.loadNodes(r.Context(), parseIDs(r.Form["id"]))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	for _, n := range nodes {
		if err := AuthorizeChange(n, d.actor); err != nil {
			d.fail(w, r, err)
			return
		}
	}
	d.renderMove(w, r, nodes, nil, "")
}

// bulkMoveSubmit moves every selected node into the destination after checking all of them.
func bulkMoveSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := parseForm(r); err != nil {
		d.fail(w, r, err)
		return
	}
	nodes, err := d.loadNodes(ctx, parseIDs(r.Form["id"]))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	for _, n := range nodes {
		if err := AuthorizeChange(n, d.actor); err != nil {
			d.fail(w, r, err)
			return
		}
	}
	dest, err := d.destinationFromForm(ctx, r)
	if err != nil {
		d.renderMove(w, r, nodes, nil, reportError("bulk move", err))
		return
	}
	if err := d.authorizeCreate(ctx, dest); err != nil {
		d.fail(w, r, err)
		return
	}
	for _, n := range nodes {
		if _, err := Move(ctx, d.model, d.pool, n, dest); err != nil {
			d.renderMove(w, r, nodes, dest, reportError("bulk move", err))
			return
		}
	}
	notifyNodeChange(app, ctx, NodeChangeEvent{NodeID: 0, Subtree: true})
	target, err := d.browseURL(dest)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	redirectTo(w, r, target)
}

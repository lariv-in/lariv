package lib

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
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
func (d deps) createRoutes(parent *Node, fromPicker bool) (string, string, error) {
	cancel, err := d.browseURL(parent)
	if err != nil {
		return "", "", err
	}
	action, err := d.childRoute(nameCreate, nameCreateIn, parentIDOf(parent))
	if err != nil {
		return "", "", err
	}
	if fromPicker {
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
	action, cancel, err := d.createRoutes(parent, r.URL.Query().Get("picker") == "1")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view, err := d.createFormView(r.Context(), parent, parent == nil, action, cancel, "", "")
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
	if _, err := Create(ctx, d.model, d.pool, d.store, parent, in); err != nil {
		d.rerenderCreate(w, r, parent, in.Name, err)
		return
	}
	if r.URL.Query().Get("picker") == "1" && !wantsDocument(r) {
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
	action, cancel, routeErr := d.createRoutes(parent, r.URL.Query().Get("picker") == "1")
	if routeErr != nil {
		d.fail(w, r, routeErr)
		return
	}
	view, viewErr := d.createFormView(r.Context(), parent, r.PathValue("parent_id") == "", action, cancel, name, messageFor(err))
	if viewErr != nil {
		d.fail(w, r, viewErr)
		return
	}
	page, pageErr := d.formPage(r, parent, "New folder or file", fragments.NodeForm(view))
	if pageErr != nil {
		d.fail(w, r, pageErr)
		return
	}
	d.sendForm(w, r, statusFor(err), page)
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
	for _, header := range headers {
		if err := d.storeUpload(ctx, parent, header); err != nil {
			d.renderUploadForm(w, r, parent, fmt.Sprintf("%s: %s", header.Filename, messageFor(err)))
			return
		}
	}
	target, err := d.browseURL(parent)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	redirectTo(w, r, target)
}

// storeUpload creates one file from an uploaded part.
func (d deps) storeUpload(ctx context.Context, parent *Node, header *multipart.FileHeader) error {
	file, err := header.Open()
	if err != nil {
		return err
	}
	defer file.Close()
	if err := d.authorizeCreate(ctx, parent); err != nil {
		return err
	}
	_, err = Create(ctx, d.model, d.pool, d.store, parent, NewNode{
		Filename:    header.Filename,
		File:        file,
		Owner:       d.ownerFor(),
		Permissions: ForFile(),
	})
	return err
}

// archiveAccept filters the file picker. The server detects the format from the bytes, so this
// list only steers the user toward archives go-extract can read.
const archiveAccept = ".zip,.tar,.tgz,.tar.gz,.tar.bz2,.tar.xz,.tar.zst,.7z,.rar,.gz,.bz2,.xz,.zst,.lz4,.br,.sz,.zz"

// zipUploadForm shows the archive upload form. The archive replaces the folder's children.
func zipUploadForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	parent, err := d.parentFromPath(r.Context(), r)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.renderZipForm(w, r, parent, "")
}

func (d deps) renderZipForm(w http.ResponseWriter, r *http.Request, parent *Node, errMsg string) {
	if err := d.authorizeCreate(r.Context(), parent); err != nil {
		d.fail(w, r, err)
		return
	}
	cancel, err := d.browseURL(parent)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	action, err := d.childRoute(nameZipUpload, nameZipUploadIn, parentIDOf(parent))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	progressID := uuid.NewString()
	progressURL, err := zipProgressURL(d.app, progressID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view := fragments.FormView{
		Title:        "Upload an archive",
		Action:       action,
		Submit:       "Replace contents",
		Error:        errMsg,
		Cancel:       cancel,
		ShowFile:     true,
		FileName:     "archive_file",
		FileLabel:    "Archive",
		FileRequired: true,
		FileAccept:   archiveAccept,
		Message:      "The archive replaces everything directly inside this folder.",
		ProgressID:   progressID,
		ProgressURL:  progressURL,
	}
	page, err := d.formPage(r, parent, "Upload an archive", fragments.NodeForm(view))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.sendForm(w, r, formStatus(errMsg), page)
}

// zipUploadSubmit replaces the direct children of parent with the archive. Every direct child
// must be changeable, so a viewer cannot wipe a folder they only have create rights in.
func zipUploadSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	children, err := ListChildren(ctx, d.model, d.pool, d.store, parent, false, "")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	for _, child := range children {
		if err := AuthorizeChange(child, d.actor); err != nil {
			d.fail(w, r, err)
			return
		}
	}
	file, filename, ok, err := formFile(r, "archive_file")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !ok {
		d.renderZipForm(w, r, parent, "Choose an archive.")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	publish := d.progress.publisher(progressIDFrom(r), d.actor.UserID)
	result, err := ReplaceChildrenFromArchive(ctx, d.model, d.pool, d.store, parent, filename, data, d.ownerFor(), nil, publish)
	if err != nil {
		d.renderZipForm(w, r, parent, messageFor(err))
		return
	}
	d.renderZipResult(w, r, parent, result)
}

// renderZipResult shows what an import did: the format and the telemetry go-extract collected.
func (d deps) renderZipResult(w http.ResponseWriter, r *http.Request, parent *Node, result ArchiveResult) {
	back, err := d.browseURL(parent)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view := fragments.ArchiveResultView{
		Title:  "Archive imported",
		Format: result.Format,
		Rows:   archiveResultRows(result),
		Back:   back,
	}
	page, err := d.formPage(r, parent, "Archive imported", fragments.ArchiveResult(view))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.sendForm(w, r, http.StatusOK, page)
}

// archiveResultRows lists the telemetry an import reports, one row per line. Rows with nothing to
// report are left out.
func archiveResultRows(result ArchiveResult) []fragments.ResultRow {
	t := result.Telemetry
	rows := []fragments.ResultRow{
		{Label: "Files", Value: strconv.FormatInt(t.ExtractedFiles, 10)},
		{Label: "Folders", Value: strconv.FormatInt(t.ExtractedDirs, 10)},
		{Label: "Extracted size", Value: pgdb.BinarySize(t.ExtractionSize).String()},
		{Label: "Archive size", Value: pgdb.BinarySize(t.InputSize).String()},
		{Label: "Duration", Value: t.ExtractionDuration.Round(time.Millisecond).String()},
	}
	if t.UnsupportedFiles > 0 {
		value := strconv.FormatInt(t.UnsupportedFiles, 10) + " skipped, such as symlinks"
		if t.LastUnsupportedFile != "" {
			value += ", last " + t.LastUnsupportedFile
		}
		rows = append(rows, fragments.ResultRow{Label: "Unsupported entries", Value: value})
	}
	if t.PatternMismatches > 0 {
		rows = append(rows, fragments.ResultRow{Label: "Pattern mismatches", Value: strconv.FormatInt(t.PatternMismatches, 10)})
	}
	if t.ExtractionErrors > 0 {
		value := strconv.FormatInt(t.ExtractionErrors, 10)
		if t.LastExtractionError != nil {
			value += ": " + t.LastExtractionError.Error()
		}
		rows = append(rows, fragments.ResultRow{Label: "Errors", Value: value})
	}
	return rows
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
		d.renderEdit(w, r, n, messageFor(err))
		return
	}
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
		d.renderMove(w, r, []Node{n}, nil, messageFor(err))
		return
	}
	if err := d.authorizeCreate(ctx, dest); err != nil {
		d.fail(w, r, err)
		return
	}
	moved, err := Move(ctx, d.model, d.pool, n, dest)
	if err != nil {
		d.renderMove(w, r, []Node{n}, dest, messageFor(err))
		return
	}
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
		d.renderMove(w, r, nodes, nil, messageFor(err))
		return
	}
	if err := d.authorizeCreate(ctx, dest); err != nil {
		d.fail(w, r, err)
		return
	}
	for _, n := range nodes {
		if _, err := Move(ctx, d.model, d.pool, n, dest); err != nil {
			d.renderMove(w, r, nodes, dest, messageFor(err))
			return
		}
	}
	target, err := d.browseURL(dest)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	redirectTo(w, r, target)
}

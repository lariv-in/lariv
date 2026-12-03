package lib

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// MaxTextBytes is the largest file the text editor reads or writes.
const MaxTextBytes = 1024 * 1024

var errNotFound = errors.New("item not found")

// deps is what every handler needs from the bus and the request.
type deps struct {
	app   *core.App
	model *pgdb.Model
	pool  *pgxpool.Pool
	store Filestore
	actor usersLib.Actor
	sizes *sizeCache // nil in tests that build deps directly; sizes are then computed each time
}

// loadDeps reads the pool, the store, and the effective principal. It writes the failure when
// one is missing, and returns false.
func loadDeps(app *core.App, w http.ResponseWriter, r *http.Request) (deps, bool) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return deps{}, false
	}
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		serverError(w, errors.New("database pool not found; is lariv.pgdb installed?"))
		return deps{}, false
	}
	store, err := StoreFromBus(app)
	if err != nil {
		serverError(w, err)
		return deps{}, false
	}
	model, err := Model(app)
	if err != nil {
		serverError(w, err)
		return deps{}, false
	}
	return deps{app: app, model: model, pool: pool, store: store, actor: actor, sizes: &sizeCache{}}, true
}

// fail renders an error page with the status that matches err.
func (d deps) fail(w http.ResponseWriter, r *http.Request, err error) {
	status := statusFor(err)
	if status == http.StatusInternalServerError {
		log.Printf("filesystem: %s %s: %v", r.Method, r.URL.Path, err)
	}
	page := d.page(r, "Filesystem", []fragments.Crumb{rootCrumb(d.app)}, nil,
		fragments.ErrorPage("Could not complete that", messageFor(err)))
	renderPage(d.app, w, r, status, page)
}

// page assembles the document state. current is the open item, which the sidebar is built for.
// It is nil for the root.
func (d deps) page(r *http.Request, title string, crumbs []fragments.Crumb, current *Node, main templ.Component) fragments.Page {
	return fragments.Page{
		Title:   title,
		Crumbs:  crumbs,
		Sidebar: d.sidebarFor(r.Context(), current, r.URL.Path),
		Main:    main,
	}
}

// timeText formats a timestamp in the requesting user's timezone the way the detail pages show it.
func (d deps) timeText(ctx context.Context, t time.Time) string {
	return t.In(usersLib.Location(d.app, ctx)).Format("2006-01-02 15:04")
}

// nodeFromPath loads the node named by a path parameter.
func (d deps) nodeFromPath(ctx context.Context, r *http.Request, param string) (Node, error) {
	id, err := strconv.ParseInt(r.PathValue(param), 10, 64)
	if err != nil || id <= 0 {
		return Node{}, errNotFound
	}
	return d.nodeByID(ctx, id)
}

// nodeByID loads a node or returns errNotFound.
func (d deps) nodeByID(ctx context.Context, id int64) (Node, error) {
	n, ok, err := GetNode(ctx, d.model, d.pool, id)
	if err != nil {
		return Node{}, err
	}
	if !ok {
		return Node{}, errNotFound
	}
	return n, nil
}

// parentFromPath returns the folder named by parent_id, or nil for the root.
func (d deps) parentFromPath(ctx context.Context, r *http.Request) (*Node, error) {
	raw := r.PathValue("parent_id")
	if raw == "" {
		return nil, nil
	}
	return d.parentFromID(ctx, raw)
}

// parentFromID parses a form or path value. "0" and "" mean the root.
func (d deps) parentFromID(ctx context.Context, raw string) (*Node, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return nil, validationf("choose a folder")
	}
	if id <= 0 {
		return nil, nil
	}
	n, err := d.nodeByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &n, nil
}

// fieldFor is the picker value for a folder, or the root when folder is nil.
func (d deps) fieldFor(folder *Node, pickerHref string) fragments.FieldValue {
	field := fragments.FieldValue{Display: "Filesystem root", Href: pickerHref}
	if folder != nil {
		field.ID = folder.ID
		field.Display = folder.Name()
	}
	return field
}

// nodeHrefFor links a folder to its listing and a file to its detail page.
func (d deps) nodeHrefFor(n Node) (string, error) {
	if n.IsDirectory {
		return folderHref(d.app, n)
	}
	return nodeHref(d.app, n)
}

// sendForm writes a form. A 422 keeps the form on screen with its error message.
func (d deps) sendForm(w http.ResponseWriter, r *http.Request, status int, page fragments.Page) {
	renderPage(d.app, w, r, status, page)
}

// ownerNames maps owner IDs to display names from the users table.
func ownerNames(ctx context.Context, pool *pgxpool.Pool, owners []*int64) (map[int64]string, error) {
	seen := map[int64]bool{}
	var ids []int64
	for _, owner := range owners {
		if owner != nil && !seen[*owner] {
			seen[*owner] = true
			ids = append(ids, *owner)
		}
	}
	names := map[int64]string{}
	if len(ids) == 0 {
		return names, nil
	}
	rows, err := pool.Query(ctx, `SELECT id, name FROM users.users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id   int64
			name string
		)
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		names[id] = name
	}
	return names, rows.Err()
}

var fsColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "kind", Label: "Type"},
	{Key: "size", Label: "Size"},
	{Key: "owner", Label: "Owner"},
	{Key: "modified", Label: "Modified"},
}

func normalizeFsSort(raw string) string {
	switch strings.TrimSpace(raw) {
	case "Name ASC", "Name":
		return "Name ASC"
	case "Name DESC":
		return "Name DESC"
	case "Kind ASC", "Kind":
		return "Kind ASC"
	case "Kind DESC":
		return "Kind DESC"
	case "Size ASC", "Size":
		return "Size ASC"
	case "Size DESC":
		return "Size DESC"
	case "Owner ASC", "Owner":
		return "Owner ASC"
	case "Owner DESC":
		return "Owner DESC"
	case "Modified ASC", "Modified":
		return "Modified ASC"
	case "Modified DESC":
		return "Modified DESC"
	default:
		return ""
	}
}

func fsSortHeader(currentSort, column, label string, hrefFor func(nextSort string) string) fragments.SortHeader {
	dir := ""
	next := column + " ASC"
	switch currentSort {
	case column + " ASC":
		dir = "asc"
		next = column + " DESC"
	case column + " DESC":
		dir = "desc"
		next = ""
	}
	return fragments.SortHeader{
		Label: label,
		Dir:   dir,
		Href:  hrefFor(next),
	}
}

func (d deps) sortNodes(ctx context.Context, nodes []Node, sortSpec string) {
	if sortSpec == "" || len(nodes) < 2 {
		return
	}
	var sizes sizeIndex
	if sortSpec == "Size ASC" || sortSpec == "Size DESC" {
		if idx, err := d.loadSizes(ctx); err == nil {
			sizes = idx
		}
	}
	var owners map[int64]string
	if sortSpec == "Owner ASC" || sortSpec == "Owner DESC" {
		ids := make([]*int64, len(nodes))
		for i, n := range nodes {
			ids[i] = n.OwnerID
		}
		if m, err := ownerNames(ctx, d.pool, ids); err == nil {
			owners = m
		}
	}
	nodeSizeVal := func(n Node) int64 {
		if n.IsDirectory {
			return int64(sizes.folders[n.Path])
		}
		if n.SizeBytes != nil {
			return *n.SizeBytes
		}
		return -1
	}
	ownerVal := func(n Node) string {
		if n.OwnerID == nil || owners == nil {
			return ""
		}
		return strings.ToLower(owners[*n.OwnerID])
	}
	desc := strings.HasSuffix(sortSpec, " DESC")
	slices.SortStableFunc(nodes, func(a, b Node) int {
		var c int
		switch {
		case strings.HasPrefix(sortSpec, "Name "):
			c = cmp.Compare(strings.ToLower(a.Name()), strings.ToLower(b.Name()))
		case strings.HasPrefix(sortSpec, "Kind "):
			ka, kb := 1, 1
			if a.IsDirectory {
				ka = 0
			}
			if b.IsDirectory {
				kb = 0
			}
			c = cmp.Compare(ka, kb)
		case strings.HasPrefix(sortSpec, "Size "):
			c = cmp.Compare(nodeSizeVal(a), nodeSizeVal(b))
		case strings.HasPrefix(sortSpec, "Owner "):
			c = cmp.Compare(ownerVal(a), ownerVal(b))
		case strings.HasPrefix(sortSpec, "Modified "):
			c = a.UpdatedAt.Compare(b.UpdatedAt)
		}
		if desc {
			c = -c
		}
		if c != 0 {
			return c
		}
		return cmp.Compare(strings.ToLower(a.Name()), strings.ToLower(b.Name()))
	})
}

// rows builds listing rows for nodes, linking each row to its detail or folder page.
func (d deps) rows(ctx context.Context, nodes []Node, enabled map[string]bool) ([]fragments.Row, error) {
	rows, err := d.buildRows(ctx, nodes, d.nodeHrefFor, enabled)
	if err != nil {
		return nil, err
	}
	for i, n := range nodes {
		if AuthorizeChange(n, d.actor) != nil {
			continue
		}
		if rows[i].EditHref, err = d.childRouteFor(nameEdit, n.ID); err != nil {
			return nil, err
		}
		if rows[i].DeleteHref, err = d.childRouteFor(nameDelete, n.ID); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

// buildRows formats listing rows for nodes using hrefOf for each row's link.
func (d deps) buildRows(ctx context.Context, nodes []Node, hrefOf func(Node) (string, error), enabled map[string]bool) ([]fragments.Row, error) {
	wantOwner := enabled == nil || enabled["owner"]
	wantSize := enabled == nil || enabled["size"]
	wantKind := enabled == nil || enabled["kind"]
	wantModified := enabled == nil || enabled["modified"]

	var names map[int64]string
	if wantOwner {
		owners := make([]*int64, len(nodes))
		for i, n := range nodes {
			owners[i] = n.OwnerID
		}
		var err error
		names, err = ownerNames(ctx, d.pool, owners)
		if err != nil {
			return nil, err
		}
	}
	out := make([]fragments.Row, 0, len(nodes))
	for _, n := range nodes {
		var href string
		var err error
		if hrefOf != nil {
			href, err = hrefOf(n)
			if err != nil {
				return nil, err
			}
		}
		row := fragments.Row{
			ID:          n.ID,
			IDText:      itoa64(n.ID),
			Name:        n.Name(),
			Href:        href,
			IsDirectory: n.IsDirectory,
		}
		if wantKind {
			if n.IsDirectory {
				row.Kind = "Directory"
			} else {
				row.Kind = "File"
			}
		}
		if wantSize {
			row.Size = d.nodeSizeText(ctx, n)
		}
		if wantModified {
			row.Modified = d.timeText(ctx, n.UpdatedAt)
		}
		if wantOwner && n.OwnerID != nil {
			row.Owner = names[*n.OwnerID]
		}
		out = append(out, row)
	}
	return out, nil
}

// fileSizeText is the human size of a file, or "-" when the blob is missing.
func (d deps) fileSizeText(ctx context.Context, n Node) string {
	size, ok, err := d.fileSize(ctx, n)
	if err != nil || !ok {
		return "-"
	}
	return pgdb.BinarySize(size).String()
}

// readText returns a file's text and whether it can be shown as text. A folder is never text.
// A file with no blob, or a blob that is missing, is empty text. A file over MaxTextBytes, or one
// that is not UTF-8, is not text.
func (d deps) readText(ctx context.Context, n Node) (string, bool, error) {
	text, isText, _, err := d.readFile(ctx, n)
	return text, isText, err
}

// readFile is readText that also reports whether the file's blob is missing. A missing blob reads
// as empty text, so callers that only need text can ignore it.
func (d deps) readFile(ctx context.Context, n Node) (text string, isText, missing bool, err error) {
	if n.IsDirectory {
		return "", false, false, nil
	}
	if n.FilePath == "" {
		return "", true, false, nil
	}
	body, size, err := fetchFile(ctx, d.model, d.pool, d.store, n)
	if err != nil {
		if errors.Is(err, ErrMissingBlob) {
			return "", true, true, nil
		}
		return "", false, false, err
	}
	defer body.Close()
	if size > MaxTextBytes {
		return "", false, false, nil
	}
	data, err := io.ReadAll(io.LimitReader(body, MaxTextBytes+1))
	if err != nil {
		return "", false, false, err
	}
	if len(data) > MaxTextBytes || !utf8.Valid(data) {
		return "", false, false, nil
	}
	return string(data), true, false, nil
}

// parseIDs reads node IDs from repeated "id" values. It drops duplicates and non-positive values.
func parseIDs(values []string) []int64 {
	var ids []int64
	for _, raw := range values {
		for part := range strings.SplitSeq(raw, ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			if err == nil && id > 0 {
				ids = append(ids, id)
			}
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// idTexts converts IDs to form values.
func idTexts(ids []int64) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = itoa64(id)
	}
	return out
}

// loadNodes loads every node in ids, or fails on the first missing one.
func (d deps) loadNodes(ctx context.Context, ids []int64) ([]Node, error) {
	if len(ids) == 0 {
		return nil, validationf("select at least one item")
	}
	nodes := make([]Node, 0, len(ids))
	for _, id := range ids {
		n, err := d.nodeByID(ctx, id)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, n)
	}
	return nodes, nil
}

// formFile opens the first upload under name. ok is false when the field is absent or empty.
func formFile(r *http.Request, name string) (multipart.File, string, bool, error) {
	if r.MultipartForm == nil || r.MultipartForm.File == nil {
		return nil, "", false, nil
	}
	headers := r.MultipartForm.File[name]
	if len(headers) == 0 || headers[0].Filename == "" {
		return nil, "", false, nil
	}
	file, err := headers[0].Open()
	if err != nil {
		return nil, "", false, err
	}
	return file, headers[0].Filename, true, nil
}

// formFiles opens every upload under name.
func formFiles(r *http.Request, name string) ([]*multipart.FileHeader, error) {
	if r.MultipartForm == nil || r.MultipartForm.File == nil {
		return nil, nil
	}
	var out []*multipart.FileHeader
	for _, header := range r.MultipartForm.File[name] {
		if header.Filename != "" {
			out = append(out, header)
		}
	}
	return out, nil
}

// parseForm reads urlencoded and multipart bodies.
func parseForm(r *http.Request) error {
	if err := r.ParseMultipartForm(32 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return validationf("could not read the form: %v", err)
	}
	return nil
}

// optionalID is a form value as an ID. Empty, zero, and negative values are nil.
func optionalID(raw string) *int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return nil
	}
	return &id
}

// ownerFor is the owner a new node gets: the creator.
func (d deps) ownerFor() *int64 {
	if d.actor.UserID == 0 {
		return nil
	}
	id := d.actor.UserID
	return &id
}

// browseURL is the detail page of folder, or the root page when folder is nil.
func (d deps) browseURL(folder *Node) (string, error) {
	if folder == nil {
		return routePath(d.app, nameRoot)
	}
	return folderHref(d.app, *folder)
}

// redirectTo sends a successful form to a page.
func redirectTo(w http.ResponseWriter, r *http.Request, path string) {
	http.Redirect(w, r, path, http.StatusSeeOther)
}

// blobHeaders sets download headers for a file name.
func blobHeaders(w http.ResponseWriter, name string, size int64) {
	ctype := mime.TypeByExtension(filepath.Ext(name))
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	if size >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
}

// zipHeaders sets download headers for an archive.
func zipHeaders(w http.ResponseWriter, name string, size int) {
	blobHeaders(w, name, int64(size))
	w.Header().Set("Content-Type", "application/zip")
}

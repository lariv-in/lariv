package lib

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// pickKind is what a picker offers: folders, files, or any node.
type pickKind int

const (
	pickFolders pickKind = iota
	pickFiles
	pickAny
)

// pickerLimit caps the choices in the flat searchable dropdown.
const pickerLimit = 500

var forIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func (k pickKind) accepts(n Node) bool {
	switch k {
	case pickFolders:
		return n.IsDirectory
	case pickFiles:
		return !n.IsDirectory
	default:
		return true
	}
}

// pickerRoutes names the root and in-folder routes of one picker, so navigation and QUERY
// submits stay on the same picker kind.
type pickerRoutes struct {
	plain  string
	within string
}

// pickerParams carries the foreign-key wiring parameters preserved across picker navigation,
// search, and pagination.
type pickerParams struct {
	forID   string
	exclude string
	multi   bool
	// pageSize is the rows per page, one of the table control's choices.
	pageSize int
}

func parsePickerBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func isExcluded(n Node, excluded *Node) bool {
	return excluded != nil && (n.Path == excluded.Path || strings.HasPrefix(n.Path, excluded.Path+"."))
}

// pickerHandler serves a nested picker table fragment. It lists the direct children of the path's
// folder (or the root) with breadcrumbs, columns, views, pagination, create action, and Lucene
// search matching the regular listing table. The "exclude" query drops a node and its subtree.
func pickerHandler(kind pickKind, routes pickerRoutes) handlerFunc {
	return func(app *core.App, w http.ResponseWriter, r *http.Request) {
		d, ok := loadDeps(app, w, r)
		if !ok {
			return
		}
		ctx := r.Context()
		scope, err := d.parentFromPath(ctx, r)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		prefs, err := LoadPreferences(ctx, d.pool)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		if scope == nil {
			if err := AuthorizeViewRoot(prefs, d.actor); err != nil {
				d.fail(w, r, err)
				return
			}
		} else {
			if !scope.IsDirectory {
				d.fail(w, r, validationf("%q is not a directory", scope.Name()))
				return
			}
			if err := AuthorizeView(*scope, d.actor); err != nil {
				d.fail(w, r, err)
				return
			}
			if err := AuthorizeOpen(*scope, d.actor); err != nil {
				d.fail(w, r, err)
				return
			}
		}

		values, err := requestValues(r)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		params := pickerParams{
			forID:    pickerForID(values.Get("for")),
			exclude:  strings.TrimSpace(values.Get("exclude")),
			multi:    parsePickerBool(values.Get("multi")),
			pageSize: webcomponents.ParsePageSize(values.Get("page_size")),
		}
		var excluded *Node
		if params.exclude != "" {
			ex, err := d.parentFromID(ctx, params.exclude)
			if err != nil {
				d.fail(w, r, err)
				return
			}
			excluded = ex
		}
		if scope != nil && isExcluded(*scope, excluded) {
			d.fail(w, r, validationf("cannot choose inside the excluded folder"))
			return
		}

		query := strings.TrimSpace(values.Get("q"))
		children, err := ListChildren(ctx, d.model, d.pool, d.store, scope, kind == pickFolders, query)
		var searchErr error
		if err != nil {
			if _, ok := errors.AsType[ValidationError](err); !ok {
				d.fail(w, r, err)
				return
			}
			searchErr = err
			children = nil
		}

		var visible []Node
		for _, child := range children {
			if AuthorizeView(child, d.actor) == nil && !isExcluded(child, excluded) {
				visible = append(visible, child)
			}
		}

		sortSpec := normalizeFsSort(values.Get("sort"))
		d.sortNodes(ctx, visible, sortSpec)
		colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(values.Get("columns"), fsColumnSpecs)
		pageSize := params.pageSize
		page, pages := pageOf(values, len(visible), pageSize)
		slice := visible[(page-1)*pageSize : min(page*pageSize, len(visible))]
		rows, err := d.pickerPickRows(ctx, slice, kind, routes, params, colEnabled)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		d.renderPicker(w, r, kind, routes, scope, prefs, params, query, sortSpec, page, pages, rows, colOpts, colEnabled, colEncoded, searchErr)
	}
}

func (d deps) pickerPickRows(ctx context.Context, nodes []Node, kind pickKind, routes pickerRoutes, params pickerParams, enabled map[string]bool) ([]fragments.PickRow, error) {
	baseRows, err := d.buildRows(ctx, nodes, func(n Node) (string, error) {
		if !n.IsDirectory {
			return "", nil
		}
		return d.pickerHref(routes, &n, params, "", 0)
	}, enabled)
	if err != nil {
		return nil, err
	}
	out := make([]fragments.PickRow, len(nodes))
	for i, n := range nodes {
		display, err := pathSuffix(n.Path, 0)
		if err != nil {
			return nil, err
		}
		out[i] = fragments.PickRow{
			Row:        baseRows[i],
			Display:    display,
			Selectable: kind.accepts(n),
		}
	}
	return out, nil
}

// pickerTrail builds the breadcrumb trail inside the picker, collapsing unreadable ancestors.
func (d deps) pickerTrail(routes pickerRoutes, chain []Node, prefs Preferences, params pickerParams) ([]fragments.Crumb, error) {
	root := fragments.Crumb{Label: filesystemCrumb}
	if AuthorizeViewRoot(prefs, d.actor) == nil {
		href, err := d.pickerHref(routes, nil, params, "", 0)
		if err != nil {
			return nil, err
		}
		root.Href = href
	}
	crumbs := []fragments.Crumb{root}
	if len(chain) == 0 {
		return crumbs, nil
	}
	rest, err := collapsedCrumbs(chain, d.actor, func(n Node) (string, error) {
		return d.pickerHref(routes, &n, params, "", 0)
	})
	if err != nil {
		return nil, err
	}
	return append(crumbs, rest...), nil
}

// pickerUpHref returns the picker URL for the nearest readable and openable ancestor of scope,
// falling back to the filesystem root when readable, or "" when already at root or no parent is accessible.
func (d deps) pickerUpHref(routes pickerRoutes, scope *Node, chain []Node, prefs Preferences, params pickerParams) (string, error) {
	if scope == nil {
		return "", nil
	}
	for i := len(chain) - 2; i >= 0; i-- {
		anc := chain[i]
		if AuthorizeView(anc, d.actor) == nil && AuthorizeOpen(anc, d.actor) == nil {
			return d.pickerHref(routes, &anc, params, "", 0)
		}
	}
	if AuthorizeViewRoot(prefs, d.actor) == nil {
		return d.pickerHref(routes, nil, params, "", 0)
	}
	return "", nil
}

// renderPicker writes the picker form. A GET wraps it in a dialog; a QUERY replaces the form.
func (d deps) renderPicker(w http.ResponseWriter, r *http.Request, kind pickKind, routes pickerRoutes, scope *Node, prefs Preferences, params pickerParams, query, sortSpec string, page, pages int, rows []fragments.PickRow, colOpts []webcomponents.ColumnOption, colEnabled map[string]bool, colEncoded string, searchErr error) {
	ctx := r.Context()
	action, err := d.pickerHref(routes, scope, params, "", 0)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	schema, err := d.model.LuceneSchema()
	if err != nil {
		d.fail(w, r, err)
		return
	}
	var chain []Node
	if scope != nil {
		chain, err = Ancestors(ctx, d.model, d.pool, *scope)
		if err != nil {
			d.fail(w, r, err)
			return
		}
	}
	crumbs, err := d.pickerTrail(routes, chain, prefs, params)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	upHref, err := d.pickerUpHref(routes, scope, chain, prefs, params)
	if err != nil {
		d.fail(w, r, err)
		return
	}

	sortHref := func(nextSort string) string {
		href, err := d.pickerHref(routes, scope, params, query, 1)
		if err != nil {
			return ""
		}
		u, err := url.Parse(href)
		if err != nil {
			return href
		}
		q := u.Query()
		if nextSort != "" {
			q.Set("sort", nextSort)
		}
		if colEncoded != "" {
			q.Set("columns", colEncoded)
		}
		u.RawQuery = q.Encode()
		return u.String()
	}

	view := fragments.PickerView{
		ForID:        params.forID,
		Title:        pickerTitle(kind),
		Action:       action,
		Schema:       schema,
		Query:        query,
		Exclude:      params.exclude,
		Multi:        params.multi,
		Sort:         sortSpec,
		SortName:     fsSortHeader(sortSpec, "Name", "Name", sortHref),
		SortKind:     fsSortHeader(sortSpec, "Kind", "Type", sortHref),
		SortSize:     fsSortHeader(sortSpec, "Size", "Size", sortHref),
		SortOwner:    fsSortHeader(sortSpec, "Owner", "Owner", sortHref),
		SortModified: fsSortHeader(sortSpec, "Modified", "Modified", sortHref),
		UpHref:       upHref,
		Crumbs:       crumbs,
		Columns:      colOpts,
		Enabled:      colEnabled,
		Rows:         rows,
		Page:         page,
		Pages:        pages,
		PageSize:     params.pageSize,
		Empty:        "Nothing here yet.",
	}
	if kind != pickFiles {
		view.CanSelectCurrent = true
		if scope == nil {
			view.CurrentID = "0"
			view.CurrentDisplay = "Filesystem root"
			view.SelectCurrentLabel = "Use Filesystem root"
		} else {
			display, err := pathSuffix(scope.Path, 0)
			if err != nil {
				d.fail(w, r, err)
				return
			}
			view.CurrentID = itoa64(scope.ID)
			view.CurrentDisplay = display
			view.SelectCurrentLabel = "Use " + scope.Name()
		}
	}
	if AuthorizeCreateIn(scope, prefs, d.actor) == nil {
		createHref, err := d.childRoute(nameCreate, nameCreateIn, parentIDOf(scope))
		if err != nil {
			d.fail(w, r, err)
			return
		}
		uploadHref, err := d.childRoute(nameUpload, nameUploadIn, parentIDOf(scope))
		if err != nil {
			d.fail(w, r, err)
			return
		}
		view.CanCreate = true
		if id := webcomponents.SanitizeForID(params.forID); id != "" {
			view.CreateHref = webcomponents.AppendQuery(createHref, "for", id)
			view.UploadHref = webcomponents.AppendQuery(uploadHref, "for", id)
		} else {
			view.CreateHref = createHref + "?picker=1"
			view.UploadHref = uploadHref + "?picker=1"
		}
	}
	if page > 1 {
		if view.PrevHref, err = d.pickerHref(routes, scope, params, query, page-1); err != nil {
			d.fail(w, r, err)
			return
		}
	}
	if page < pages {
		if view.NextHref, err = d.pickerHref(routes, scope, params, query, page+1); err != nil {
			d.fail(w, r, err)
			return
		}
	}

	status := http.StatusOK
	if searchErr != nil {
		view.Error = messageFor(searchErr)
		status = http.StatusUnprocessableEntity
	}
	renderPage(d.app, w, r, status, fragments.Page{
		Title: view.Title,
		Main:  fragments.PickerForm(view),
		Modal: r.Method == http.MethodGet,
	})
}

// pickerHref builds a picker URL for folder (nil = root), preserving for, exclude, multi, and
// optional search query and page number.
func (d deps) pickerHref(routes pickerRoutes, folder *Node, params pickerParams, query string, page int) (string, error) {
	href, err := d.childRoute(routes.plain, routes.within, parentIDOf(folder))
	if err != nil {
		return "", err
	}
	u, err := url.Parse(href)
	if err != nil {
		return "", err
	}
	q := u.Query()
	if params.forID != "" {
		q.Set("for", params.forID)
	}
	if params.exclude != "" {
		q.Set("exclude", params.exclude)
	}
	if params.multi {
		q.Set("multi", "1")
	}
	if query != "" {
		q.Set("q", query)
	}
	if params.pageSize != webcomponents.ParsePageSize("") {
		q.Set("page_size", strconv.Itoa(params.pageSize))
	}
	if page > 0 {
		q.Set("page", strconv.Itoa(page))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func pickerTitle(kind pickKind) string {
	switch kind {
	case pickFolders:
		return "Choose a folder"
	case pickFiles:
		return "Choose a file"
	default:
		return "Choose an item"
	}
}

// pickerForID is the foreign-key element id that the picker's rows report to. It is restricted
// to safe characters, so the value can sit in an attribute.
func pickerForID(raw string) string {
	if forIDPattern.MatchString(raw) {
		return raw
	}
	return "destination"
}

// folderChoicesJSON is the choices attribute for a folder foreign-key: the root, then every
// visible folder as [value, label]. exclude drops a node and its subtree.
func (d deps) folderChoicesJSON(ctx context.Context, exclude *Node) (string, error) {
	nodes, err := AllNodes(ctx, d.model, d.pool)
	if err != nil {
		return "", err
	}
	items := make([][2]string, 0, len(nodes)+1)
	items = append(items, [2]string{"0", "Filesystem root"})
	for _, n := range nodes {
		if !n.IsDirectory || AuthorizeView(n, d.actor) != nil || isExcluded(n, exclude) {
			continue
		}
		label, err := pathSuffix(n.Path, 0)
		if err != nil {
			return "", err
		}
		items = append(items, [2]string{itoa64(n.ID), label})
		if len(items)-1 >= pickerLimit {
			break
		}
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

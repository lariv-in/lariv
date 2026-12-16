package lib

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/documents/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var tagColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name", Default: true},
	{Key: "color", Label: "Color", Default: true},
}

func tagListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	model, err := documentTagModel(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sort := strings.TrimSpace(vals.Get("sort"))
	pageNum := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	cols, enabled, encoded := webcomponents.ParseColumns(vals.Get("columns"), tagColumnSpecs)

	rows, total, err := listDocumentTags(r.Context(), pool, model, q, sort, pageNum, pageSize)
	var searchErr string
	if err != nil {
		var valErr ValidationError
		if errors.As(err, &valErr) {
			searchErr = valErr.Message
			rows = nil
			total = 0
		} else {
			serverError(w, err)
			return
		}
	}

	basePath := routePath(app, nameTagList)
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	viewRows := make([]fragments.TagRow, 0, len(rows))
	for _, row := range rows {
		idStr := itoa64(row.ID)
		viewRows = append(viewRows, fragments.TagRow{
			IDText:     idStr,
			Name:       row.Name,
			Color:      u24ToHex(uint32(row.Color)),
			Href:       routePath(app, nameTagDetail, idStr),
			EditHref:   routePath(app, nameTagEdit, idStr),
			DeleteHref: routePath(app, nameTagDelete, idStr),
		})
	}
	schema := ""
	if s, err := model.LuceneSchema(); err == nil {
		schema = s
	}

	view := fragments.TagTableView{
		Action:         basePath,
		CreateHref:     routePath(app, nameTagCreate),
		Query:          q,
		Schema:         schema,
		Sort:           sort,
		ColumnsEncoded: encoded,
		Columns:        cols,
		Enabled:        enabled,
		Rows:           viewRows,
		NameHref:       pageURL(basePath, q, toggleSort(sort, "Name"), 1, encoded, pageSize),
		ColorHref:      pageURL(basePath, q, toggleSort(sort, "Color"), 1, encoded, pageSize),
		Error:          searchErr,
		Page:           pageNum,
		Pages:          pages,
		PageSize:       pageSize,
		PrevHref:       prevPageURL(basePath, q, sort, pageNum, encoded, pageSize),
		NextHref:       nextPageURL(basePath, q, sort, pageNum, pages, encoded, pageSize),
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Document Tags",
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Tags"}},
		Sidebar: documentsSidebarTab(app, "tags"),
		Main:    fragments.TagTable(view),
	})
}

func tagCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	view := blankTagForm(app)
	view.Action = webcomponents.WithFor(routePath(app, nameTagCreatePost), r)
	view.Name = webcomponents.PrefilledName("", r)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "New tag",
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Tags", Href: routePath(app, nameTagList)}, {Label: "New"}},
		Sidebar: documentsSidebarTab(app, "tags"),
		Main:    fragments.TagForm(view),
		Modal:   true,
	})
}

func tagCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	action := webcomponents.WithFor(routePath(app, nameTagCreatePost), r)
	name, color, view, err := readTagForm(app, r)
	view.Action = action
	if err != nil {
		renderPage(app, w, r, statusFor(err), fragments.Page{
			Title:   "New tag",
			Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Tags", Href: routePath(app, nameTagList)}, {Label: "New"}},
			Sidebar: documentsSidebarTab(app, "tags"),
			Main:    fragments.TagForm(view),
			Modal:   true,
		})
		return
	}
	row, err := insertDocumentTag(r.Context(), pool, name, color)
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), fragments.Page{
			Title:   "New tag",
			Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Tags", Href: routePath(app, nameTagList)}, {Label: "New"}},
			Sidebar: documentsSidebarTab(app, "tags"),
			Main:    fragments.TagForm(view),
			Modal:   true,
		})
		return
	}
	extra := map[string]string{"color": u24ToHex(uint32(row.Color))}
	webcomponents.FinishFkeyOrRedirect(w, r, itoa64(row.ID), row.Name, routePath(app, nameTagDetail, itoa64(row.ID)), extra)
}

func tagDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameTagList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	tag, err := findDocumentTag(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameTagList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}
	model, err := documentModel(app)
	if err != nil {
		serverError(w, err)
		return
	}

	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sort := strings.TrimSpace(vals.Get("sort"))
	pageNum := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), documentColumnSpecs)

	actor := requestActor(app, r)
	rows, total, err := listDocumentsByTag(r.Context(), pool, tag.ID, model, q, sort, pageNum, pageSize, colEnabled, &actor)
	var searchErr string
	if err != nil {
		var valErr ValidationError
		if errors.As(err, &valErr) {
			searchErr = valErr.Message
			rows = nil
			total = 0
		} else {
			serverError(w, err)
			return
		}
	}

	idStr := itoa64(tag.ID)
	basePath := routePath(app, nameTagDetail, idStr)
	docsView := buildListViewForPath(app, pool, usersLib.Location(app, r.Context()), actor, model, basePath, routePath(app, nameCreate)+"?tag_id="+idStr, rows, total, q, sort, pageNum, pageSize, searchErr, colOpts, colEnabled, colEncoded)

	view := fragments.TagDetailView{
		Name:      tag.Name,
		Color:     u24ToHex(uint32(tag.Color)),
		EditHref:  routePath(app, nameTagEdit, idStr),
		Documents: docsView,
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   tag.Name,
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Tags", Href: routePath(app, nameTagList)}, {Label: tag.Name}},
		Sidebar: documentsSidebarTab(app, "tags"),
		Main:    fragments.TagDetail(view),
	})
}

func tagEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameTagList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	tag, err := findDocumentTag(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameTagList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}
	idStr := itoa64(tag.ID)
	view := blankTagForm(app)
	view.Title = "Edit tag"
	view.Action = routePath(app, nameTagEditPost, idStr)
	view.Submit = "Save"
	view.Name = tag.Name
	view.Color = u24ToHex(uint32(tag.Color))
	view.DeleteHref = routePath(app, nameTagDelete, idStr)
	view.Cancel = routePath(app, nameTagDetail, idStr)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Edit tag",
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Tags", Href: routePath(app, nameTagList)}, {Label: tag.Name, Href: routePath(app, nameTagDetail, idStr)}, {Label: "Edit"}},
		Sidebar: documentsSidebarTab(app, "tags"),
		Main:    fragments.TagForm(view),
		Modal:   true,
	})
}

func tagEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameTagList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	idStr := itoa64(id)
	name, color, view, err := readTagForm(app, r)
	view.Title = "Edit tag"
	view.Action = routePath(app, nameTagEditPost, idStr)
	view.Submit = "Save"
	view.DeleteHref = routePath(app, nameTagDelete, idStr)
	view.Cancel = routePath(app, nameTagDetail, idStr)
	if err != nil {
		renderPage(app, w, r, statusFor(err), fragments.Page{
			Title:   "Edit tag",
			Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Tags", Href: routePath(app, nameTagList)}, {Label: "Edit"}},
			Sidebar: documentsSidebarTab(app, "tags"),
			Main:    fragments.TagForm(view),
			Modal:   true,
		})
		return
	}
	tag, err := updateDocumentTag(r.Context(), pool, id, name, color)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameTagList), http.StatusSeeOther)
			return
		}
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), fragments.Page{
			Title:   "Edit tag",
			Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Tags", Href: routePath(app, nameTagList)}, {Label: "Edit"}},
			Sidebar: documentsSidebarTab(app, "tags"),
			Main:    fragments.TagForm(view),
			Modal:   true,
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameTagDetail, itoa64(tag.ID)), http.StatusSeeOther)
}

func tagDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameTagList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	tag, err := findDocumentTag(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameTagList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}
	idStr := itoa64(tag.ID)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Delete " + tag.Name,
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Tags", Href: routePath(app, nameTagList)}, {Label: tag.Name, Href: routePath(app, nameTagDetail, idStr)}, {Label: "Delete"}},
		Sidebar: documentsSidebarTab(app, "tags"),
		Main: fragments.DeleteConfirm(fragments.DeleteView{
			Title:   "Delete tag",
			Action:  routePath(app, nameTagDeletePost, idStr),
			Cancel:  routePath(app, nameTagDetail, idStr),
			Message: "Delete tag \"" + tag.Name + "\"? Documents will keep their content.",
		}),
		Modal: true,
	})
}

func tagDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameTagList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := deleteDocumentTag(r.Context(), pool, id); err != nil {
		if !errors.As(err, &NotFoundError{}) {
			serverError(w, err)
			return
		}
	}
	http.Redirect(w, r, routePath(app, nameTagList), http.StatusSeeOther)
}

func tagSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	model, err := documentTagModel(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	forID := strings.TrimSpace(vals.Get("for"))
	sort := strings.TrimSpace(vals.Get("sort"))
	pageNum := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))

	rows, total, err := listDocumentTags(r.Context(), pool, model, q, sort, pageNum, pageSize)
	var searchErr string
	if err != nil {
		var valErr ValidationError
		if errors.As(err, &valErr) {
			searchErr = valErr.Message
			rows = nil
			total = 0
		} else {
			serverError(w, err)
			return
		}
	}

	viewRows := make([]fragments.TagRow, 0, len(rows))
	for _, row := range rows {
		viewRows = append(viewRows, fragments.TagRow{
			IDText: itoa64(row.ID),
			Name:   row.Name,
			Color:  u24ToHex(uint32(row.Color)),
		})
	}
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	basePath := routePath(app, nameTagSelect)
	extra := url.Values{}
	if forID != "" {
		extra.Set("for", forID)
	}
	if q != "" {
		extra.Set("q", q)
	}
	if sort != "" {
		extra.Set("sort", sort)
	}
	schema := ""
	if s, err := model.LuceneSchema(); err == nil {
		schema = s
	}

	view := fragments.TagSelectView{
		Action:     basePath,
		CreateHref: webcomponents.AppendQuery(routePath(app, nameTagCreate), "for", webcomponents.SanitizeForID(forID)),
		For:        forID,
		Query:      q,
		Schema:   schema,
		Sort:     sort,
		Error:    searchErr,
		Rows:     viewRows,
		Page:     pageNum,
		Pages:    pages,
		PageSize: pageSize,
		PrevHref: tagSelectPageURL(basePath, extra, pageNum-1, pages, pageSize),
		NextHref: tagSelectPageURL(basePath, extra, pageNum+1, pages, pageSize),
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Select Tags",
		Main:  fragments.TagSelect(view),
		Modal: true,
	})
}

func tagSelectPageURL(basePath string, extra url.Values, page, pages, pageSize int) string {
	if page < 1 || page > pages {
		return ""
	}
	v := url.Values{}
	for k, vals := range extra {
		v[k] = vals
	}
	if page > 1 {
		v.Set("page", itoa64(int64(page)))
	}
	if pageSize != defaultPageSize {
		v.Set("page_size", itoa64(int64(pageSize)))
	}
	enc := v.Encode()
	if enc == "" {
		return basePath
	}
	return basePath + "?" + enc
}

func blankTagForm(app *core.App) fragments.TagFormView {
	return fragments.TagFormView{
		Title:  "New tag",
		Action: routePath(app, nameTagCreatePost),
		Submit: "Create",
		Cancel: routePath(app, nameTagList),
		Color:  u24ToHex(defaultTagColor),
	}
}

func readTagForm(app *core.App, r *http.Request) (string, int32, fragments.TagFormView, error) {
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	colorRaw := strings.TrimSpace(vals.Get("color"))
	view := blankTagForm(app)
	view.Name = name
	view.Color = colorRaw
	if name == "" {
		view.Error = "Tag name is required."
		return "", 0, view, ValidationError{Message: view.Error}
	}
	if colorRaw == "" {
		colorRaw = u24ToHex(defaultTagColor)
		view.Color = colorRaw
	}
	u24, ok := hexToU24(colorRaw)
	if !ok {
		view.Error = "Color must be a 6-digit hex code (e.g. #6366f1)."
		return "", 0, view, ValidationError{Message: view.Error}
	}
	view.Color = u24ToHex(u24)
	return name, int32(u24), view, nil
}

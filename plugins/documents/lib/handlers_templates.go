package lib

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/documents/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var templateColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name", Default: true},
	{Key: "document_number_format", Label: "Document Number Format", Default: true},
	{Key: "tags", Label: "Tags", Default: true},
	{Key: "owner", Label: "Owner"},
}

func templateListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	model, err := documentTemplateModel(app)
	if err != nil {
		serverError(w, err)
		return
	}
	actor := requestActor(app, r)
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sort := strings.TrimSpace(vals.Get("sort"))
	pageNum := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	cols, enabled, encoded := webcomponents.ParseColumns(vals.Get("columns"), templateColumnSpecs)

	rows, total, err := listDocumentTemplates(r.Context(), pool, model, q, sort, pageNum, pageSize, &actor)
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

	var tagsByTmpl map[int64][]DocumentTag
	if enabled == nil || enabled["tags"] {
		tmplIDs := make([]int64, 0, len(rows))
		for _, row := range rows {
			tmplIDs = append(tmplIDs, row.ID)
		}
		if loaded, err := listTagsForDocumentTemplates(r.Context(), pool, tmplIDs); err == nil {
			tagsByTmpl = loaded
		}
	}

	var ownersByID map[int64]string
	if enabled == nil || enabled["owner"] {
		ownerIDs := make([]*int64, 0, len(rows))
		for _, row := range rows {
			ownerIDs = append(ownerIDs, row.OwnerID)
		}
		if loaded, err := ownerNames(r.Context(), pool, ownerIDs); err == nil {
			ownersByID = loaded
		}
	}

	basePath := routePath(app, nameTemplateList)
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	viewRows := make([]fragments.TemplateRow, 0, len(rows))
	for _, row := range rows {
		idStr := itoa64(row.ID)
		var tagBadges []fragments.TagBadge
		for _, t := range tagsByTmpl[row.ID] {
			tagBadges = append(tagBadges, fragments.TagBadge{
				Name:  t.Name,
				Color: u24ToHex(uint32(t.Color)),
			})
		}
		numFmt := row.DocumentNumberFormat
		if strings.TrimSpace(numFmt) == "" {
			numFmt = defaultDocumentNumberFormat
		}
		editHref, deleteHref := "", ""
		if row.Access.Allows(RightWrite, actor) {
			editHref = routePath(app, nameTemplateEdit, idStr)
			deleteHref = routePath(app, nameTemplateDelete, idStr)
		}
		var ownerDisplay string
		if row.OwnerID != nil {
			ownerDisplay = ownersByID[*row.OwnerID]
		}
		viewRows = append(viewRows, fragments.TemplateRow{
			IDText:               idStr,
			Name:                 row.Name,
			DocumentNumberFormat: numFmt,
			Tags:                 tagBadges,
			Owner:                ownerDisplay,
			Href:                 routePath(app, nameTemplateDetail, idStr),
			EditHref:             editHref,
			DuplicateAction:      routePath(app, nameTemplateDuplicate, idStr),
			DeleteHref:           deleteHref,
		})
	}
	schema := ""
	if s, err := model.LuceneSchema(); err == nil {
		schema = s
	}

	view := fragments.TemplateTableView{
		Action:                   basePath,
		CreateHref:               routePath(app, nameTemplateCreate),
		Query:                    q,
		Schema:                   schema,
		Sort:                     sort,
		ColumnsEncoded:           encoded,
		Columns:                  cols,
		Enabled:                  enabled,
		Rows:                     viewRows,
		NameHref:                 pageURL(basePath, q, toggleSort(sort, "Name"), 1, encoded, pageSize),
		DocumentNumberFormatHref: pageURL(basePath, q, toggleSort(sort, "DocumentNumberFormat"), 1, encoded, pageSize),
		Error:                    searchErr,
		Page:                     pageNum,
		Pages:                    pages,
		PageSize:                 pageSize,
		PrevHref:                 prevPageURL(basePath, q, sort, pageNum, encoded, pageSize),
		NextHref:                 nextPageURL(basePath, q, sort, pageNum, pages, encoded, pageSize),
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Document Templates",
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Templates"}},
		Sidebar: documentsSidebarTab(app, "templates"),
		Main:    fragments.TemplateTable(view),
	})
}

func templateCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	view := blankTemplateForm(app)
	view.Action = webcomponents.WithFor(routePath(app, nameTemplateCreatePost), r)
	view.Name = webcomponents.PrefilledName("", r)
	view.LuaTooltip = BuildLuaTooltip(r.Context(), app)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "New template",
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Templates", Href: routePath(app, nameTemplateList)}, {Label: "New"}},
		Sidebar: documentsSidebarTab(app, "templates"),
		Main:    fragments.TemplateForm(view),
		Modal:   true,
	})
}

func templateCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	action := webcomponents.WithFor(routePath(app, nameTemplateCreatePost), r)
	input, view, err := readTemplateForm(app, r, pool)
	view.Action = action
	if err != nil {
		renderPage(app, w, r, statusFor(err), fragments.Page{
			Title:   "New template",
			Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Templates", Href: routePath(app, nameTemplateList)}, {Label: "New"}},
			Sidebar: documentsSidebarTab(app, "templates"),
			Main:    fragments.TemplateForm(view),
			Modal:   true,
		})
		return
	}
	row, err := insertDocumentTemplate(r.Context(), pool, input.name, input.numFmt, input.htmlTmpl, input.defaultContent, input.defaultLuaScript, input.tagIDs)
	if err == nil {
		err = grantNew(r.Context(), pool, kindTemplate, row.ID, requestActor(app, r))
	}
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), fragments.Page{
			Title:   "New template",
			Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Templates", Href: routePath(app, nameTemplateList)}, {Label: "New"}},
			Sidebar: documentsSidebarTab(app, "templates"),
			Main:    fragments.TemplateForm(view),
			Modal:   true,
		})
		return
	}
	webcomponents.FinishFkeyOrRedirect(w, r, itoa64(row.ID), row.Name, routePath(app, nameTemplateDetail, itoa64(row.ID)), nil)
}

func templateDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameTemplateList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindTemplate, id, RightRead) {
		return
	}
	tmpl, err := findDocumentTemplate(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameTemplateList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}
	tags, err := listTagsForDocumentTemplate(r.Context(), pool, tmpl.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	var badges []fragments.TagBadge
	for _, t := range tags {
		badges = append(badges, fragments.TagBadge{
			Name:  t.Name,
			Color: u24ToHex(uint32(t.Color)),
		})
	}
	numFmt := tmpl.DocumentNumberFormat
	if strings.TrimSpace(numFmt) == "" {
		numFmt = defaultDocumentNumberFormat
	}
	htmlVal := tmpl.HTMLTemplate
	if strings.TrimSpace(htmlVal) == "" {
		htmlVal = DefaultHTMLTemplateForApp(app)
	}
	idStr := itoa64(tmpl.ID)
	view := fragments.TemplateDetailView{
		IDText:               idStr,
		Name:                 tmpl.Name,
		DocumentNumberFormat: numFmt,
		HTMLTemplate:         htmlVal,
		DefaultContent:       tmpl.DefaultContent,
		DefaultLuaScript:     tmpl.DefaultLuaScript,
		Tags:                 badges,
		EditHref:             routePath(app, nameTemplateEdit, idStr),
		DuplicateAction:      routePath(app, nameTemplateDuplicate, idStr),
		DeleteHref:           routePath(app, nameTemplateDelete, idStr),
	}
	actor := requestActor(app, r)
	if !tmpl.Access.Allows(RightWrite, actor) {
		view.EditHref, view.DeleteHref = "", ""
	}
	if AuthorizeSetAccess(tmpl.Access, actor) == nil {
		view.PermissionsHref = routePath(app, nameTemplatePermissions, idStr)
	}
	view.OwnerName = ownerName(r.Context(), pool, tmpl.OwnerID)
	view.RoleName = derefString(tmpl.Role)
	view.AccessSummary = tmpl.Permissions.Summary()
	if extra, err := renderDetailAddons(r.Context(), app, busTemplateDetailAddonsKey, tmpl.ID); err != nil {
		serverError(w, err)
		return
	} else {
		view.Extra = extra
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   tmpl.Name,
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Templates", Href: routePath(app, nameTemplateList)}, {Label: tmpl.Name}},
		Sidebar: documentsSidebarTab(app, "templates"),
		Main:    fragments.TemplateDetail(view),
	})
}

func templateEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameTemplateList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindTemplate, id, RightWrite) {
		return
	}
	tmpl, err := findDocumentTemplate(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameTemplateList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}
	tags, err := listTagsForDocumentTemplate(r.Context(), pool, tmpl.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	numFmt := tmpl.DocumentNumberFormat
	if strings.TrimSpace(numFmt) == "" {
		numFmt = defaultDocumentNumberFormat
	}
	htmlVal := tmpl.HTMLTemplate
	if strings.TrimSpace(htmlVal) == "" {
		htmlVal = DefaultHTMLTemplateForApp(app)
	}
	idStr := itoa64(tmpl.ID)
	view := fragments.TemplateFormView{
		Title:                "Edit template",
		Action:               routePath(app, nameTemplateEditPost, idStr),
		Submit:               "Save",
		Cancel:               routePath(app, nameTemplateDetail, idStr),
		Name:                 tmpl.Name,
		DocumentNumberFormat: numFmt,
		HTMLTemplate:         htmlVal,
		DefaultContent:       tmpl.DefaultContent,
		DefaultLuaScript:     tmpl.DefaultLuaScript,
		LuaTooltip:           BuildLuaTooltip(r.Context(), app),
		TagsJSON:             encodeDocumentTagsJSON(tags),
		TagsHref:             routePath(app, nameTagSelect),
		TagsCreateHref:       routePath(app, nameTagCreate),
		DeleteHref:           routePath(app, nameTemplateDelete, idStr),
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Edit template",
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Templates", Href: routePath(app, nameTemplateList)}, {Label: tmpl.Name, Href: routePath(app, nameTemplateDetail, idStr)}, {Label: "Edit"}},
		Sidebar: documentsSidebarTab(app, "templates"),
		Main:    fragments.TemplateForm(view),
		Modal:   true,
	})
}

func templateEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameTemplateList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindTemplate, id, RightWrite) {
		return
	}
	idStr := itoa64(id)
	input, view, err := readTemplateForm(app, r, pool)
	view.Title = "Edit template"
	view.Action = routePath(app, nameTemplateEditPost, idStr)
	view.Submit = "Save"
	view.DeleteHref = routePath(app, nameTemplateDelete, idStr)
	view.Cancel = routePath(app, nameTemplateDetail, idStr)
	if err != nil {
		renderPage(app, w, r, statusFor(err), fragments.Page{
			Title:   "Edit template",
			Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Templates", Href: routePath(app, nameTemplateList)}, {Label: "Edit"}},
			Sidebar: documentsSidebarTab(app, "templates"),
			Main:    fragments.TemplateForm(view),
			Modal:   true,
		})
		return
	}
	tmpl, err := updateDocumentTemplate(r.Context(), pool, id, input.name, input.numFmt, input.htmlTmpl, input.defaultContent, input.defaultLuaScript, input.tagIDs, true)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameTemplateList), http.StatusSeeOther)
			return
		}
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), fragments.Page{
			Title:   "Edit template",
			Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Templates", Href: routePath(app, nameTemplateList)}, {Label: "Edit"}},
			Sidebar: documentsSidebarTab(app, "templates"),
			Main:    fragments.TemplateForm(view),
			Modal:   true,
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameTemplateDetail, itoa64(tmpl.ID)), http.StatusSeeOther)
}

func templateDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameTemplateList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindTemplate, id, RightWrite) {
		return
	}
	tmpl, err := findDocumentTemplate(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameTemplateList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}
	idStr := itoa64(id)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Delete template",
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Templates", Href: routePath(app, nameTemplateList)}, {Label: tmpl.Name, Href: routePath(app, nameTemplateDetail, idStr)}, {Label: "Delete"}},
		Sidebar: documentsSidebarTab(app, "templates"),
		Main: fragments.DeleteConfirm(fragments.DeleteView{
			Title:   "Delete template",
			Action:  routePath(app, nameTemplateDeletePost, idStr),
			Cancel:  routePath(app, nameTemplateDetail, idStr),
			Message: "Delete document template " + tmpl.Name + "? Documents using this template will keep their content and number.",
		}),
		Modal: true,
	})
}

func templateDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameTemplateList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindTemplate, id, RightWrite) {
		return
	}
	if err := deleteDocumentTemplate(r.Context(), pool, id); err != nil {
		if !errors.As(err, &NotFoundError{}) {
			serverError(w, err)
			return
		}
	}
	http.Redirect(w, r, routePath(app, nameTemplateList), http.StatusSeeOther)
}

func templateDuplicateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameTemplateList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindTemplate, id, RightRead) {
		return
	}
	created, err := duplicateDocumentTemplate(r.Context(), pool, id)
	if err == nil {
		err = grantNew(r.Context(), pool, kindTemplate, created.ID, requestActor(app, r))
	}
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameTemplateList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}
	http.Redirect(w, r, routePath(app, nameTemplateDetail, itoa64(created.ID)), http.StatusSeeOther)
}

func templateSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	model, err := documentTemplateModel(app)
	if err != nil {
		serverError(w, err)
		return
	}
	actor := requestActor(app, r)
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	forID := strings.TrimSpace(vals.Get("for"))
	sort := strings.TrimSpace(vals.Get("sort"))
	pageNum := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))

	rows, total, err := listDocumentTemplates(r.Context(), pool, model, q, sort, pageNum, pageSize, &actor, RightExecute)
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

	viewRows := make([]fragments.TemplateRow, 0, len(rows))
	for _, row := range rows {
		numFmt := row.DocumentNumberFormat
		if strings.TrimSpace(numFmt) == "" {
			numFmt = defaultDocumentNumberFormat
		}
		viewRows = append(viewRows, fragments.TemplateRow{
			IDText:               itoa64(row.ID),
			Name:                 row.Name,
			DocumentNumberFormat: numFmt,
		})
	}
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	basePath := routePath(app, nameTemplateSelect)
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

	view := fragments.TemplateSelectView{
		Action:     basePath,
		CreateHref: webcomponents.AppendQuery(routePath(app, nameTemplateCreate), "for", webcomponents.SanitizeForID(forID)),
		For:        forID,
		Query:      q,
		Schema:     schema,
		Sort:       sort,
		Error:      searchErr,
		Rows:       viewRows,
		Page:       pageNum,
		Pages:      pages,
		PageSize:   pageSize,
		PrevHref:   tagSelectPageURL(basePath, extra, pageNum-1, pages, pageSize),
		NextHref:   tagSelectPageURL(basePath, extra, pageNum+1, pages, pageSize),
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Select Document Template",
		Main:  fragments.TemplateSelect(view),
		Modal: true,
	})
}

type templateDefaultsTag struct {
	Key   string `json:"Key"`
	Value string `json:"Value"`
	Color string `json:"Color,omitempty"`
}

type templateDefaultsResponse struct {
	DocumentNumber string                `json:"document_number"`
	Tags           []templateDefaultsTag `json:"tags"`
	Content        string                `json:"content"`
	LuaScript      string                `json:"lua_script"`
}

func templateDefaultsHandler(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, _ := poolFromBus(app)
	templateID := parseOptionalID(r.URL.Query().Get("template_id"))
	if err := templateUsable(r.Context(), pool, requestActor(app, r), templateID); err != nil {
		failAccess(w, err)
		return
	}
	docNum, err := previewNextDocumentNumber(r.Context(), pool, templateID)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			docNum = formatDocumentNumber(defaultDocumentNumberFormat, time.Now().UTC(), 1)
			writeJSON(w, http.StatusOK, templateDefaultsResponse{
				DocumentNumber: docNum,
				Tags:           []templateDefaultsTag{},
			})
			return
		}
		serverError(w, err)
		return
	}
	var defaultContent, defaultLuaScript string
	tagsOut := make([]templateDefaultsTag, 0)
	if pool != nil && templateID != nil {
		tmpl, err := findDocumentTemplate(r.Context(), pool, *templateID)
		if err != nil {
			if !errors.As(err, &NotFoundError{}) {
				serverError(w, err)
				return
			}
		} else {
			defaultContent = tmpl.DefaultContent
			defaultLuaScript = tmpl.DefaultLuaScript
			if patched, err := applyTemplateDefaultsPatches(r.Context(), app, templateID, defaultLuaScript); err == nil {
				defaultLuaScript = patched
			}
		}
		loaded, err := listTagsForDocumentTemplate(r.Context(), pool, *templateID)
		if err != nil {
			serverError(w, err)
			return
		}
		for _, t := range loaded {
			tagsOut = append(tagsOut, templateDefaultsTag{
				Key:   itoa64(t.ID),
				Value: t.Name,
				Color: u24ToHex(uint32(t.Color)),
			})
		}
	}
	writeJSON(w, http.StatusOK, templateDefaultsResponse{
		DocumentNumber: docNum,
		Tags:           tagsOut,
		Content:        defaultContent,
		LuaScript:      defaultLuaScript,
	})
}

func blankTemplateForm(app *core.App) fragments.TemplateFormView {
	return fragments.TemplateFormView{
		Title:                "New template",
		Action:               routePath(app, nameTemplateCreatePost),
		Submit:               "Create",
		Cancel:               routePath(app, nameTemplateList),
		DocumentNumberFormat: defaultDocumentNumberFormat,
		HTMLTemplate:         DefaultHTMLTemplateForApp(app),
		TagsJSON:             "[]",
		TagsHref:             routePath(app, nameTagSelect),
		TagsCreateHref:       routePath(app, nameTagCreate),
	}
}

type templateFormInput struct {
	name             string
	numFmt           string
	htmlTmpl         string
	defaultContent   string
	defaultLuaScript string
	tagIDs           []int64
}

func readTemplateForm(app *core.App, r *http.Request, pool *pgxpool.Pool) (templateFormInput, fragments.TemplateFormView, error) {
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	numFmt := strings.TrimSpace(vals.Get("document_number_format"))
	htmlTmpl := vals.Get("html_template")
	defaultContent := vals.Get("default_content")
	defaultLuaScript := vals.Get("default_lua_script")
	tagIDs := parseTagIDs(vals["tags"])

	tagsJSON := "[]"
	if pool != nil && len(tagIDs) > 0 {
		if loaded, err := findDocumentTagsByIDs(r.Context(), pool, tagIDs); err == nil {
			tagsJSON = encodeDocumentTagsJSON(loaded)
		}
	}

	view := blankTemplateForm(app)
	view.Name = name
	view.DocumentNumberFormat = numFmt
	view.HTMLTemplate = htmlTmpl
	view.DefaultContent = defaultContent
	view.DefaultLuaScript = defaultLuaScript
	view.LuaTooltip = BuildLuaTooltip(r.Context(), app)
	view.TagsJSON = tagsJSON

	if name == "" {
		view.Error = "Template name is required."
		return templateFormInput{}, view, ValidationError{Message: view.Error}
	}
	if _, _, _, err := validateTemplateInput(name, numFmt, htmlTmpl); err != nil {
		view.Error = err.Error()
		return templateFormInput{}, view, err
	}
	return templateFormInput{
		name:             name,
		numFmt:           numFmt,
		htmlTmpl:         htmlTmpl,
		defaultContent:   defaultContent,
		defaultLuaScript: defaultLuaScript,
		tagIDs:           tagIDs,
	}, view, nil
}

func parseOptionalID(raw string) *int64 {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	id, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || id <= 0 {
		return nil
	}
	return &id
}

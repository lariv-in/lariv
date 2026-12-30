package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/documents/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const defaultPageSize = 12

var documentColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "id", Label: "ID", Default: true},
	{Key: "document_number", Label: "Document Number", Default: true},
	{Key: "name", Label: "Name", Default: true},
	{Key: "revision_number", Label: "Revision Number", Default: true},
	{Key: "issued_date", Label: "Issued Date", Default: true},
	{Key: "tags", Label: "Tags", Default: true},
	{Key: "owner", Label: "Owner"},
	{Key: "created_at", Label: "Created"},
	{Key: "updated_at", Label: "Updated"},
}

func listPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	model, err := documentModel(app)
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
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), documentColumnSpecs)

	rows, total, err := listDocuments(r.Context(), pool, model, q, sort, pageNum, pageSize, colEnabled, &actor)
	var searchErr string
	if err != nil {
		var valErr ValidationError
		if errors.As(err, &valErr) {
			searchErr = valErr.Message
			rows = nil
			total = 0
		} else {
			log.Printf("documents: list: %v", err)
			serverError(w, err)
			return
		}
	}

	view := buildListViewForPath(app, pool, usersLib.Location(app, r.Context()), actor, model, routePath(app, nameList), routePath(app, nameCreate), rows, total, q, sort, pageNum, pageSize, searchErr, colOpts, colEnabled, colEncoded)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Documents",
		Crumbs:  []fragments.Crumb{{Label: "Documents"}},
		Sidebar: documentsSidebarTab(app, "list"),
		Main:    fragments.ListPage(view),
	})
}

func selectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	model, err := documentModel(app)
	if err != nil {
		serverError(w, err)
		return
	}
	actor := requestActor(app, r)
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	forID := strings.TrimSpace(vals.Get("for"))
	multi := vals.Get("multi") == "1"
	sort := strings.TrimSpace(vals.Get("sort"))
	pageNum := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))

	rows, total, err := listDocuments(r.Context(), pool, model, q, sort, pageNum, pageSize, nil, &actor)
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

	viewRows := make([]fragments.DocumentRow, 0, len(rows))
	for _, row := range rows {
		viewRows = append(viewRows, fragments.DocumentRow{
			IDText:         itoa64(row.ID),
			DocumentNumber: row.DocumentNumber,
			Name:           row.Name,
		})
	}
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	basePath := routePath(app, nameSelect)
	extra := url.Values{}
	if forID != "" {
		extra.Set("for", forID)
	}
	if multi {
		extra.Set("multi", "1")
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
	view := fragments.DocumentSelectView{
		Action:     basePath,
		CreateHref: webcomponents.AppendQuery(routePath(app, nameCreate), "for", webcomponents.SanitizeForID(forID)),
		For:        forID,
		Multi:      multi,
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
		Title: "Select Document",
		Main:  fragments.DocumentSelect(view),
		Modal: true,
	})
}

func buildListViewForPath(app *core.App, pool *pgxpool.Pool, loc *time.Location, actor usersLib.Actor, model interface{ LuceneSchema() (string, error) }, basePath, createHref string, rows []Document, total int64, q, sort string, page, pageSize int, searchErr string, colOpts []webcomponents.ColumnOption, colEnabled map[string]bool, colEncoded string) fragments.ListView {
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	var tagsByDoc map[int64][]DocumentTag
	if colEnabled == nil || colEnabled["tags"] {
		docIDs := make([]int64, 0, len(rows))
		for _, row := range rows {
			docIDs = append(docIDs, row.ID)
		}
		if loaded, err := listTagsForDocuments(context.Background(), pool, docIDs); err == nil {
			tagsByDoc = loaded
		}
	}
	var ownersByID map[int64]string
	if colEnabled == nil || colEnabled["owner"] {
		ownerIDs := make([]*int64, 0, len(rows))
		for _, row := range rows {
			ownerIDs = append(ownerIDs, row.OwnerID)
		}
		if loaded, err := ownerNames(context.Background(), pool, ownerIDs); err == nil {
			ownersByID = loaded
		}
	}
	rowViews := make([]fragments.DocumentRow, 0, len(rows))
	for _, row := range rows {
		idStr := itoa64(row.ID)
		var tagBadges []fragments.TagBadge
		for _, t := range tagsByDoc[row.ID] {
			tagBadges = append(tagBadges, fragments.TagBadge{
				Name:  t.Name,
				Color: u24ToHex(uint32(t.Color)),
			})
		}
		deleteHref := ""
		if row.Access.Allows(RightWrite, actor) {
			deleteHref = routePath(app, nameDelete, idStr)
		}
		var ownerDisplay string
		if row.OwnerID != nil {
			ownerDisplay = ownersByID[*row.OwnerID]
		}
		rowViews = append(rowViews, fragments.DocumentRow{
			IDText:         idStr,
			DocumentNumber: row.DocumentNumber,
			Name:           row.Name,
			RevisionNumber: row.RevisionNumber,
			IssuedDate:     formatDate(row.IssuedDate),
			Tags:           tagBadges,
			Owner:          ownerDisplay,
			Created:        formatTime(row.CreatedAt, loc),
			Updated:        formatTime(row.UpdatedAt, loc),
			Href:           routePath(app, nameDetail, idStr),
			DeleteHref:     deleteHref,
		})
	}
	schema := ""
	if s, err := model.LuceneSchema(); err == nil {
		schema = s
	}
	return fragments.ListView{
		Action:             basePath,
		CreateHref:         createHref,
		Query:              q,
		Schema:             schema,
		Sort:               sort,
		IDHref:             pageURL(basePath, q, toggleSort(sort, "ID"), 1, colEncoded, pageSize),
		DocumentNumberHref: pageURL(basePath, q, toggleSort(sort, "DocumentNumber"), 1, colEncoded, pageSize),
		NameHref:           pageURL(basePath, q, toggleSort(sort, "Name"), 1, colEncoded, pageSize),
		RevisionNumberHref: pageURL(basePath, q, toggleSort(sort, "RevisionNumber"), 1, colEncoded, pageSize),
		IssuedDateHref:     pageURL(basePath, q, toggleSort(sort, "IssuedDate"), 1, colEncoded, pageSize),
		CreatedHref:        pageURL(basePath, q, toggleSort(sort, "Created"), 1, colEncoded, pageSize),
		UpdatedHref:        pageURL(basePath, q, toggleSort(sort, "Updated"), 1, colEncoded, pageSize),
		Error:              searchErr,
		Columns:            colOpts,
		Enabled:            colEnabled,
		Rows:               rowViews,
		Page:               page,
		Pages:              pages,
		PageSize:           pageSize,
		PrevHref:           prevPageURL(basePath, q, sort, page, colEncoded, pageSize),
		NextHref:           nextPageURL(basePath, q, sort, page, pages, colEncoded, pageSize),
	}
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, _ := poolFromBus(app)
	var templateID *int64
	var templateIDStr, templateDisplay, defaultContent, defaultLuaScript string
	var defaultTagIDs []int64
	if pool != nil {
		if prefs, err := loadPreferences(r.Context(), pool); err == nil && prefs.DefaultTemplateID != nil {
			if tmpl, err := findDocumentTemplate(r.Context(), pool, *prefs.DefaultTemplateID); err == nil && templateUsable(r.Context(), pool, requestActor(app, r), &tmpl.ID) == nil {
				templateID = &tmpl.ID
				templateIDStr = itoa64(tmpl.ID)
				templateDisplay = tmpl.Name
				defaultTagIDs = tmpl.TagIDs
				defaultContent = tmpl.DefaultContent
				defaultLuaScript = tmpl.DefaultLuaScript
				if patched, err := applyTemplateDefaultsPatches(r.Context(), app, templateID, defaultLuaScript); err == nil {
					defaultLuaScript = patched
				}
			}
		}
	}
	prefilled, err := previewNextDocumentNumber(r.Context(), pool, templateID)
	if err != nil {
		prefilled = formatDocumentNumber(defaultDocumentNumberFormat, time.Now().UTC(), 1)
	}
	var preselectedTags []DocumentTag
	if pool != nil {
		var preIDs []int64
		if raw := strings.TrimSpace(r.URL.Query().Get("tag_id")); raw != "" {
			preIDs = parseTagIDs([]string{raw})
		} else if len(defaultTagIDs) > 0 {
			preIDs = defaultTagIDs
		}
		if len(preIDs) > 0 {
			if loaded, err := findDocumentTagsByIDs(r.Context(), pool, preIDs); err == nil {
				preselectedTags = loaded
			}
		}
	}
	loc := usersLib.Location(app, r.Context())
	today := time.Now().In(loc).Format("2006-01-02")
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "New document",
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "New"}},
		Sidebar: documentsSidebar(app, false, false),
		Main: fragments.DocumentForm(fragments.FormView{
			Title:                "New document",
			Action:               routePath(app, nameCreateSubmit),
			Cancel:               routePath(app, nameList),
			Submit:               "Create",
			TemplateID:           templateIDStr,
			TemplateDisplay:      templateDisplay,
			TemplateHref:         routePath(app, nameTemplateSelect),
			TemplateCreateHref:   routePath(app, nameTemplateCreate),
			TemplateDefaultsHref: routePath(app, nameTemplateDefaults),
			DocumentNumber:       prefilled,
			IssuedDate:           today,
			Content:              defaultContent,
			LuaScript:            defaultLuaScript,
			LuaTooltip:           BuildLuaTooltip(r.Context(), app),
			TagsJSON:             encodeDocumentTagsJSON(preselectedTags),
			TagsHref:             routePath(app, nameTagSelect),
			TagsCreateHref:       routePath(app, nameTagCreate),
		}),
		Modal: true,
	})
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := requestValues(r)
	docNumber := strings.TrimSpace(vals.Get("document_number"))
	name := strings.TrimSpace(vals.Get("name"))
	revisionNumber := strings.TrimSpace(vals.Get("revision_number"))
	issuedDateRaw := strings.TrimSpace(vals.Get("issued_date"))
	content := vals.Get("content")
	luaScript := vals.Get("lua_script")
	templateID := parseOptionalID(vals.Get("template_id"))
	tagIDs := parseTagIDs(vals["tags"])
	crumbs := []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "New"}}

	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}

	if err := templateUsable(r.Context(), pool, requestActor(app, r), templateID); err != nil {
		failAccess(w, err)
		return
	}
	templateIDStr, templateDisplay := resolveTemplateDisplay(r.Context(), pool, templateID)
	tagsJSON := "[]"
	if len(tagIDs) > 0 {
		if loaded, tErr := findDocumentTagsByIDs(r.Context(), pool, tagIDs); tErr == nil {
			tagsJSON = encodeDocumentTagsJSON(loaded)
		}
	}

	issuedDate, err := parseIssuedDate(issuedDateRaw)
	if err != nil {
		renderFormError(app, w, r, fragments.FormView{
			Title:                "New document",
			Action:               routePath(app, nameCreateSubmit),
			Cancel:               routePath(app, nameList),
			Submit:               "Create",
			Error:                err.Error(),
			TemplateID:           templateIDStr,
			TemplateDisplay:      templateDisplay,
			TemplateHref:         routePath(app, nameTemplateSelect),
			TemplateCreateHref:   routePath(app, nameTemplateCreate),
			TemplateDefaultsHref: routePath(app, nameTemplateDefaults),
			DocumentNumber:       docNumber,
			Name:                 name,
			RevisionNumber:       revisionNumber,
			IssuedDate:           issuedDateRaw,
			Content:              content,
			LuaScript:            luaScript,
			LuaTooltip:           BuildLuaTooltip(r.Context(), app),
			TagsJSON:             tagsJSON,
			TagsHref:             routePath(app, nameTagSelect),
			TagsCreateHref:       routePath(app, nameTagCreate),
		}, crumbs)
		return
	}

	if docNumber == "" {
		docNumber, err = nextDocumentNumber(r.Context(), pool, templateID)
		if err != nil {
			serverError(w, err)
			return
		}
	}
	created, err := createDocumentFull(r.Context(), pool, docNumber, name, revisionNumber, issuedDate, content, luaScript, templateID, actorIDPtr(app, r), tagIDs)
	if err != nil {
		renderFormErrorWithStatus(app, w, r, statusFor(err), fragments.FormView{
			Title:                "New document",
			Action:               routePath(app, nameCreateSubmit),
			Cancel:               routePath(app, nameList),
			Submit:               "Create",
			Error:                err.Error(),
			TemplateID:           templateIDStr,
			TemplateDisplay:      templateDisplay,
			TemplateHref:         routePath(app, nameTemplateSelect),
			TemplateCreateHref:   routePath(app, nameTemplateCreate),
			TemplateDefaultsHref: routePath(app, nameTemplateDefaults),
			DocumentNumber:       docNumber,
			Name:                 name,
			RevisionNumber:       revisionNumber,
			IssuedDate:           issuedDateRaw,
			Content:              content,
			LuaScript:            luaScript,
			LuaTooltip:           BuildLuaTooltip(r.Context(), app),
			TagsJSON:             tagsJSON,
			TagsHref:             routePath(app, nameTagSelect),
			TagsCreateHref:       routePath(app, nameTagCreate),
		}, crumbs)
		return
	}
	if err := grantNew(r.Context(), pool, kindDocument, created.ID, requestActor(app, r)); err != nil {
		serverError(w, err)
		return
	}
	http.Redirect(w, r, routePath(app, nameDetail, itoa64(created.ID)), http.StatusSeeOther)
}

func resolveTemplateDisplay(ctx context.Context, pool *pgxpool.Pool, templateID *int64) (string, string) {
	if templateID == nil || *templateID <= 0 {
		return "", ""
	}
	idStr := itoa64(*templateID)
	if pool == nil {
		return idStr, idStr
	}
	tmpl, err := findDocumentTemplate(ctx, pool, *templateID)
	if err != nil {
		return idStr, idStr
	}
	return idStr, tmpl.Name
}

func detailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindDocument, id, RightRead) {
		return
	}
	doc, err := getDocument(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}

	tags, err := listTagsForDocument(r.Context(), pool, doc.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	idStr := itoa64(doc.ID)
	actor := requestActor(app, r)
	view := buildDetailView(app, pool, r.Context(), actor, doc, doc.TemplateID, tags, tags, idStr, doc.DocumentNumber, doc.Name, doc.RevisionNumber, formatDate(doc.IssuedDate), doc.Content, doc.LuaScript, "")
	if extra, err := renderDetailAddons(r.Context(), app, busDetailAddonsKey, doc.ID); err != nil {
		serverError(w, err)
		return
	} else {
		view.Extra = extra
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   doc.DocumentNumber,
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: doc.DocumentNumber}},
		Sidebar: detailSidebar(app, doc, actor),
		Main:    fragments.DetailPage(view),
	})
}

func buildDetailView(app *core.App, pool *pgxpool.Pool, ctx context.Context, actor usersLib.Actor, doc Document, currentTemplateID *int64, currentTags, savedTags []DocumentTag, idStr, docNumber, name, revisionNumber, issuedDate, content, luaScript, errMsg string) fragments.DetailView {
	exportHTMLHref := routePath(app, nameExportHTML, idStr)
	templateIDStr, templateDisplay := resolveTemplateDisplay(ctx, pool, currentTemplateID)
	savedTemplateIDStr := ""
	if doc.TemplateID != nil {
		savedTemplateIDStr = itoa64(*doc.TemplateID)
	}
	readOnly := !doc.Access.Allows(RightWrite, actor)
	autosaveAction := routePath(app, nameAutosave, idStr)
	deleteHref := routePath(app, nameDelete, idStr)
	if readOnly {
		autosaveAction = ""
		deleteHref = ""
	}
	return fragments.DetailView{
		Title:               doc.DocumentNumber,
		Action:              routePath(app, nameDetailSubmit, idStr),
		AutosaveAction:      autosaveAction,
		PreviewAction:       routePath(app, namePreview),
		ExpectedUpdatedAt:   formatTimestamp(doc.UpdatedAt),
		Error:               errMsg,
		TemplateID:          templateIDStr,
		TemplateDisplay:     templateDisplay,
		TemplateHref:        routePath(app, nameTemplateSelect),
		TemplateCreateHref:  routePath(app, nameTemplateCreate),
		DocumentNumber:      docNumber,
		Name:                name,
		RevisionNumber:      revisionNumber,
		IssuedDate:          issuedDate,
		Content:             content,
		LuaScript:           luaScript,
		LuaTooltip:          BuildLuaTooltip(ctx, app),
		TagsJSON:            encodeDocumentTagsJSON(currentTags),
		TagsHref:            routePath(app, nameTagSelect),
		TagsCreateHref:      routePath(app, nameTagCreate),
		SavedTemplateID:     savedTemplateIDStr,
		SavedDocumentNumber: doc.DocumentNumber,
		SavedName:           doc.Name,
		SavedRevisionNumber: doc.RevisionNumber,
		SavedIssuedDate:     formatDate(doc.IssuedDate),
		SavedContent:        doc.Content,
		SavedLuaScript:      doc.LuaScript,
		SavedTags:           joinTagIDs(savedTags),
		DeleteHref:          deleteHref,
		DuplicateAction:     routePath(app, nameDuplicate, idStr),
		ExportHTMLHref:           exportHTMLHref,
		ExportStandaloneHTMLHref: exportHTMLHref + "?standalone=1",
		ExportHTMLFilename:       sanitizeFilename(doc.DocumentNumber, "html"),
		PrintHTMLHref:            exportHTMLHref + "?inline=1",
		ReadOnly:            readOnly,
		OwnerName:           ownerName(ctx, pool, doc.OwnerID),
		RoleName:            derefString(doc.Role),
		AccessSummary:       doc.Permissions.Summary(),
	}
}

func detailSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	idStr := itoa64(id)
	vals := requestValues(r)
	docNumber := strings.TrimSpace(vals.Get("document_number"))
	name := strings.TrimSpace(vals.Get("name"))
	revisionNumber := strings.TrimSpace(vals.Get("revision_number"))
	issuedDateRaw := strings.TrimSpace(vals.Get("issued_date"))
	content := vals.Get("content")
	luaScript := vals.Get("lua_script")
	templateID := parseOptionalID(vals.Get("template_id"))
	tagIDs := parseTagIDs(vals["tags"])

	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindDocument, id, RightWrite) {
		return
	}
	if err := templateChangeUsable(r.Context(), pool, requestActor(app, r), id, templateID); err != nil {
		failAccess(w, err)
		return
	}

	renderErr := func(status int, msg string) {
		doc, getErr := getDocument(r.Context(), pool, id)
		if getErr != nil {
			if errors.As(getErr, &NotFoundError{}) {
				http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
				return
			}
			serverError(w, getErr)
			return
		}
		savedTags, _ := listTagsForDocument(r.Context(), pool, id)
		currentTags, _ := findDocumentTagsByIDs(r.Context(), pool, tagIDs)
		view := buildDetailView(app, pool, r.Context(), requestActor(app, r), doc, templateID, currentTags, savedTags, idStr, docNumber, name, revisionNumber, issuedDateRaw, content, luaScript, msg)
		renderComponent(w, r, status, fragments.DetailForm(view))
	}

	if docNumber == "" {
		renderErr(http.StatusUnprocessableEntity, "Document number is required.")
		return
	}

	issuedDate, err := parseIssuedDate(issuedDateRaw)
	if err != nil {
		renderErr(http.StatusUnprocessableEntity, err.Error())
		return
	}

	expectedUpdatedAt, err := parseExpectedUpdatedAt(vals.Get("expected_updated_at"))
	if err != nil {
		renderErr(http.StatusUnprocessableEntity, err.Error())
		return
	}

	doc, err := updateDocumentFull(r.Context(), pool, id, docNumber, name, revisionNumber, issuedDate, content, luaScript, templateID, true, tagIDs, true, RevisionSourceManual, actorIDPtr(app, r), expectedUpdatedAt)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
			return
		}
		status := statusFor(err)
		// Render conflict errors as 422 on the HTML form so HTMX/UI swaps the error message;
		// autosaveSubmit preserves HTTP 409 JSON for conflict detection.
		if status == http.StatusConflict {
			status = http.StatusUnprocessableEntity
		}
		renderErr(status, err.Error())
		return
	}
	savedTags, _ := listTagsForDocument(r.Context(), pool, doc.ID)
	view := buildDetailView(app, pool, r.Context(), requestActor(app, r), doc, doc.TemplateID, savedTags, savedTags, idStr, doc.DocumentNumber, doc.Name, doc.RevisionNumber, formatDate(doc.IssuedDate), doc.Content, doc.LuaScript, "")
	renderComponent(w, r, http.StatusOK, fragments.DetailForm(view))
}

type autosaveResponse struct {
	OK             bool   `json:"ok"`
	Error          string `json:"error,omitempty"`
	UpdatedAt      string `json:"updated_at,omitempty"`
	TemplateID     string `json:"template_id,omitempty"`
	DocumentNumber string `json:"document_number,omitempty"`
	Name           string `json:"name,omitempty"`
	RevisionNumber string `json:"revision_number,omitempty"`
	IssuedDate     string `json:"issued_date,omitempty"`
	Content        string `json:"content,omitempty"`
	LuaScript      string `json:"lua_script,omitempty"`
	Tags           string `json:"tags,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func autosaveSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, autosaveResponse{Error: "invalid document id"})
		return
	}
	vals := requestValues(r)
	docNumber := strings.TrimSpace(vals.Get("document_number"))
	name := strings.TrimSpace(vals.Get("name"))
	revisionNumber := strings.TrimSpace(vals.Get("revision_number"))
	issuedDateRaw := strings.TrimSpace(vals.Get("issued_date"))
	content := vals.Get("content")
	luaScript := vals.Get("lua_script")
	templateID := parseOptionalID(vals.Get("template_id"))
	tagIDs := parseTagIDs(vals["tags"])

	if docNumber == "" {
		writeJSON(w, http.StatusUnprocessableEntity, autosaveResponse{Error: "Document number is required."})
		return
	}
	issuedDate, err := parseIssuedDate(issuedDateRaw)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, autosaveResponse{Error: err.Error()})
		return
	}
	expectedUpdatedAt, err := parseExpectedUpdatedAt(vals.Get("expected_updated_at"))
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, autosaveResponse{Error: err.Error()})
		return
	}

	pool, err := poolFromBus(app)
	if err != nil {
		log.Printf("documents: autosave pool: %v", err)
		writeJSON(w, http.StatusInternalServerError, autosaveResponse{Error: "internal error"})
		return
	}

	if !requireAccessJSON(app, w, r, pool, kindDocument, id, RightWrite) {
		return
	}
	if err := templateChangeUsable(r.Context(), pool, requestActor(app, r), id, templateID); err != nil {
		if errors.Is(err, ErrForbidden) {
			writeJSON(w, http.StatusForbidden, autosaveResponse{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, autosaveResponse{Error: "internal error"})
		return
	}
	doc, err := updateDocumentFull(r.Context(), pool, id, docNumber, name, revisionNumber, issuedDate, content, luaScript, templateID, true, tagIDs, true, RevisionSourceAutosave, actorIDPtr(app, r), expectedUpdatedAt)
	if err != nil {
		status := statusFor(err)
		if status == http.StatusInternalServerError {
			log.Printf("documents: autosave: %v", err)
			writeJSON(w, status, autosaveResponse{Error: "internal error"})
			return
		}
		writeJSON(w, status, autosaveResponse{Error: err.Error()})
		return
	}

	savedTags, _ := listTagsForDocument(r.Context(), pool, doc.ID)
	savedTemplateID := ""
	if doc.TemplateID != nil {
		savedTemplateID = itoa64(*doc.TemplateID)
	}
	writeJSON(w, http.StatusOK, autosaveResponse{
		OK:             true,
		UpdatedAt:      formatTimestamp(doc.UpdatedAt),
		TemplateID:     savedTemplateID,
		DocumentNumber: doc.DocumentNumber,
		Name:           doc.Name,
		RevisionNumber: doc.RevisionNumber,
		IssuedDate:     formatDate(doc.IssuedDate),
		Content:        doc.Content,
		LuaScript:      doc.LuaScript,
		Tags:           joinTagIDs(savedTags),
	})
}

func historyPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindDocument, id, RightRead) {
		return
	}
	doc, err := getDocument(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}

	vals := requestValues(r)
	pageNum := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	offset := (pageNum - 1) * pageSize
	revs, total, err := listDocumentRevisions(r.Context(), pool, doc.ID, pageSize, offset)
	if err != nil {
		serverError(w, err)
		return
	}

	loc := usersLib.Location(app, r.Context())
	idStr := itoa64(doc.ID)
	basePath := routePath(app, nameHistory, idStr)
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)

	rowViews := make([]fragments.RevisionRow, 0, len(revs))
	for _, rev := range revs {
		revIDStr := itoa64(rev.ID)
		author := "System"
		if rev.CreatedBy != nil {
			author = "User #" + itoa64(*rev.CreatedBy)
		}
		rowViews = append(rowViews, fragments.RevisionRow{
			IDText:         revIDStr,
			CreatedAt:      formatTime(rev.CreatedAt, loc),
			Author:         author,
			Source:         rev.Source,
			DocumentNumber: rev.DocumentNumber,
			Name:           rev.Name,
			RevisionNumber: rev.RevisionNumber,
			IssuedDate:     formatDate(rev.IssuedDate),
			Href:           routePath(app, nameHistoryDetail, idStr, revIDStr),
			RestoreHref:    routePath(app, nameHistoryRestore, idStr, revIDStr),
		})
	}

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   doc.DocumentNumber + " - History",
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: doc.DocumentNumber, Href: routePath(app, nameDetail, idStr)}, {Label: "History"}},
		Sidebar: detailSidebarTab(app, doc, requestActor(app, r), "history"),
		Main: fragments.HistoryPage(fragments.HistoryView{
			Title:       doc.DocumentNumber + " History",
			PruneAction: func() string { if doc.Access.Allows(RightWrite, requestActor(app, r)) { return routePath(app, nameHistoryPrune, idStr) }; return "" }(),
			Pruned:      r.URL.Query().Get("pruned") == "1",
			Rows:        rowViews,
			Page:        pageNum,
			Pages:       pages,
			PageSize:    pageSize,
			PrevHref:    prevPageURL(basePath, "", "", pageNum, "", pageSize),
			NextHref:    nextPageURL(basePath, "", "", pageNum, pages, "", pageSize),
		}),
	})
}

func historyDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	revID, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("revId")), 10, 64)
	if err != nil || revID <= 0 {
		http.Redirect(w, r, routePath(app, nameHistory, itoa64(id)), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindDocument, id, RightRead) {
		return
	}
	doc, err := getDocument(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}
	rev, err := getDocumentRevision(r.Context(), pool, id, revID)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameHistory, itoa64(id)), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}

	loc := usersLib.Location(app, r.Context())
	idStr := itoa64(doc.ID)
	revIDStr := itoa64(rev.ID)
	author := "System"
	if rev.CreatedBy != nil {
		author = "User #" + itoa64(*rev.CreatedBy)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   fmt.Sprintf("%s - Revision #%s", doc.DocumentNumber, revIDStr),
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: doc.DocumentNumber, Href: routePath(app, nameDetail, idStr)}, {Label: "History", Href: routePath(app, nameHistory, idStr)}, {Label: "#" + revIDStr}},
		Sidebar: detailSidebarTab(app, doc, requestActor(app, r), "history"),
		Main: fragments.HistoryDetailPage(fragments.HistoryDetailView{
			Title:          fmt.Sprintf("Revision #%s", revIDStr),
			RestoreAction:  func() string { if doc.Access.Allows(RightWrite, requestActor(app, r)) { return routePath(app, nameHistoryRestore, idStr, revIDStr) }; return "" }(),
			CreatedAt:      formatTime(rev.CreatedAt, loc),
			Author:         author,
			Source:         rev.Source,
			DocumentNumber: rev.DocumentNumber,
			Name:           rev.Name,
			RevisionNumber: rev.RevisionNumber,
			IssuedDate:     formatDate(rev.IssuedDate),
			Content:        rev.Content,
			LuaScript:      rev.LuaScript,
			LuaTooltip:     BuildLuaTooltip(r.Context(), app),
		}),
	})
}

func historyRestoreSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	revID, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("revId")), 10, 64)
	if err != nil || revID <= 0 {
		http.Redirect(w, r, routePath(app, nameHistory, itoa64(id)), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindDocument, id, RightWrite) {
		return
	}
	if _, err := restoreDocumentRevision(r.Context(), pool, id, revID, actorIDPtr(app, r)); err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}
	http.Redirect(w, r, routePath(app, nameDetail, itoa64(id)), http.StatusSeeOther)
}

func historyPruneSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindDocument, id, RightWrite) {
		return
	}
	if _, err := pruneAutosaveRevisions(r.Context(), pool, id); err != nil {
		serverError(w, err)
		return
	}
	http.Redirect(w, r, routePath(app, nameHistory, itoa64(id))+"?pruned=1", http.StatusSeeOther)
}

func deleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindDocument, id, RightWrite) {
		return
	}
	doc, err := getDocument(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}
	idStr := itoa64(doc.ID)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Delete " + doc.DocumentNumber,
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: doc.DocumentNumber, Href: routePath(app, nameDetail, idStr)}, {Label: "Delete"}},
		Sidebar: detailSidebar(app, doc, requestActor(app, r)),
		Main: fragments.DeleteConfirm(fragments.DeleteView{
			Title:   "Delete document",
			Action:  routePath(app, nameDeleteSubmit, idStr),
			Cancel:  routePath(app, nameDetail, idStr),
			Message: fmt.Sprintf("Delete document %q? This cannot be undone.", doc.DocumentNumber),
		}),
		Modal: true,
	})
}

func deleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindDocument, id, RightWrite) {
		return
	}
	if err := deleteDocument(r.Context(), pool, id); err != nil {
		if !errors.As(err, &NotFoundError{}) {
			serverError(w, err)
			return
		}
	}
	http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
}

func duplicateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindDocument, id, RightRead) {
		return
	}
	doc, err := getDocument(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
			return
		}
		serverError(w, err)
		return
	}
	newDocNumber, err := nextDocumentNumber(r.Context(), pool, doc.TemplateID)
	if err != nil {
		serverError(w, err)
		return
	}
	loc := usersLib.Location(app, r.Context())
	today := time.Now().In(loc).Format("2006-01-02")
	issuedDate, err := parseIssuedDate(today)
	if err != nil {
		serverError(w, err)
		return
	}
	tags, _ := listTagsForDocument(r.Context(), pool, doc.ID)
	created, err := createDocumentFull(r.Context(), pool, newDocNumber, doc.Name, doc.RevisionNumber, issuedDate, doc.Content, doc.LuaScript, doc.TemplateID, actorIDPtr(app, r), tagIDsFromTags(tags))
	if err != nil {
		serverError(w, err)
		return
	}
	if err := grantNew(r.Context(), pool, kindDocument, created.ID, requestActor(app, r)); err != nil {
		serverError(w, err)
		return
	}
	http.Redirect(w, r, routePath(app, nameDetail, itoa64(created.ID)), http.StatusSeeOther)
}

func exportHTMLHandler(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		http.Error(w, "invalid document id", http.StatusBadRequest)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !requireAccess(app, w, r, pool, kindDocument, id, RightRead) {
		return
	}
	doc, err := getDocument(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Error(w, "document not found", http.StatusNotFound)
			return
		}
		serverError(w, err)
		return
	}
	rendered, err := renderDocumentWithTemplate(r.Context(), app, pool, doc)
	if err != nil {
		serverError(w, err)
		return
	}
	if r.URL.Query().Get("standalone") == "1" {
		bundled, err := BundleStandaloneHTML(r.Context(), app, r, rendered)
		if err != nil {
			log.Printf("documents: export standalone html: %v", err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		rendered = bundled
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.URL.Query().Get("inline") != "1" {
		filename := sanitizeFilename(doc.DocumentNumber, "html")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	}
	_, _ = io.WriteString(w, rendered)
}

func previewHTMLHandler(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := requestValues(r)
	docNumber := strings.TrimSpace(vals.Get("document_number"))
	name := strings.TrimSpace(vals.Get("name"))
	revisionNumber := strings.TrimSpace(vals.Get("revision_number"))
	issuedDateRaw := strings.TrimSpace(vals.Get("issued_date"))
	content := vals.Get("content")
	luaScript := vals.Get("lua_script")
	templateID := parseOptionalID(vals.Get("template_id"))

	issuedDate, err := parseIssuedDate(issuedDateRaw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	pool, _ := poolFromBus(app)
	if err := templateUsable(r.Context(), pool, requestActor(app, r), templateID); err != nil {
		failAccess(w, err)
		return
	}
	rendered, err := renderDocumentWithTemplate(r.Context(), app, pool, Document{
		DocumentNumber: docNumber,
		Name:           name,
		RevisionNumber: revisionNumber,
		IssuedDate:     issuedDate,
		Content:        content,
		LuaScript:      luaScript,
		TemplateID:     templateID,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, rendered)
}

func renderDocumentWithTemplate(ctx context.Context, app *core.App, pool *pgxpool.Pool, doc Document) (string, error) {
	var tmplVal string
	if pool != nil && doc.TemplateID != nil && *doc.TemplateID > 0 {
		tmpl, err := findDocumentTemplate(ctx, pool, *doc.TemplateID)
		if err != nil && !errors.As(err, &NotFoundError{}) {
			return "", err
		}
		if err == nil {
			tmplVal = tmpl.HTMLTemplate
		}
	}
	if strings.TrimSpace(tmplVal) == "" {
		tmplVal = DefaultHTMLTemplateForApp(app)
	}
	return RenderDocumentHTML(ctx, app, doc, tmplVal)
}

func preferencesForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	if !roleAllowed(requestActor(app, r)) {
		forbidden(w)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	prefs, err := loadPreferences(r.Context(), pool)
	if err != nil {
		serverError(w, err)
		return
	}
	defaultTmplID, defaultTmplDisplay := resolveTemplateDisplay(r.Context(), pool, prefs.DefaultTemplateID)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Document Preferences",
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Preferences"}},
		Sidebar: documentsSidebar(app, false, true),
		Main: fragments.PreferencesForm(fragments.PreferencesView{
			Action:                    routePath(app, namePrefsPost),
			Saved:                     r.URL.Query().Get("saved") == "1",
			DefaultTemplateID:         defaultTmplID,
			DefaultTemplateDisplay:    defaultTmplDisplay,
			DefaultTemplateHref:       routePath(app, nameTemplateSelect),
			DefaultTemplateCreateHref: routePath(app, nameTemplateCreate),
			DocumentAccessHref:        routePath(app, nameDefaultsGet) + "?kind=document",
			TemplateAccessHref:        routePath(app, nameDefaultsGet) + "?kind=template",
		}),
	})
}

func preferencesSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	if !roleAllowed(requestActor(app, r)) {
		forbidden(w)
		return
	}
	vals := requestValues(r)
	defaultTmplID := parseOptionalID(vals.Get("default_template_id"))
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := savePreferences(r.Context(), pool, Preferences{
		DefaultTemplateID: defaultTmplID,
	}); err != nil {
		defaultTmplIDStr, defaultTmplDisplay := resolveTemplateDisplay(r.Context(), pool, defaultTmplID)
		renderPage(app, w, r, statusFor(err), fragments.Page{
			Title:   "Document Preferences",
			Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Preferences"}},
			Sidebar: documentsSidebar(app, false, true),
			Main: fragments.PreferencesForm(fragments.PreferencesView{
				Action:                    routePath(app, namePrefsPost),
				Error:                     err.Error(),
				DefaultTemplateID:         defaultTmplIDStr,
				DefaultTemplateDisplay:    defaultTmplDisplay,
				DefaultTemplateHref:       routePath(app, nameTemplateSelect),
				DefaultTemplateCreateHref: routePath(app, nameTemplateCreate),
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, namePrefsGet)+"?saved=1", http.StatusSeeOther)
}

func renderFormError(app *core.App, w http.ResponseWriter, r *http.Request, view fragments.FormView, crumbs []fragments.Crumb) {
	renderFormErrorWithStatus(app, w, r, http.StatusUnprocessableEntity, view, crumbs)
}

func renderFormErrorWithStatus(app *core.App, w http.ResponseWriter, r *http.Request, status int, view fragments.FormView, crumbs []fragments.Crumb) {
	renderPage(app, w, r, status, fragments.Page{
		Title:   view.Title,
		Crumbs:  crumbs,
		Sidebar: documentsSidebar(app, false, false),
		Main:    fragments.DocumentForm(view),
	})
}

func documentsSidebar(app *core.App, listActive, prefsActive bool) templ.Component {
	active := ""
	switch {
	case listActive:
		active = "list"
	case prefsActive:
		active = "prefs"
	}
	return documentsSidebarTab(app, active)
}

func documentsSidebarTab(app *core.App, active string) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "Documents",
				Items: []fragments.SidebarItem{
					{Title: "All Documents", Href: routePath(app, nameList), Active: active == "list"},
					{Title: "Templates", Href: routePath(app, nameTemplateList), Active: active == "templates"},
					{Title: "Tags", Href: routePath(app, nameTagList), Active: active == "tags"},
					{Title: "Preferences", Href: routePath(app, namePrefsGet), Active: active == "prefs"},
				},
			},
		},
	})
}

func detailSidebar(app *core.App, doc Document, actor usersLib.Actor) templ.Component {
	return detailSidebarTab(app, doc, actor, "detail")
}

func detailSidebarTab(app *core.App, doc Document, actor usersLib.Actor, activeTab string) templ.Component {
	idStr := itoa64(doc.ID)
	docItems := []fragments.SidebarItem{
		{Title: "Detail", Href: routePath(app, nameDetail, idStr), Active: activeTab == "detail"},
		{Title: "History", Href: routePath(app, nameHistory, idStr), Active: activeTab == "history"},
	}
	if AuthorizeSetAccess(doc.Access, actor) == nil {
		docItems = append(docItems, fragments.SidebarItem{Title: "Permissions", Href: routePath(app, namePermissions, idStr), Active: activeTab == "permissions"})
	}
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: doc.DocumentNumber,
				Items: docItems,
			},
			{
				Title: "Documents",
				Items: []fragments.SidebarItem{
					{Title: "All Documents", Href: routePath(app, nameList)},
					{Title: "Templates", Href: routePath(app, nameTemplateList)},
					{Title: "Tags", Href: routePath(app, nameTagList)},
					{Title: "Preferences", Href: routePath(app, namePrefsGet)},
				},
			},
		},
	})
}

func parseTagIDs(raw []string) []int64 {
	var ids []int64
	for _, entry := range raw {
		for _, part := range strings.Split(entry, ",") {
			trimmed := strings.TrimSpace(part)
			if trimmed == "" {
				continue
			}
			if id, err := strconv.ParseInt(trimmed, 10, 64); err == nil && id > 0 {
				ids = append(ids, id)
			}
		}
	}
	return normalizeTagIDs(ids)
}

func encodeDocumentTagsJSON(tags []DocumentTag) string {
	type m2mItem struct {
		Key   string `json:"Key"`
		Value string `json:"Value"`
		Color string `json:"Color,omitempty"`
	}
	items := make([]m2mItem, 0, len(tags))
	for _, t := range tags {
		items = append(items, m2mItem{
			Key:   itoa64(t.ID),
			Value: t.Name,
			Color: u24ToHex(uint32(t.Color)),
		})
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func joinTagIDs(tags []DocumentTag) string {
	if len(tags) == 0 {
		return ""
	}
	ids := make([]int64, 0, len(tags))
	for _, t := range tags {
		if t.ID > 0 {
			ids = append(ids, t.ID)
		}
	}
	ids = normalizeTagIDs(ids)
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, itoa64(id))
	}
	return strings.Join(parts, ",")
}

func routePath(app *core.App, name string, values ...string) string {
	path, err := httplib.Path(app, routeOwner, name, values...)
	if err != nil {
		return ""
	}
	return path
}

func pathID(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.PathValue("id"))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, ValidationError{Message: "invalid id"}
	}
	return id, nil
}

func parsePositiveInt(raw string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

func itoa64(n int64) string {
	return strconv.FormatInt(n, 10)
}

func formatDate(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format("2006-01-02")
}

func parseIssuedDate(raw string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return nil, ValidationError{Message: "Issued date must be in YYYY-MM-DD format."}
	}
	utc := parsed.UTC()
	return &utc, nil
}

func actorIDPtr(app *core.App, r *http.Request) *int64 {
	actor, ok := actorFromBus(app, r.Context())
	if !ok || actor.UserID <= 0 {
		return nil
	}
	id := actor.UserID
	return &id
}

func formatTimestamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parseExpectedUpdatedAt(raw string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, trimmed)
	if err != nil {
		return nil, ValidationError{Message: "invalid expected_updated_at"}
	}
	utc := parsed.UTC()
	return &utc, nil
}

func formatTime(t *time.Time, loc *time.Location) string {
	if t == nil {
		return ""
	}
	if loc == nil {
		loc = time.UTC
	}
	return t.In(loc).Format("2006-01-02 15:04")
}

func requestValues(r *http.Request) url.Values {
	if r.Method == httplib.MethodQuery {
		vals := queryBodyValues(r)
		for k, v := range r.URL.Query() {
			if _, exists := vals[k]; !exists {
				vals[k] = v
			}
		}
		return vals
	}
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		ct := r.Header.Get("Content-Type")
		if strings.HasPrefix(ct, "multipart/form-data") {
			_ = r.ParseMultipartForm(1 << 20)
		} else {
			_ = r.ParseForm()
		}
		if len(r.PostForm) > 0 {
			return r.PostForm
		}
		return r.Form
	}
	return r.URL.Query()
}

func queryBodyValues(r *http.Request) url.Values {
	if r.Body == nil {
		return url.Values{}
	}
	const maxBytes = 10 << 20
	ct := r.Header.Get("Content-Type")
	if ct != "" {
		if media, params, err := mime.ParseMediaType(ct); err == nil && media == "multipart/form-data" {
			boundary := params["boundary"]
			if boundary == "" {
				return url.Values{}
			}
			reader := multipart.NewReader(io.LimitReader(r.Body, maxBytes+1), boundary)
			form, err := reader.ReadForm(maxBytes)
			if err != nil {
				return url.Values{}
			}
			return form.Value
		}
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBytes))
	if err != nil || len(body) == 0 {
		return url.Values{}
	}
	parsed, err := url.ParseQuery(string(body))
	if err != nil {
		return url.Values{}
	}
	return parsed
}

func toggleSort(current, col string) string {
	if current == col {
		return "-" + col
	}
	return col
}

func pageURL(basePath, q, sort string, page int, columns string, pageSize int) string {
	v := url.Values{}
	if q != "" {
		v.Set("q", q)
	}
	if sort != "" {
		v.Set("sort", sort)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	if columns != "" {
		v.Set("columns", columns)
	}
	if pageSize != defaultPageSize {
		v.Set("page_size", strconv.Itoa(pageSize))
	}
	enc := v.Encode()
	if enc == "" {
		return basePath
	}
	return basePath + "?" + enc
}

func prevPageURL(basePath, q, sort string, page int, columns string, pageSize int) string {
	if page <= 1 {
		return ""
	}
	return pageURL(basePath, q, sort, page-1, columns, pageSize)
}

func nextPageURL(basePath, q, sort string, page, pages int, columns string, pageSize int) string {
	if page >= pages {
		return ""
	}
	return pageURL(basePath, q, sort, page+1, columns, pageSize)
}

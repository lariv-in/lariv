package lib

import (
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
	{Key: "issued_date", Label: "Issued Date", Default: true},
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
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sort := strings.TrimSpace(vals.Get("sort"))
	pageNum := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), documentColumnSpecs)

	rows, total, err := listDocuments(r.Context(), pool, model, q, sort, pageNum, pageSize, colEnabled)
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

	view := buildListView(app, usersLib.Location(app, r.Context()), model, rows, total, q, sort, pageNum, pageSize, searchErr, colOpts, colEnabled, colEncoded)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Documents",
		Crumbs:  []fragments.Crumb{{Label: "Documents"}},
		Sidebar: documentsSidebar(app, true, false),
		Main:    fragments.ListPage(view),
	})
}

func buildListView(app *core.App, loc *time.Location, model interface{ LuceneSchema() (string, error) }, rows []Document, total int64, q, sort string, page, pageSize int, searchErr string, colOpts []webcomponents.ColumnOption, colEnabled map[string]bool, colEncoded string) fragments.ListView {
	basePath := routePath(app, nameList)
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	rowViews := make([]fragments.DocumentRow, 0, len(rows))
	for _, row := range rows {
		idStr := itoa64(row.ID)
		rowViews = append(rowViews, fragments.DocumentRow{
			IDText:         idStr,
			DocumentNumber: row.DocumentNumber,
			IssuedDate:     formatDate(row.IssuedDate),
			Created:        formatTime(row.CreatedAt, loc),
			Updated:        formatTime(row.UpdatedAt, loc),
			Href:           routePath(app, nameDetail, idStr),
			DeleteHref:     routePath(app, nameDelete, idStr),
		})
	}
	schema := ""
	if s, err := model.LuceneSchema(); err == nil {
		schema = s
	}
	return fragments.ListView{
		Action:             basePath,
		CreateHref:         routePath(app, nameCreate),
		Query:              q,
		Schema:             schema,
		Sort:               sort,
		IDHref:             pageURL(basePath, q, toggleSort(sort, "ID"), 1, colEncoded, pageSize),
		DocumentNumberHref: pageURL(basePath, q, toggleSort(sort, "DocumentNumber"), 1, colEncoded, pageSize),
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
	prefilled, err := previewNextDocumentNumber(r.Context(), pool)
	if err != nil {
		prefilled = formatDocumentNumber(defaultDocumentNumberFormat, time.Now().UTC(), 1)
	}
	loc := usersLib.Location(app, r.Context())
	today := time.Now().In(loc).Format("2006-01-02")
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "New document",
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "New"}},
		Sidebar: documentsSidebar(app, false, false),
		Main: fragments.DocumentForm(fragments.FormView{
			Title:          "New document",
			Action:         routePath(app, nameCreateSubmit),
			Cancel:         routePath(app, nameList),
			Submit:         "Create",
			DocumentNumber: prefilled,
			IssuedDate:     today,
		}),
		Modal: true,
	})
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := requestValues(r)
	docNumber := strings.TrimSpace(vals.Get("document_number"))
	issuedDateRaw := strings.TrimSpace(vals.Get("issued_date"))
	content := vals.Get("content")
	crumbs := []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "New"}}

	issuedDate, err := parseIssuedDate(issuedDateRaw)
	if err != nil {
		renderFormError(app, w, r, fragments.FormView{
			Title:          "New document",
			Action:         routePath(app, nameCreateSubmit),
			Cancel:         routePath(app, nameList),
			Submit:         "Create",
			Error:          err.Error(),
			DocumentNumber: docNumber,
			IssuedDate:     issuedDateRaw,
			Content:        content,
		}, crumbs)
		return
	}

	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if docNumber == "" {
		docNumber, err = nextDocumentNumber(r.Context(), pool)
		if err != nil {
			serverError(w, err)
			return
		}
	}
	created, err := createDocument(r.Context(), pool, docNumber, issuedDate, content)
	if err != nil {
		renderFormErrorWithStatus(app, w, r, statusFor(err), fragments.FormView{
			Title:          "New document",
			Action:         routePath(app, nameCreateSubmit),
			Cancel:         routePath(app, nameList),
			Submit:         "Create",
			Error:          err.Error(),
			DocumentNumber: docNumber,
			IssuedDate:     issuedDateRaw,
			Content:        content,
		}, crumbs)
		return
	}
	http.Redirect(w, r, routePath(app, nameDetail, itoa64(created.ID)), http.StatusSeeOther)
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
	view := buildDetailView(app, doc, idStr, doc.DocumentNumber, formatDate(doc.IssuedDate), doc.Content, "")
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   doc.DocumentNumber,
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: doc.DocumentNumber}},
		Sidebar: detailSidebar(app, doc),
		Main:    fragments.DetailPage(view),
	})
}

func buildDetailView(app *core.App, doc Document, idStr, docNumber, issuedDate, content, errMsg string) fragments.DetailView {
	exportHTMLHref := routePath(app, nameExportHTML, idStr)
	return fragments.DetailView{
		Title:               doc.DocumentNumber,
		Action:              routePath(app, nameDetailSubmit, idStr),
		Error:               errMsg,
		DocumentNumber:      docNumber,
		IssuedDate:          issuedDate,
		Content:             content,
		SavedDocumentNumber: doc.DocumentNumber,
		SavedIssuedDate:     formatDate(doc.IssuedDate),
		SavedContent:        doc.Content,
		DeleteHref:          routePath(app, nameDelete, idStr),
		ExportHTMLHref:      exportHTMLHref,
		ExportHTMLFilename:  sanitizeFilename(doc.DocumentNumber, "html"),
		PrintHTMLHref:       exportHTMLHref + "?inline=1",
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
	issuedDateRaw := strings.TrimSpace(vals.Get("issued_date"))
	content := vals.Get("content")

	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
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
		view := buildDetailView(app, doc, idStr, docNumber, issuedDateRaw, content, msg)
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

	if err := updateDocument(r.Context(), pool, id, docNumber, issuedDate, content); err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
			return
		}
		renderErr(statusFor(err), err.Error())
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
	view := buildDetailView(app, doc, idStr, doc.DocumentNumber, formatDate(doc.IssuedDate), doc.Content, "")
	renderComponent(w, r, http.StatusOK, fragments.DetailForm(view))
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
		Sidebar: detailSidebar(app, doc),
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
	if err := deleteDocument(r.Context(), pool, id); err != nil {
		if !errors.As(err, &NotFoundError{}) {
			serverError(w, err)
			return
		}
	}
	http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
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
	doc, err := getDocument(r.Context(), pool, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.Error(w, "document not found", http.StatusNotFound)
			return
		}
		serverError(w, err)
		return
	}
	prefs, err := loadPreferences(r.Context(), pool)
	if err != nil {
		serverError(w, err)
		return
	}
	tmplVal := prefs.HTMLTemplate
	if strings.TrimSpace(tmplVal) == "" {
		tmplVal = DefaultHTMLTemplateForApp(app)
	}
	rendered, err := RenderDocumentHTML(doc, tmplVal)
	if err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.URL.Query().Get("inline") != "1" {
		filename := sanitizeFilename(doc.DocumentNumber, "html")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	}
	_, _ = io.WriteString(w, rendered)
}

func preferencesForm(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	tmplVal := prefs.HTMLTemplate
	if strings.TrimSpace(tmplVal) == "" {
		tmplVal = DefaultHTMLTemplateForApp(app)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Document Preferences",
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Preferences"}},
		Sidebar: documentsSidebar(app, false, true),
		Main: fragments.PreferencesForm(fragments.PreferencesView{
			Action:               routePath(app, namePrefsPost),
			Saved:                r.URL.Query().Get("saved") == "1",
			DocumentNumberFormat: prefs.DocumentNumberFormat,
			HTMLTemplate:         tmplVal,
		}),
	})
}

func preferencesSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := requestValues(r)
	numFmt := strings.TrimSpace(vals.Get("document_number_format"))
	htmlTemplate := vals.Get("html_template")
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := savePreferences(r.Context(), pool, Preferences{
		DocumentNumberFormat: numFmt,
		HTMLTemplate:         htmlTemplate,
	}); err != nil {
		renderPage(app, w, r, statusFor(err), fragments.Page{
			Title:   "Document Preferences",
			Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Preferences"}},
			Sidebar: documentsSidebar(app, false, true),
			Main: fragments.PreferencesForm(fragments.PreferencesView{
				Action:               routePath(app, namePrefsPost),
				Error:                err.Error(),
				DocumentNumberFormat: numFmt,
				HTMLTemplate:         htmlTemplate,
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
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "Documents",
				Items: []fragments.SidebarItem{
					{Title: "All Documents", Href: routePath(app, nameList), Active: listActive},
					{Title: "Preferences", Href: routePath(app, namePrefsGet), Active: prefsActive},
				},
			},
		},
	})
}

func detailSidebar(app *core.App, doc Document) templ.Component {
	idStr := itoa64(doc.ID)
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: doc.DocumentNumber,
				Items: []fragments.SidebarItem{
					{Title: "Detail", Href: routePath(app, nameDetail, idStr), Active: true},
				},
			},
			{
				Title: "Documents",
				Items: []fragments.SidebarItem{
					{Title: "All Documents", Href: routePath(app, nameList)},
					{Title: "Preferences", Href: routePath(app, namePrefsGet)},
				},
			},
		},
	})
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

package lib

import (
	"errors"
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
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/todo/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const defaultPageSize = 12

var pageColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "id", Label: "ID", Default: true},
	{Key: "title", Label: "Title", Default: true},
	{Key: "created_at", Label: "Created"},
	{Key: "updated_at", Label: "Updated"},
}

func listPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	model, err := pageModel(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sort := strings.TrimSpace(vals.Get("sort"))
	pageNum := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), pageColumnSpecs)
	rows, total, err := listPages(r.Context(), pool, model, actor.UserID, q, sort, pageNum, pageSize, colEnabled)
	var searchErr string
	if err != nil {
		var valErr ValidationError
		if errors.As(err, &valErr) {
			searchErr = valErr.Message
			rows = nil
			total = 0
		} else {
			log.Printf("todo: list pages: %v", err)
			serverError(w, err)
			return
		}
	}
	view := buildListView(app, usersLib.Location(app, r.Context()), model, rows, total, q, sort, pageNum, pageSize, searchErr, colOpts, colEnabled, colEncoded)
	page := fragments.Page{
		Title:   "ToDo",
		Crumbs:  []fragments.Crumb{{Label: "ToDo"}},
		Sidebar: listSidebar(app, true),
		Main:    fragments.ListPage(view),
	}
	renderPage(app, w, r, http.StatusOK, page)
}

func buildListView(app *core.App, loc *time.Location, model interface{ LuceneSchema() (string, error) }, rows []Page, total int64, q, sort string, page, pageSize int, searchErr string, colOpts []webcomponents.ColumnOption, colEnabled map[string]bool, colEncoded string) fragments.ListView {
	basePath := routePath(app, nameList)
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	rowViews := make([]fragments.PageRow, 0, len(rows))
	for _, row := range rows {
		rowViews = append(rowViews, fragments.PageRow{
			IDText:     itoa64(row.ID),
			Title:      row.Title,
			Created:    formatTime(row.CreatedAt, loc),
			Updated:    formatTime(row.UpdatedAt, loc),
			Href:       routePath(app, nameDetail, itoa64(row.ID)),
			EditHref:   routePath(app, nameEdit, itoa64(row.ID)),
			DeleteHref: routePath(app, nameDelete, itoa64(row.ID)),
		})
	}
	schema := ""
	if s, err := model.LuceneSchema(); err == nil {
		schema = s
	}
	return fragments.ListView{
		Action:      basePath,
		CreateHref:  routePath(app, nameCreate),
		Query:       q,
		Schema:      schema,
		Sort:        sort,
		IDHref:      pageURL(basePath, q, toggleSort(sort, "ID"), 1, colEncoded, pageSize),
		TitleHref:   pageURL(basePath, q, toggleSort(sort, "Title"), 1, colEncoded, pageSize),
		CreatedHref: pageURL(basePath, q, toggleSort(sort, "Created"), 1, colEncoded, pageSize),
		UpdatedHref: pageURL(basePath, q, toggleSort(sort, "Updated"), 1, colEncoded, pageSize),
		Error:       searchErr,
		Columns:     colOpts,
		Enabled:     colEnabled,
		Rows:        rowViews,
		Page:        page,
		Pages:       pages,
		PageSize:    pageSize,
		PrevHref:    prevPageURL(basePath, q, sort, page, colEncoded, pageSize),
		NextHref:    nextPageURL(basePath, q, sort, page, pages, colEncoded, pageSize),
	}
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	page := fragments.Page{
		Title:   "New page",
		Crumbs:  []fragments.Crumb{{Label: "ToDo", Href: routePath(app, nameList)}, {Label: "New"}},
		Sidebar: listSidebar(app, false),
		Main: fragments.PageForm(fragments.FormView{
			Title:  "New page",
			Action: routePath(app, nameCreateSubmit),
			Cancel: routePath(app, nameList),
			Submit: "Create",
		}),
		Modal: true,
	}
	renderPage(app, w, r, http.StatusOK, page)
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	title := strings.TrimSpace(requestValues(r).Get("title"))
	if title == "" {
		renderFormError(app, w, r, fragments.FormView{
			Title:      "New page",
			Action:     routePath(app, nameCreateSubmit),
			Cancel:     routePath(app, nameList),
			Submit:     "Create",
			Error:      "Title is required.",
			TitleValue: title,
		}, []fragments.Crumb{{Label: "ToDo", Href: routePath(app, nameList)}, {Label: "New"}})
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		log.Printf("todo: create page: %v", err)
		renderFormError(app, w, r, formWithError("New page", routePath(app, nameCreateSubmit), routePath(app, nameList), "Create", title, "", err.Error()), newCrumbs())
		return
	}
	created, err := createPage(r.Context(), pool, actor.UserID, title)
	if err != nil {
		log.Printf("todo: create page: %v", err)
		renderFormError(app, w, r, formWithError("New page", routePath(app, nameCreateSubmit), routePath(app, nameList), "Create", title, "", err.Error()), newCrumbs())
		return
	}
	http.Redirect(w, r, routePath(app, nameDetail, itoa64(created.ID)), http.StatusSeeOther)
}

func detailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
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
	page, err := FindVisiblePage(r.Context(), pool, actor.UserID, id)
	if err != nil {
		log.Printf("todo: find page: %v", err)
		serverError(w, err)
		return
	}
	if page == nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	wsURL, err := httplib.Path(app, routeOwner, nameWS, itoa64(page.ID))
	if err != nil {
		serverError(w, err)
		return
	}
	view := fragments.DetailView{
		Title:    page.Title,
		EditHref: routePath(app, nameEdit, itoa64(page.ID)),
		UserID:   itoa64(actor.UserID),
		PageID:   itoa64(page.ID),
		WSURL:    wsURL,
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   page.Title,
		Crumbs:  detailCrumbs(app, page.Title),
		Sidebar: detailSidebar(app, page),
		Main:    fragments.DetailPage(view),
	})
}

func editForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	page, _, ok := ownedPageOrRedirect(app, w, r)
	if !ok || page == nil {
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Edit page",
		Crumbs:  detailCrumbs(app, page.Title),
		Sidebar: detailSidebar(app, page),
		Main: fragments.PageForm(fragments.FormView{
			Title:      "Edit page",
			Action:     routePath(app, nameEditSubmit, itoa64(page.ID)),
			Cancel:     routePath(app, nameDetail, itoa64(page.ID)),
			Submit:     "Save",
			TitleValue: page.Title,
			DeleteHref: routePath(app, nameDelete, itoa64(page.ID)),
		}),
		Modal: true,
	})
}

func editSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	rawTitle := requestValues(r).Get("title")
	title := strings.TrimSpace(rawTitle)
	form := fragments.FormView{
		Title:      "Edit page",
		Action:     routePath(app, nameEditSubmit, itoa64(id)),
		Cancel:     routePath(app, nameDetail, itoa64(id)),
		Submit:     "Save",
		TitleValue: rawTitle,
		DeleteHref: routePath(app, nameDelete, itoa64(id)),
	}
	if title == "" {
		form.Error = "Title is required."
		renderFormError(app, w, r, form, []fragments.Crumb{{Label: "ToDo", Href: routePath(app, nameList)}, {Label: "Edit"}})
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		log.Printf("todo: edit page: %v", err)
		form.Error = err.Error()
		renderFormError(app, w, r, form, detailCrumbs(app, title))
		return
	}
	existing, err := FindVisiblePage(r.Context(), pool, actor.UserID, id)
	if err != nil {
		log.Printf("todo: edit page: %v", err)
		form.Error = err.Error()
		renderFormError(app, w, r, form, detailCrumbs(app, title))
		return
	}
	if existing == nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	if err := updatePageTitle(r.Context(), pool, actor.UserID, id, title); err != nil {
		log.Printf("todo: edit page: %v", err)
		form.Error = err.Error()
		renderFormError(app, w, r, form, detailCrumbs(app, title))
		return
	}
	http.Redirect(w, r, routePath(app, nameDetail, itoa64(id)), http.StatusSeeOther)
}

func deleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	page, _, ok := ownedPageOrRedirect(app, w, r)
	if !ok || page == nil {
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Delete page",
		Crumbs:  detailCrumbs(app, page.Title),
		Sidebar: detailSidebar(app, page),
		Main: fragments.DeleteConfirm(fragments.DeleteView{
			Title:   "Delete page",
			Action:  routePath(app, nameDeleteSubmit, itoa64(page.ID)),
			Cancel:  routePath(app, nameDetail, itoa64(page.ID)),
			Message: "This deletes the page and every to-do on it.",
		}),
		Modal: true,
	})
}

func deleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		log.Printf("todo: delete page: %v", err)
		serverError(w, err)
		return
	}
	existing, err := FindVisiblePage(r.Context(), pool, actor.UserID, id)
	if err != nil {
		log.Printf("todo: delete page: %v", err)
		serverError(w, err)
		return
	}
	if existing == nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	if err := deletePage(r.Context(), pool, actor.UserID, id); err != nil {
		log.Printf("todo: delete page: %v", err)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:   "Delete page",
			Crumbs:  detailCrumbs(app, existing.Title),
			Sidebar: detailSidebar(app, existing),
			Main: fragments.DeleteConfirm(fragments.DeleteView{
				Title:   "Delete page",
				Action:  routePath(app, nameDeleteSubmit, itoa64(id)),
				Cancel:  routePath(app, nameDetail, itoa64(id)),
				Message: "This deletes the page and every to-do on it.",
				Error:   err.Error(),
			}),
			Modal: true,
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
}

func ownedPageOrRedirect(app *core.App, w http.ResponseWriter, r *http.Request) (*Page, int64, bool) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return nil, 0, false
	}
	id, err := pathID(r)
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return nil, 0, false
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return nil, 0, false
	}
	page, err := FindVisiblePage(r.Context(), pool, actor.UserID, id)
	if err != nil {
		log.Printf("todo: find page: %v", err)
		serverError(w, err)
		return nil, 0, false
	}
	if page == nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return nil, actor.UserID, false
	}
	return page, actor.UserID, true
}

func renderFormError(app *core.App, w http.ResponseWriter, r *http.Request, form fragments.FormView, crumbs []fragments.Crumb) {
	renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
		Title:   form.Title,
		Crumbs:  crumbs,
		Sidebar: listSidebar(app, false),
		Main:    fragments.PageForm(form),
		Modal:   true,
	})
}

func formWithError(title, action, cancel, submit, value, deleteHref, message string) fragments.FormView {
	return fragments.FormView{
		Title: title, Action: action, Cancel: cancel, Submit: submit,
		TitleValue: value, DeleteHref: deleteHref, Error: message,
	}
}

func newCrumbs() []fragments.Crumb {
	return []fragments.Crumb{{Label: "ToDo"}, {Label: "New"}}
}

func detailCrumbs(app *core.App, title string) []fragments.Crumb {
	return []fragments.Crumb{{Label: "ToDo", Href: routePath(app, nameList)}, {Label: title}}
}

func listSidebar(app *core.App, active bool) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{{
			Title: "ToDo",
			Items: []fragments.SidebarItem{{
				Title: "Pages", Href: routePath(app, nameList), Active: active,
			}},
		}},
	})
}

func detailSidebar(app *core.App, page *Page) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: page.Title,
				Items: []fragments.SidebarItem{{
					Title: "Checklist", Href: routePath(app, nameDetail, itoa64(page.ID)), Active: true,
				}},
			},
			{
				Title: "ToDo",
				Items: []fragments.SidebarItem{{
					Title: "Pages", Href: routePath(app, nameList),
				}},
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

func formatTime(t *time.Time, loc *time.Location) string {
	if t == nil {
		return ""
	}
	if loc == nil {
		loc = time.UTC
	}
	return t.In(loc).Format("2006-01-02 15:04")
}

// requestValues extracts form/query parameters for the request. For RFC 10008 QUERY
// requests it reads the bounded body first and falls back to URL query parameters only
// for keys absent from the body.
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

// queryBodyValues parses up to 10 MiB of multipart/form-data or URL-encoded QUERY request body.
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

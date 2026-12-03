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

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	"github.com/lariv-in/lariv/plugins/transacting_party/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const defaultPageSize = 12

// pageSizeChoices are the sizes lariv-table offers in its page-size control.
var pageSizeChoices = []int{12, 25, 50, 100}

type deps struct {
	app   *core.App
	pool  *pgxpool.Pool
	model *pgdb.Model
	actor usersLib.Actor
}

func loadDeps(app *core.App, w http.ResponseWriter, r *http.Request) (deps, bool) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return deps{}, false
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return deps{}, false
	}
	model, err := Model(app)
	if err != nil {
		serverError(w, err)
		return deps{}, false
	}
	return deps{app: app, pool: pool, model: model, actor: actor}, true
}

func (d deps) page(title string, crumbs []fragments.Crumb, sidebar templ.Component, main templ.Component, modal bool) fragments.Page {
	return fragments.Page{
		Title:   title,
		Crumbs:  crumbs,
		Sidebar: sidebar,
		Main:    main,
		Modal:   modal,
	}
}

func (d deps) fail(w http.ResponseWriter, r *http.Request, err error) {
	status := statusFor(err)
	if status == http.StatusInternalServerError {
		log.Printf("transacting_party: %s %s: %v", r.Method, r.URL.Path, err)
	}
	crumbs := []fragments.Crumb{{Label: "Transacting parties", Href: routePath(d.app, nameSelect)}}
	page := d.page("Transacting parties", crumbs, d.pickerSidebar(), fragments.ErrorPage("Could not complete that", err.Error()), false)
	renderPage(d.app, w, r, status, page)
}

func (d deps) pickerSidebar() templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "Transacting parties",
				Items: []fragments.SidebarItem{
					{Title: "Select transacting party", Href: routePath(d.app, nameSelect), Active: true},
				},
			},
		},
	})
}

var transactingPartyColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "kind", Label: "Kind"},
}

func selectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	vals := requestValues(r)
	forID := strings.TrimSpace(vals.Get("for"))
	if forID == "" {
		forID = strings.TrimSpace(vals.Get("target_input"))
	}
	multi := vals.Get("multi") == "1"
	q := strings.TrimSpace(vals.Get("q"))
	sort := strings.TrimSpace(vals.Get("sort"))
	page := parsePositiveInt(vals.Get("page"), 1)
	pageSize := ParsePageSize(vals.Get("page_size"))
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), transactingPartyColumnSpecs)

	rows, total, err := listTransactingParties(app, r.Context(), d.pool, d.model, q, sort, page, pageSize)
	var searchErr string
	if err != nil {
		if valErr, ok := errors.AsType[ValidationError](err); ok {
			searchErr = valErr.Message
		} else {
			d.fail(w, r, err)
			return
		}
	}

	basePath := routePath(d.app, nameSelect)
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	rowViews := make([]fragments.TransactingPartyRow, 0, len(rows))
	for _, c := range rows {
		rowViews = append(rowViews, fragments.TransactingPartyRow{
			IDText: itoa64(c.ID),
			Name:   c.Name,
			Kind:   c.Kind,
			Href:   c.Href,
		})
	}
	schema := ""
	if s, err := d.model.LuceneSchema(); err == nil {
		schema = s
	}
	createHref := routePath(d.app, nameCreate)
	if forID != "" {
		createHref += "?for=" + url.QueryEscape(forID)
	}
	view := fragments.PickerView{
		Action:     basePath,
		CreateHref: createHref,
		ForID:      forID,
		Multi:      multi,
		Query:      q,
		Schema:     schema,
		Sort:       sort,
		Error:      searchErr,
		Columns:    colOpts,
		Enabled:    colEnabled,
		Rows:       rowViews,
		Page:       page,
		PageSize:   pageSize,
		Pages:      pages,
		PrevHref:   pickerPageURL(basePath, forID, multi, q, sort, page-1, pageSize, colEncoded, page > 1),
		NextHref:   pickerPageURL(basePath, forID, multi, q, sort, page+1, pageSize, colEncoded, page < pages),
	}
	crumbs := []fragments.Crumb{{Label: "Select transacting party"}}
	p := d.page("Select transacting party", crumbs, d.pickerSidebar(), fragments.PickerPage(view), true)
	renderPage(app, w, r, http.StatusOK, p)
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	d := deps{app: app, actor: actor}
	v := fragments.FormView{
		Title:             "Create transacting party",
		Action:            webcomponents.WithFor(routePath(app, nameCreate), r),
		Cancel:            routePath(app, nameSelect),
		Submit:            "Create transacting party",
		CompanyPickerHref: companyPickerHref(app),
		ContactPickerHref: contactPickerHref(app),
	}
	crumbs := []fragments.Crumb{{Label: "Select transacting party", Href: routePath(app, nameSelect)}, {Label: "New"}}
	p := d.page("Create transacting party", crumbs, d.pickerSidebar(), fragments.TransactingPartyForm(v), true)
	renderPage(app, w, r, http.StatusOK, p)
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	d := deps{app: app, actor: actor}
	vals := requestValues(r)
	companyID := parseOptionalID(vals.Get("company_id"))
	individualID := parseOptionalID(vals.Get("individual_id"))

	var createdID int64
	var formErr error
	if _, _, _, err := validatePartyChoice(companyID, individualID); err != nil {
		formErr = err
	} else if companyID > 0 {
		formErr = verifyCompanyExists(app, r.Context(), companyID)
	} else {
		formErr = verifyContactExists(app, r.Context(), individualID)
	}

	if formErr == nil {
		pool, err := poolFromBus(app)
		if err != nil {
			serverError(w, err)
			return
		}
		d.pool = pool
		createdID, formErr = createForParty(r.Context(), d.pool, companyID, individualID)
	}

	if formErr != nil {
		status := statusFor(formErr)
		if status == http.StatusInternalServerError {
			log.Printf("transacting_party: createSubmit: %v", formErr)
		} else {
			status = http.StatusUnprocessableEntity
		}
		v := formViewFromIDs(app, r, companyID, individualID, formErr.Error())
		crumbs := []fragments.Crumb{{Label: "Select transacting party", Href: routePath(app, nameSelect)}, {Label: "New"}}
		p := d.page("Create transacting party", crumbs, d.pickerSidebar(), fragments.TransactingPartyForm(v), false)
		renderPage(app, w, r, status, p)
		return
	}

	var c TransactingParty
	if companyID > 0 {
		c.CompanyID = &companyID
	} else {
		c.IsIndividual = true
		c.IndividualID = &individualID
	}
	target := transactingPartyDetailHref(app, c)
	if target == "" {
		target = routePath(app, nameSelect)
	}
	display := ""
	if companyID > 0 {
		display = companyDisplayLabel(app, r.Context(), companyID)
	} else if individualID > 0 {
		display = contactDisplayLabel(app, r.Context(), individualID)
	}
	webcomponents.FinishFkeyOrRedirect(w, r, itoa64(createdID), display, target, nil)
}

func formViewFromIDs(app *core.App, r *http.Request, companyID, individualID int64, errMsg string) fragments.FormView {
	var companyIDText, companyDisplay string
	if companyID > 0 {
		companyIDText = itoa64(companyID)
		companyDisplay = companyDisplayLabel(app, r.Context(), companyID)
	}
	var individualIDText, individualDisplay string
	if individualID > 0 {
		individualIDText = itoa64(individualID)
		individualDisplay = contactDisplayLabel(app, r.Context(), individualID)
	}
	return fragments.FormView{
		Title:             "Create transacting party",
		Action:            webcomponents.WithFor(routePath(app, nameCreate), r),
		Cancel:            routePath(app, nameSelect),
		Submit:            "Create transacting party",
		Error:             errMsg,
		CompanyID:         companyIDText,
		CompanyDisplay:    companyDisplay,
		CompanyPickerHref: companyPickerHref(app),
		IndividualID:      individualIDText,
		IndividualDisplay: individualDisplay,
		ContactPickerHref: contactPickerHref(app),
	}
}

func companyPickerHref(app *core.App) string {
	p, err := httplib.Path(app, "companies", "select")
	if err != nil {
		return ""
	}
	return webcomponents.AppendQuery(p, "for", "company")
}

func contactPickerHref(app *core.App) string {
	p, err := httplib.Path(app, "contacts", "select")
	if err != nil {
		return ""
	}
	return webcomponents.AppendQuery(p, "for", "individual")
}

func parseOptionalID(raw string) int64 {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0
	}
	id, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

func parsePositiveInt(raw string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

// ParsePageSize keeps the requested size only when the table control can show it.
// Anything else uses the table's default, so the rows match the control.
func ParsePageSize(raw string) int {
	n := parsePositiveInt(raw, defaultPageSize)
	for _, allowed := range pageSizeChoices {
		if n == allowed {
			return n
		}
	}
	return defaultPageSize
}

func itoa64(n int64) string {
	return strconv.FormatInt(n, 10)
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

func pickerPageURL(basePath, forID string, multi bool, q, sort string, page, pageSize int, columns string, enabled bool) string {
	if !enabled {
		return ""
	}
	v := url.Values{}
	if forID != "" {
		v.Set("for", forID)
	}
	if multi {
		v.Set("multi", "1")
	}
	if q != "" {
		v.Set("q", q)
	}
	if sort != "" {
		v.Set("sort", sort)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	if pageSize > 0 && pageSize != defaultPageSize {
		v.Set("page_size", strconv.Itoa(pageSize))
	}
	if columns != "" {
		v.Set("columns", columns)
	}
	enc := v.Encode()
	if enc == "" {
		return basePath
	}
	return basePath + "?" + enc
}

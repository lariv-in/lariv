package lib

import (
	"context"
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
	"github.com/lariv-in/lariv/plugins/contacts/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const defaultPageSize = 12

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
		log.Printf("contacts: %s %s: %v", r.Method, r.URL.Path, err)
	}
	crumbs := []fragments.Crumb{{Label: "Contacts", Href: routePath(d.app, nameList)}}
	page := d.page("Contacts", crumbs, d.listSidebar(), fragments.ErrorPage("Could not complete that", err.Error()), false)
	renderPage(d.app, w, r, status, page)
}

func (d deps) listSidebar() templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "Contacts",
				Items: []fragments.SidebarItem{
					{Title: "Contacts", Href: routePath(d.app, nameList), Active: true},
				},
			},
		},
	})
}

func (d deps) detailSidebar(c Contact) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "Contact: " + c.Name,
				Items: []fragments.SidebarItem{
					{Title: "Contact Detail", Href: routePath(d.app, nameDetail, itoa64(c.ID)), Active: true},
				},
			},
			{
				Title: "Contacts",
				Items: []fragments.SidebarItem{
					{Title: "Contacts", Href: routePath(d.app, nameList)},
				},
			},
		},
	})
}

var contactColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "company", Label: "Company"},
	{Key: "email", Label: "Email"},
	{Key: "phone", Label: "Phone"},
	{Key: "is_primary", Label: "Primary"},
}

func listPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sort := strings.TrimSpace(vals.Get("sort"))
	page := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), contactColumnSpecs)

	rows, total, err := listContacts(r.Context(), d.pool, d.model, q, sort, page, pageSize, colEnabled)
	var searchErr string
	if err != nil {
		if valErr, ok := errors.AsType[ValidationError](err); ok {
			searchErr = valErr.Message
		} else {
			d.fail(w, r, err)
			return
		}
	}

	view := d.buildListView(rows, total, q, sort, page, pageSize, searchErr, colOpts, colEnabled, colEncoded)
	crumbs := []fragments.Crumb{{Label: "Contacts"}}
	p := d.page("Contacts", crumbs, d.listSidebar(), fragments.ListPage(view), false)
	renderPage(app, w, r, http.StatusOK, p)
}

func (d deps) buildListView(rows []ContactWithCompany, total int64, q, sort string, page, pageSize int, searchErr string, colOpts []webcomponents.ColumnOption, colEnabled map[string]bool, colEncoded string) fragments.ListView {
	basePath := routePath(d.app, nameList)
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	rowViews := make([]fragments.ContactRow, 0, len(rows))
	for _, c := range rows {
		row := contactRowView(d.app, c)
		row.EditHref = routePath(d.app, nameEdit, itoa64(c.ID))
		row.DeleteHref = routePath(d.app, nameDelete, itoa64(c.ID))
		rowViews = append(rowViews, row)
	}
	schema := ""
	if s, err := d.model.LuceneSchema(); err == nil {
		schema = s
	}
	return fragments.ListView{
		Action:      basePath,
		CreateHref:  routePath(d.app, nameCreate),
		Query:       q,
		Schema:      schema,
		Sort:        sort,
		NameHref:    pageURL(basePath, q, toggleSort(sort, "Name"), 1, colEncoded, pageSize),
		CompanyHref: pageURL(basePath, q, toggleSort(sort, "Company"), 1, colEncoded, pageSize),
		EmailHref:   pageURL(basePath, q, toggleSort(sort, "Email"), 1, colEncoded, pageSize),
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
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), contactColumnSpecs)

	rows, total, err := listContacts(r.Context(), d.pool, d.model, q, sort, page, pageSize, colEnabled)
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
	rowViews := make([]fragments.ContactRow, 0, len(rows))
	for _, c := range rows {
		rowViews = append(rowViews, contactRowView(d.app, c))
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
		Pages:      pages,
		PageSize:   pageSize,
		PrevHref:   pickerPageURL(basePath, forID, multi, q, sort, page-1, colEncoded, pageSize, page > 1),
		NextHref:   pickerPageURL(basePath, forID, multi, q, sort, page+1, colEncoded, pageSize, page < pages),
	}
	crumbs := []fragments.Crumb{{Label: "Contacts", Href: routePath(d.app, nameList)}, {Label: "Select"}}
	p := d.page("Select contact", crumbs, d.listSidebar(), fragments.PickerPage(view), true)
	renderPage(app, w, r, http.StatusOK, p)
}

func detailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	c, found, err := findContact(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}

	var companyName, companyHref string
	if c.CompanyID != nil && *c.CompanyID > 0 {
		companyName = companyDisplayLabel(app, r.Context(), *c.CompanyID)
		if p, err := httplib.Path(app, "companies", "detail", itoa64(*c.CompanyID)); err == nil {
			companyHref = p
		}
	}
	telHref, whatsappHref := PhoneLinks(derefPhoneTrim(c.Phone))
	email := derefTrim(c.Email)
	primaryLabel := "No"
	if c.IsPrimary {
		primaryLabel = "Yes"
	}

	view := fragments.DetailView{
		IDText:       itoa64(c.ID),
		Name:         c.Name,
		Company:      companyName,
		CompanyHref:  companyHref,
		Email:        email,
		Phone:        derefPhoneTrim(c.Phone),
		PrimaryLabel: primaryLabel,
		TelHref:      telHref,
		WhatsAppHref: whatsappHref,
		MailtoHref:   MailtoHref(email),
		EditHref:     routePath(d.app, nameEdit, itoa64(c.ID)),
	}
	crumbs := []fragments.Crumb{
		{Label: "Contacts", Href: routePath(d.app, nameList)},
		{Label: c.Name},
	}
	p := d.page(c.Name, crumbs, d.detailSidebar(c), fragments.DetailPage(view), false)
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
		Title:             "New contact",
		Action:            webcomponents.WithFor(routePath(app, nameCreate), r),
		Cancel:            routePath(app, nameList),
		Submit:            "Create contact",
		Name:              webcomponents.PrefilledName("", r),
		CompanyPickerHref: companyPickerHref(app),
	}
	crumbs := []fragments.Crumb{{Label: "Contacts", Href: routePath(app, nameList)}, {Label: "New"}}
	p := d.page("New contact", crumbs, d.listSidebar(), fragments.ContactForm(v), true)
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
	writeIn, formErr := parseContactForm(vals)
	var created Contact
	if formErr == nil {
		if err := verifyCompanyExists(app, r.Context(), writeIn.CompanyID); err != nil {
			formErr = err
		}
	}
	if formErr == nil {
		pool, err := poolFromBus(app)
		if err != nil {
			serverError(w, err)
			return
		}
		d.pool = pool
		created, err = createContact(r.Context(), d.pool, writeIn)
		if err != nil {
			formErr = err
		}
	}
	if formErr != nil {
		status := statusFor(formErr)
		if status == http.StatusInternalServerError {
			log.Printf("contacts: createSubmit: %v", formErr)
		} else {
			status = http.StatusUnprocessableEntity
		}
		v := formViewFromValues(app, r.Context(), "New contact", webcomponents.WithFor(routePath(app, nameCreate), r), routePath(app, nameList), "Create contact", "", vals, formErr.Error())
		crumbs := []fragments.Crumb{{Label: "Contacts", Href: routePath(app, nameList)}, {Label: "New"}}
		p := d.page("New contact", crumbs, d.listSidebar(), fragments.ContactForm(v), false)
		renderPage(app, w, r, status, p)
		return
	}
	var extra map[string]string
	if created.CompanyID != nil && *created.CompanyID > 0 {
		extra = map[string]string{
			"company_id":   itoa64(*created.CompanyID),
			"company_name": companyDisplayLabel(app, r.Context(), *created.CompanyID),
		}
	}
	webcomponents.FinishFkeyOrRedirect(w, r, itoa64(created.ID), created.Name, routePath(app, nameDetail, itoa64(created.ID)), extra)
}

func editForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	c, found, err := findContact(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}

	var companyIDText, companyDisplay string
	if c.CompanyID != nil && *c.CompanyID > 0 {
		companyIDText = itoa64(*c.CompanyID)
		companyDisplay = companyDisplayLabel(app, r.Context(), *c.CompanyID)
	}
	v := fragments.FormView{
		Title:             "Edit contact",
		Action:            routePath(app, nameEdit, itoa64(id)),
		DeleteHref:        routePath(app, nameDelete, itoa64(id)),
		Submit:            "Save",
		CompanyID:         companyIDText,
		CompanyDisplay:    companyDisplay,
		CompanyPickerHref: companyPickerHref(app),
		Name:              c.Name,
		Email:             derefTrim(c.Email),
		Phone:             derefPhoneTrim(c.Phone),
		IsPrimary:         c.IsPrimary,
	}
	crumbs := []fragments.Crumb{
		{Label: "Contacts", Href: routePath(app, nameList)},
		{Label: c.Name, Href: routePath(app, nameDetail, itoa64(id))},
		{Label: "Edit"},
	}
	p := d.page("Edit "+c.Name, crumbs, d.detailSidebar(c), fragments.ContactForm(v), true)
	renderPage(app, w, r, http.StatusOK, p)
}

func editSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	c, found, err := findContact(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}

	vals := requestValues(r)
	writeIn, formErr := parseContactForm(vals)
	if formErr == nil {
		formErr = verifyCompanyExists(app, r.Context(), writeIn.CompanyID)
	}
	if formErr == nil {
		_, formErr = updateContact(r.Context(), d.pool, id, writeIn)
	}
	if formErr != nil {
		status := statusFor(formErr)
		if status == http.StatusInternalServerError {
			log.Printf("contacts: editSubmit %d: %v", id, formErr)
		} else {
			status = http.StatusUnprocessableEntity
		}
		v := formViewFromValues(
			app,
			r.Context(),
			"Edit contact",
			routePath(app, nameEdit, itoa64(id)),
			routePath(app, nameDetail, itoa64(id)),
			"Save",
			routePath(app, nameDelete, itoa64(id)),
			vals,
			formErr.Error(),
		)
		crumbs := []fragments.Crumb{
			{Label: "Contacts", Href: routePath(app, nameList)},
			{Label: c.Name, Href: routePath(app, nameDetail, itoa64(id))},
			{Label: "Edit"},
		}
		p := d.page("Edit "+c.Name, crumbs, d.detailSidebar(c), fragments.ContactForm(v), false)
		renderPage(app, w, r, status, p)
		return
	}
	http.Redirect(w, r, routePath(app, nameDetail, itoa64(id)), http.StatusSeeOther)
}

func deleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	c, found, err := findContact(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}

	v := fragments.DeleteView{
		Title:   "Delete contact",
		Action:  routePath(app, nameDelete, itoa64(id)),
		Cancel:  routePath(app, nameDetail, itoa64(id)),
		Message: "Are you sure you want to delete this contact?",
	}
	crumbs := []fragments.Crumb{
		{Label: "Contacts", Href: routePath(app, nameList)},
		{Label: c.Name, Href: routePath(app, nameDetail, itoa64(id))},
		{Label: "Delete"},
	}
	p := d.page("Delete "+c.Name, crumbs, d.detailSidebar(c), fragments.DeleteConfirm(v), true)
	renderPage(app, w, r, http.StatusOK, p)
}

func deleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	c, found, err := findContact(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}

	if err := deleteContact(r.Context(), d.pool, id); err != nil {
		log.Printf("contacts: deleteSubmit %d: %v", id, err)
		v := fragments.DeleteView{
			Title:   "Delete contact",
			Action:  routePath(app, nameDelete, itoa64(id)),
			Cancel:  routePath(app, nameDetail, itoa64(id)),
			Message: "Are you sure you want to delete this contact?",
			Error:   err.Error(),
		}
		crumbs := []fragments.Crumb{
			{Label: "Contacts", Href: routePath(app, nameList)},
			{Label: c.Name, Href: routePath(app, nameDetail, itoa64(id))},
			{Label: "Delete"},
		}
		p := d.page("Delete "+c.Name, crumbs, d.detailSidebar(c), fragments.DeleteConfirm(v), false)
		renderPage(app, w, r, http.StatusUnprocessableEntity, p)
		return
	}
	http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
}

func companyPickerHref(app *core.App) string {
	p, err := httplib.Path(app, "companies", "select")
	if err != nil || p == "" {
		return ""
	}
	return p + "?for=company"
}

func parseContactForm(vals url.Values) (ContactWrite, error) {
	name, err := requireContactName(vals.Get("name"))
	if err != nil {
		return ContactWrite{}, err
	}
	var companyID *int64
	if raw := strings.TrimSpace(vals.Get("company_id")); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			return ContactWrite{}, ValidationError{Message: "invalid company selection"}
		}
		companyID = &parsed
	}
	isPrimaryRaw := strings.TrimSpace(vals.Get("is_primary"))
	isPrimary := isPrimaryRaw == "on" || isPrimaryRaw == "true" || isPrimaryRaw == "1"
	phone, err := parseOptionalPhone(vals.Get("phone"))
	if err != nil {
		return ContactWrite{}, ValidationError{Message: "enter a valid phone number"}
	}
	return ContactWrite{
		CompanyID: companyID,
		Name:      name,
		Email:     optString(vals.Get("email")),
		Phone:     phone,
		IsPrimary: isPrimary,
	}, nil
}

func formViewFromValues(app *core.App, ctx context.Context, title, action, cancel, submit, deleteHref string, vals url.Values, errMsg string) fragments.FormView {
	companyIDText := strings.TrimSpace(vals.Get("company_id"))
	var companyDisplay string
	if id, err := strconv.ParseInt(companyIDText, 10, 64); err == nil && id > 0 {
		companyDisplay = companyDisplayLabel(app, ctx, id)
	}
	isPrimaryRaw := strings.TrimSpace(vals.Get("is_primary"))
	return fragments.FormView{
		Title:             title,
		Action:            action,
		Cancel:            cancel,
		DeleteHref:        deleteHref,
		Submit:            submit,
		Error:             errMsg,
		CompanyID:         companyIDText,
		CompanyDisplay:    companyDisplay,
		CompanyPickerHref: companyPickerHref(app),
		Name:              strings.TrimSpace(vals.Get("name")),
		Email:             strings.TrimSpace(vals.Get("email")),
		Phone:             strings.TrimSpace(vals.Get("phone")),
		IsPrimary:         isPrimaryRaw == "on" || isPrimaryRaw == "true" || isPrimaryRaw == "1",
	}
}

func optString(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func parseOptionalPhone(raw string) (*pgdb.PhoneNumber, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	country := pgdb.DefaultPhoneCountry()
	if country == "" {
		country = "IN"
	}
	parsed, err := pgdb.ParsePhoneNumber(trimmed, country)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func derefPhoneTrim(p *pgdb.PhoneNumber) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(string(*p))
}

func contactRowView(app *core.App, c ContactWithCompany) fragments.ContactRow {
	primaryLabel := "No"
	if c.IsPrimary {
		primaryLabel = "Yes"
	}
	return fragments.ContactRow{
		IDText:       itoa64(c.ID),
		Name:         c.Name,
		Company:      c.CompanyName,
		Email:        derefTrim(c.Email),
		Phone:        derefPhoneTrim(c.Phone),
		PrimaryLabel: primaryLabel,
		Href:         routePath(app, nameDetail, itoa64(c.ID)),
	}
}

func pathID(r *http.Request, param string) (int64, error) {
	raw := strings.TrimSpace(r.PathValue(param))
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

// requestValues extracts parameters according to HTTP method.
// For QUERY requests it reads the body first and lets URL query parameters fill
// only keys absent from the body. For POST/PUT it prefers parsed PostForm.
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

// queryBodyValues parses up to 10 MiB of a QUERY request body as multipart/form-data
// or application/x-www-form-urlencoded.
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

func pickerPageURL(basePath, forID string, multi bool, q, sort string, page int, columns string, pageSize int, enabled bool) string {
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

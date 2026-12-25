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

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/addresses/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const defaultPageSize = 12
const maxPinCodeCSVBytes = 64 << 20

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
	model, err := AddressModel(app)
	if err != nil {
		serverError(w, err)
		return deps{}, false
	}
	return deps{
		app:   app,
		pool:  pool,
		model: model,
		actor: actor,
	}, true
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
		log.Printf("addresses: %s %s: %v", r.Method, r.URL.Path, err)
	}
	crumbs := []fragments.Crumb{{Label: "Addresses", Href: routePath(d.app, nameList)}}
	page := d.page("Addresses", crumbs, d.sidebar("addresses"), fragments.ErrorPage("Could not complete that", err.Error()), false)
	renderPage(d.app, w, r, status, page)
}

func (d deps) sidebar(active string) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "Addresses",
				Items: []fragments.SidebarItem{
					{Title: "Addresses", Href: routePath(d.app, nameList), Active: active == "addresses"},
					{Title: "Pin Codes", Href: routePath(d.app, namePinCodes), Active: active == "pin_codes"},
					{Title: "Preferences", Href: routePath(d.app, namePrefs), Active: active == "preferences"},
				},
			},
		},
	})
}

func (d deps) detailSidebar(a Address) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "Address: " + a.Label,
				Items: []fragments.SidebarItem{
					{Title: "Address Detail", Href: routePath(d.app, nameDetail, itoa64(a.ID)), Active: true},
				},
			},
			{
				Title: "Addresses",
				Items: []fragments.SidebarItem{
					{Title: "Addresses", Href: routePath(d.app, nameList)},
					{Title: "Pin Codes", Href: routePath(d.app, namePinCodes)},
					{Title: "Preferences", Href: routePath(d.app, namePrefs)},
				},
			},
		},
	})
}

var addressColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "label", Label: "Label"},
	{Key: "line_1", Label: "Address Line 1"},
	{Key: "city", Label: "City"},
	{Key: "pincode", Label: "Pin Code"},
	{Key: "district", Label: "District"},
	{Key: "state_name", Label: "State"},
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
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), addressColumnSpecs)

	rows, total, err := listAddresses(r.Context(), d.pool, d.model, q, sort, page, pageSize, colEnabled)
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
	crumbs := []fragments.Crumb{{Label: "Addresses"}}
	p := d.page("Addresses", crumbs, d.sidebar("addresses"), fragments.ListPage(view), false)
	renderPage(app, w, r, http.StatusOK, p)
}

func (d deps) buildListView(rows []Address, total int64, q, sort string, page, pageSize int, searchErr string, colOpts []webcomponents.ColumnOption, colEnabled map[string]bool, colEncoded string) fragments.ListView {
	basePath := routePath(d.app, nameList)
	pages := totalPages(total, pageSize)
	rowViews := make([]fragments.AddressRow, 0, len(rows))
	for _, a := range rows {
		rowViews = append(rowViews, fragments.AddressRow{
			IDText:     itoa64(a.ID),
			Label:      a.Label,
			Line1:      a.Line1,
			City:       a.City,
			PinCode:    a.PinCode,
			District:   a.District,
			StateName:  a.StateName,
			Href:       routePath(d.app, nameDetail, itoa64(a.ID)),
			EditHref:   routePath(d.app, nameEdit, itoa64(a.ID)),
			DeleteHref: routePath(d.app, nameDelete, itoa64(a.ID)),
		})
	}
	schema := ""
	if s, err := d.model.LuceneSchema(); err == nil {
		schema = s
	}
	view := fragments.ListView{
		Action:       basePath,
		CreateHref:   routePath(d.app, nameCreate),
		Query:        q,
		Schema:       schema,
		Sort:         sort,
		LabelHref:    buildListHref(basePath, q, nextSort(sort, "Label"), page, colEncoded, "", false, pageSize),
		CityHref:     buildListHref(basePath, q, nextSort(sort, "City"), page, colEncoded, "", false, pageSize),
		PinHref:      buildListHref(basePath, q, nextSort(sort, "Pin Code"), page, colEncoded, "", false, pageSize),
		DistrictHref: buildListHref(basePath, q, nextSort(sort, "District"), page, colEncoded, "", false, pageSize),
		StateHref:    buildListHref(basePath, q, nextSort(sort, "State"), page, colEncoded, "", false, pageSize),
		Error:        searchErr,
		Columns:      colOpts,
		Enabled:      colEnabled,
		Rows:         rowViews,
		Page:         page,
		Pages:        pages,
		PageSize:     pageSize,
	}
	if page > 1 {
		view.PrevHref = buildListHref(basePath, q, sort, page-1, colEncoded, "", false, pageSize)
	}
	if page < pages {
		view.NextHref = buildListHref(basePath, q, sort, page+1, colEncoded, "", false, pageSize)
	}
	return view
}

func selectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sort := strings.TrimSpace(vals.Get("sort"))
	page := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	forID := strings.TrimSpace(vals.Get("for"))
	multi := vals.Get("multi") == "1"
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), addressColumnSpecs)

	rows, total, err := listAddresses(r.Context(), d.pool, d.model, q, sort, page, pageSize, colEnabled)
	var searchErr string
	if err != nil {
		if valErr, ok := errors.AsType[ValidationError](err); ok {
			searchErr = valErr.Message
		} else {
			d.fail(w, r, err)
			return
		}
	}

	basePath := routePath(app, nameSelect)
	pages := totalPages(total, pageSize)
	rowViews := make([]fragments.AddressRow, 0, len(rows))
	for _, a := range rows {
		rowViews = append(rowViews, fragments.AddressRow{
			IDText:    itoa64(a.ID),
			Label:     a.Label,
			Line1:     a.Line1,
			City:      a.City,
			PinCode:   a.PinCode,
			District:  a.District,
			StateName: a.StateName,
		})
	}
	schema := ""
	if s, err := d.model.LuceneSchema(); err == nil {
		schema = s
	}
	view := fragments.PickerView{
		Action:       basePath,
		CreateHref:   webcomponents.AppendQuery(routePath(app, nameCreate), "for", webcomponents.SanitizeForID(forID)),
		ForID:        forID,
		Multi:        multi,
		Query:        q,
		Schema:       schema,
		Sort:         sort,
		LabelHref:    buildListHref(basePath, q, nextSort(sort, "Label"), page, colEncoded, forID, multi, pageSize),
		CityHref:     buildListHref(basePath, q, nextSort(sort, "City"), page, colEncoded, forID, multi, pageSize),
		PinHref:      buildListHref(basePath, q, nextSort(sort, "Pin Code"), page, colEncoded, forID, multi, pageSize),
		DistrictHref: buildListHref(basePath, q, nextSort(sort, "District"), page, colEncoded, forID, multi, pageSize),
		StateHref:    buildListHref(basePath, q, nextSort(sort, "State"), page, colEncoded, forID, multi, pageSize),
		Error:        searchErr,
		Columns:      colOpts,
		Enabled:      colEnabled,
		Rows:         rowViews,
		Page:         page,
		Pages:        pages,
		PageSize:     pageSize,
	}
	if page > 1 {
		view.PrevHref = buildListHref(basePath, q, sort, page-1, colEncoded, forID, multi, pageSize)
	}
	if page < pages {
		view.NextHref = buildListHref(basePath, q, sort, page+1, colEncoded, forID, multi, pageSize)
	}
	crumbs := []fragments.Crumb{
		{Label: "Addresses", Href: routePath(app, nameList)},
		{Label: "Select address"},
	}
	p := d.page("Select address", crumbs, d.sidebar("addresses"), fragments.PickerPage(view), true)
	renderPage(app, w, r, http.StatusOK, p)
}

func detailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	address, found, err := findAddress(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		d.fail(w, r, NotFoundError{Message: "address not found"})
		return
	}
	view := fragments.DetailView{
		IDText:    itoa64(address.ID),
		Label:     address.Label,
		Line1:     address.Line1,
		Line2:     address.Line2,
		Landmark:  address.Landmark,
		City:      address.City,
		PinCode:   address.PinCode,
		Office:    address.OfficeName,
		District:  address.District,
		StateName: address.StateName,
		EditHref:  routePath(app, nameEdit, itoa64(address.ID)),
	}
	crumbs := []fragments.Crumb{
		{Label: "Addresses", Href: routePath(app, nameList)},
		{Label: address.Label},
	}
	p := d.page(address.Label, crumbs, d.detailSidebar(address), fragments.DetailPage(view), false)
	renderPage(app, w, r, http.StatusOK, p)
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	d := deps{app: app, actor: actor}
	view := fragments.FormView{
		Title:         "New address",
		Action:        webcomponents.WithFor(routePath(app, nameCreateSubmit), r),
		Cancel:        routePath(app, nameList),
		Submit:        "Create address",
		Label:         webcomponents.PrefilledName("", r),
		PinCodePicker: pinCodePickerHref(app),
	}
	crumbs := []fragments.Crumb{
		{Label: "Addresses", Href: routePath(app, nameList)},
		{Label: "New address"},
	}
	p := d.page("New address", crumbs, d.sidebar("addresses"), fragments.AddressForm(view), true)
	renderPage(app, w, r, http.StatusOK, p)
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	vals := requestValues(r)
	write := formToWrite(vals)
	created, err := createAddress(r.Context(), d.pool, write)
	if err != nil {
		status := statusFor(err)
		if status == http.StatusInternalServerError {
			d.fail(w, r, err)
			return
		}
		view := fragments.FormView{
			Title:          "New address",
			Action:         webcomponents.WithFor(routePath(app, nameCreateSubmit), r),
			Cancel:         routePath(app, nameList),
			Submit:         "Create address",
			Error:          err.Error(),
			Label:          write.Label,
			Line1:          write.Line1,
			Line2:          write.Line2,
			Landmark:       write.Landmark,
			City:           write.City,
			PinCode:        normalizePinCode(write.PinCode),
			PinCodeDisplay: pinCodeLabelByCode(r.Context(), d.pool, write.PinCode),
			PinCodePicker:  pinCodePickerHref(app),
		}
		crumbs := []fragments.Crumb{
			{Label: "Addresses", Href: routePath(app, nameList)},
			{Label: "New address"},
		}
		p := d.page("New address", crumbs, d.sidebar("addresses"), fragments.AddressForm(view), false)
		renderPage(app, w, r, status, p)
		return
	}
	webcomponents.FinishFkeyOrRedirect(w, r, itoa64(created.ID), created.Label, routePath(app, nameDetail, itoa64(created.ID)), nil)
}

func editForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	address, found, err := findAddress(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		d.fail(w, r, NotFoundError{Message: "address not found"})
		return
	}
	idStr := itoa64(address.ID)
	view := fragments.FormView{
		Title:          "Edit address",
		Action:         routePath(app, nameEditSubmit, idStr),
		DeleteHref:     routePath(app, nameDelete, idStr),
		Submit:         "Save",
		Label:          address.Label,
		Line1:          address.Line1,
		Line2:          address.Line2,
		Landmark:       address.Landmark,
		City:           address.City,
		PinCode:        address.PinCode,
		PinCodeDisplay: pinCodeLabel(address.PinCode, address.District, address.StateName),
		PinCodePicker:  pinCodePickerHref(app),
	}
	crumbs := []fragments.Crumb{
		{Label: "Addresses", Href: routePath(app, nameList)},
		{Label: address.Label, Href: routePath(app, nameDetail, idStr)},
		{Label: "Edit"},
	}
	p := d.page("Edit "+address.Label, crumbs, d.detailSidebar(address), fragments.AddressForm(view), true)
	renderPage(app, w, r, http.StatusOK, p)
}

func editSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	existing, found, err := findAddress(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		d.fail(w, r, NotFoundError{Message: "address not found"})
		return
	}
	vals := requestValues(r)
	write := formToWrite(vals)
	updated, err := updateAddress(r.Context(), d.pool, id, write)
	if err != nil {
		status := statusFor(err)
		if status == http.StatusInternalServerError {
			d.fail(w, r, err)
			return
		}
		idStr := itoa64(id)
		view := fragments.FormView{
			Title:          "Edit address",
			Action:         routePath(app, nameEditSubmit, idStr),
			DeleteHref:     routePath(app, nameDelete, idStr),
			Submit:         "Save",
			Error:          err.Error(),
			Label:          write.Label,
			Line1:          write.Line1,
			Line2:          write.Line2,
			Landmark:       write.Landmark,
			City:           write.City,
			PinCode:        normalizePinCode(write.PinCode),
			PinCodeDisplay: pinCodeLabelByCode(r.Context(), d.pool, write.PinCode),
			PinCodePicker:  pinCodePickerHref(app),
		}
		crumbs := []fragments.Crumb{
			{Label: "Addresses", Href: routePath(app, nameList)},
			{Label: existing.Label, Href: routePath(app, nameDetail, idStr)},
			{Label: "Edit"},
		}
		p := d.page("Edit "+existing.Label, crumbs, d.detailSidebar(existing), fragments.AddressForm(view), false)
		renderPage(app, w, r, status, p)
		return
	}
	http.Redirect(w, r, routePath(app, nameDetail, itoa64(updated.ID)), http.StatusSeeOther)
}

func deleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	address, found, err := findAddress(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		d.fail(w, r, NotFoundError{Message: "address not found"})
		return
	}
	idStr := itoa64(address.ID)
	view := fragments.DeleteView{
		Title:   "Confirm Deletion",
		Action:  routePath(app, nameDeleteSubmit, idStr),
		Cancel:  routePath(app, nameDetail, idStr),
		Message: "Are you sure you want to delete this address?",
	}
	crumbs := []fragments.Crumb{
		{Label: "Addresses", Href: routePath(app, nameList)},
		{Label: address.Label, Href: routePath(app, nameDetail, idStr)},
		{Label: "Delete"},
	}
	p := d.page("Delete "+address.Label, crumbs, d.detailSidebar(address), fragments.DeleteConfirm(view), true)
	renderPage(app, w, r, http.StatusOK, p)
}

func deleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := deleteAddress(r.Context(), d.pool, id); err != nil {
		status := statusFor(err)
		if status == http.StatusInternalServerError {
			d.fail(w, r, err)
			return
		}
		idStr := itoa64(id)
		view := fragments.DeleteView{
			Title:   "Confirm Deletion",
			Action:  routePath(app, nameDeleteSubmit, idStr),
			Cancel:  routePath(app, nameDetail, idStr),
			Message: "Are you sure you want to delete this address?",
			Error:   err.Error(),
		}
		crumbs := []fragments.Crumb{
			{Label: "Addresses", Href: routePath(app, nameList)},
			{Label: "Delete"},
		}
		p := d.page("Delete address", crumbs, d.sidebar("addresses"), fragments.DeleteConfirm(view), false)
		renderPage(app, w, r, status, p)
		return
	}
	http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
}

func preferencesForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	count, err := countPinCodes(r.Context(), d.pool)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view := fragments.PreferencesView{
		Action:       routePath(app, namePrefsSubmit),
		PinCodeCount: strconv.FormatInt(count, 10),
	}
	crumbs := []fragments.Crumb{
		{Label: "Addresses", Href: routePath(app, nameList)},
		{Label: "Preferences"},
	}
	p := d.page("Addresses Preferences", crumbs, d.sidebar("preferences"), fragments.PreferencesForm(view), false)
	renderPage(app, w, r, http.StatusOK, p)
}

func preferencesSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	renderResult := func(status int, errMsg, successMsg string) {
		count, _ := countPinCodes(r.Context(), d.pool)
		view := fragments.PreferencesView{
			Action:       routePath(app, namePrefsSubmit),
			PinCodeCount: strconv.FormatInt(count, 10),
			Error:        errMsg,
			Success:      successMsg,
		}
		crumbs := []fragments.Crumb{
			{Label: "Addresses", Href: routePath(app, nameList)},
			{Label: "Preferences"},
		}
		p := d.page("Addresses Preferences", crumbs, d.sidebar("preferences"), fragments.PreferencesForm(view), false)
		renderPage(app, w, r, status, p)
	}

	if err := r.ParseMultipartForm(maxPinCodeCSVBytes); err != nil {
		renderResult(http.StatusUnprocessableEntity, "could not read upload form: "+err.Error(), "")
		return
	}
	file, header, err := r.FormFile("pin_codes_csv")
	if err != nil {
		renderResult(http.StatusUnprocessableEntity, "please select a CSV file to upload", "")
		return
	}
	defer file.Close()
	if header != nil && header.Size > maxPinCodeCSVBytes {
		renderResult(http.StatusUnprocessableEntity, "CSV file exceeds 64 MB limit", "")
		return
	}

	result, err := importPinCodesCSV(r.Context(), d.pool, io.LimitReader(file, maxPinCodeCSVBytes+1))
	if err != nil {
		status := statusFor(err)
		if status == http.StatusInternalServerError {
			d.fail(w, r, err)
			return
		}
		renderResult(status, err.Error(), "")
		return
	}

	msg := fmt.Sprintf("Imported %d unique pin codes from %d CSV rows.", result.ImportedCount, result.TotalRows)
	if result.SkippedRows > 0 {
		msg = fmt.Sprintf("Imported %d unique pin codes from %d CSV rows (%d skipped).", result.ImportedCount, result.TotalRows, result.SkippedRows)
	}
	renderResult(http.StatusOK, "", msg)
}

func formToWrite(vals url.Values) AddressWrite {
	return AddressWrite{
		Label:    vals.Get("label"),
		Line1:    vals.Get("line_1"),
		Line2:    vals.Get("line_2"),
		Landmark: vals.Get("landmark"),
		City:     vals.Get("city"),
		PinCode:  vals.Get("pincode"),
	}
}

// pinCodePickerHref is the pin-code picker URL wired to the form's foreign-key input.
func pinCodePickerHref(app *core.App) string {
	return webcomponents.AppendQuery(routePath(app, namePinCodeSelect), "for", "address_pincode")
}

// requestValues extracts parameters according to HTTP method.
func requestValues(r *http.Request) url.Values {
	if r.Method == httplib.MethodQuery && r.Body != nil {
		vals := url.Values{}
		for k, vs := range r.URL.Query() {
			vals[k] = append([]string(nil), vs...)
		}
		if body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)); err == nil && len(body) > 0 {
			mediaType, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if mediaType == "multipart/form-data" && params["boundary"] != "" {
				mr := multipart.NewReader(strings.NewReader(string(body)), params["boundary"])
				for {
					part, err := mr.NextPart()
					if err != nil {
						break
					}
					if name := part.FormName(); name != "" {
						data, _ := io.ReadAll(part)
						vals.Set(name, string(data))
					}
					_ = part.Close()
				}
			} else if parsed, err := url.ParseQuery(string(body)); err == nil {
				for k, vs := range parsed {
					vals[k] = append([]string(nil), vs...)
				}
			}
		}
		return vals
	}
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			_ = r.ParseMultipartForm(1 << 20)
		} else {
			_ = r.ParseForm()
		}
		return r.Form
	}
	return r.URL.Query()
}

func buildListHref(base, q, sort string, page int, columns, forID string, multi bool, pageSize int) string {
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
	if forID != "" {
		v.Set("for", forID)
	}
	if multi {
		v.Set("multi", "1")
	}
	if pageSize != defaultPageSize {
		v.Set("page_size", strconv.Itoa(pageSize))
	}
	if len(v) == 0 {
		return base
	}
	return base + "?" + v.Encode()
}

func nextSort(current, key string) string {
	if strings.EqualFold(current, key) {
		return "-" + key
	}
	return key
}

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, ValidationError{Message: "invalid address id"}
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

func totalPages(total int64, pageSize int) int {
	pages := int((total + int64(pageSize) - 1) / int64(pageSize))
	if pages < 1 {
		return 1
	}
	return pages
}

func itoa64(n int64) string {
	return strconv.FormatInt(n, 10)
}

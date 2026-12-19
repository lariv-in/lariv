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
	"github.com/lariv-in/lariv/plugins/bank_accounts/lib/fragments"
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
	model, err := BankAccountModel(app)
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
		log.Printf("bank_accounts: %s %s: %v", r.Method, r.URL.Path, err)
	}
	crumbs := []fragments.Crumb{{Label: "Bank Accounts", Href: routePath(d.app, nameList)}}
	page := d.page("Bank Accounts", crumbs, d.listSidebar(), fragments.ErrorPage("Could not complete that", err.Error()), false)
	renderPage(d.app, w, r, status, page)
}

func (d deps) listSidebar() templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "Bank Accounts",
				Items: []fragments.SidebarItem{
					{Title: "Bank Accounts", Href: routePath(d.app, nameList), Active: true},
				},
			},
		},
	})
}

func (d deps) detailSidebar(a BankAccount) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "Bank Account: " + a.Name,
				Items: []fragments.SidebarItem{
					{Title: "Account Detail", Href: routePath(d.app, nameDetail, itoa64(a.ID)), Active: true},
				},
			},
			{
				Title: "Bank Accounts",
				Items: []fragments.SidebarItem{
					{Title: "Bank Accounts", Href: routePath(d.app, nameList)},
				},
			},
		},
	})
}

var bankAccountColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "account_number", Label: "Account Number"},
	{Key: "ifsc_code", Label: "IFSC"},
	{Key: "bank", Label: "Bank"},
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
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), bankAccountColumnSpecs)

	rows, total, err := listBankAccounts(r.Context(), d.pool, d.model, q, sort, page, pageSize, colEnabled)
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
	crumbs := []fragments.Crumb{{Label: "Bank Accounts"}}
	p := d.page("Bank Accounts", crumbs, d.listSidebar(), fragments.ListPage(view), false)
	renderPage(app, w, r, http.StatusOK, p)
}

func (d deps) buildListView(rows []BankAccount, total int64, q, sort string, page, pageSize int, searchErr string, colOpts []webcomponents.ColumnOption, colEnabled map[string]bool, colEncoded string) fragments.ListView {
	basePath := routePath(d.app, nameList)
	pages := totalPages(total, pageSize)
	rowViews := make([]fragments.BankAccountRow, 0, len(rows))
	for _, a := range rows {
		rowViews = append(rowViews, fragments.BankAccountRow{
			IDText:        itoa64(a.ID),
			Name:          a.Name,
			AccountNumber: a.AccountNumber,
			IFSC:          a.IfscCode,
			Bank:          a.BankName,
			Href:          routePath(d.app, nameDetail, itoa64(a.ID)),
			EditHref:      routePath(d.app, nameEdit, itoa64(a.ID)),
			DeleteHref:    routePath(d.app, nameDelete, itoa64(a.ID)),
		})
	}
	schema := ""
	if s, err := d.model.LuceneSchema(); err == nil {
		schema = s
	}
	view := fragments.ListView{
		Action:     basePath,
		CreateHref: routePath(d.app, nameCreate),
		Query:      q,
		Schema:     schema,
		Sort:       sort,
		NameHref:   buildListHref(basePath, q, nextSort(sort, "Name"), page, colEncoded, "", false, pageSize),
		AcctHref:   buildListHref(basePath, q, nextSort(sort, "Account Number"), page, colEncoded, "", false, pageSize),
		IFSCHref:   buildListHref(basePath, q, nextSort(sort, "IFSC"), page, colEncoded, "", false, pageSize),
		BankHref:   buildListHref(basePath, q, nextSort(sort, "Bank"), page, colEncoded, "", false, pageSize),
		Error:      searchErr,
		Columns:    colOpts,
		Enabled:    colEnabled,
		Rows:       rowViews,
		Page:       page,
		Pages:      pages,
		PageSize:   pageSize,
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
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), bankAccountColumnSpecs)

	rows, total, err := listBankAccounts(r.Context(), d.pool, d.model, q, sort, page, pageSize, colEnabled)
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
	rowViews := make([]fragments.BankAccountRow, 0, len(rows))
	for _, a := range rows {
		rowViews = append(rowViews, fragments.BankAccountRow{
			IDText:        itoa64(a.ID),
			Name:          a.Name,
			AccountNumber: a.AccountNumber,
			IFSC:          a.IfscCode,
			Bank:          a.BankName,
		})
	}
	schema := ""
	if s, err := d.model.LuceneSchema(); err == nil {
		schema = s
	}
	view := fragments.PickerView{
		Action:     basePath,
		CreateHref: webcomponents.AppendQuery(routePath(app, nameCreate), "for", webcomponents.SanitizeForID(forID)),
		ForID:      forID,
		Multi:      multi,
		Query:      q,
		Schema:     schema,
		Sort:       sort,
		NameHref:   buildListHref(basePath, q, nextSort(sort, "Name"), page, colEncoded, forID, multi, pageSize),
		AcctHref:   buildListHref(basePath, q, nextSort(sort, "Account Number"), page, colEncoded, forID, multi, pageSize),
		IFSCHref:   buildListHref(basePath, q, nextSort(sort, "IFSC"), page, colEncoded, forID, multi, pageSize),
		BankHref:   buildListHref(basePath, q, nextSort(sort, "Bank"), page, colEncoded, forID, multi, pageSize),
		Error:      searchErr,
		Columns:    colOpts,
		Enabled:    colEnabled,
		Rows:       rowViews,
		Page:       page,
		Pages:      pages,
		PageSize:   pageSize,
	}
	if page > 1 {
		view.PrevHref = buildListHref(basePath, q, sort, page-1, colEncoded, forID, multi, pageSize)
	}
	if page < pages {
		view.NextHref = buildListHref(basePath, q, sort, page+1, colEncoded, forID, multi, pageSize)
	}
	crumbs := []fragments.Crumb{
		{Label: "Bank Accounts", Href: routePath(app, nameList)},
		{Label: "Select bank account"},
	}
	p := d.page("Select bank account", crumbs, d.listSidebar(), fragments.PickerPage(view), true)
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
	account, found, err := findBankAccount(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		d.fail(w, r, NotFoundError{Message: "bank account not found"})
		return
	}
	view := fragments.DetailView{
		IDText:        itoa64(account.ID),
		Name:          account.Name,
		AccountNumber: account.AccountNumber,
		IFSC:          account.IfscCode,
		Bank:          account.BankName,
		Branch:        account.BranchName,
		EditHref:      routePath(app, nameEdit, itoa64(account.ID)),
	}
	crumbs := []fragments.Crumb{
		{Label: "Bank Accounts", Href: routePath(app, nameList)},
		{Label: account.Name},
	}
	p := d.page(account.Name, crumbs, d.detailSidebar(account), fragments.DetailPage(view), false)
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
		Title:      "New bank account",
		Action:     webcomponents.WithFor(routePath(app, nameCreateSubmit), r),
		Cancel:     routePath(app, nameList),
		Submit:     "Create bank account",
		Name:       webcomponents.PrefilledName("", r),
		IFSCPicker: ifscPickerHref(app),
	}
	crumbs := []fragments.Crumb{
		{Label: "Bank Accounts", Href: routePath(app, nameList)},
		{Label: "New bank account"},
	}
	p := d.page("New bank account", crumbs, d.listSidebar(), fragments.AccountForm(view), true)
	renderPage(app, w, r, http.StatusOK, p)
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	vals := requestValues(r)
	write := formToWrite(vals)
	created, err := createBankAccount(r.Context(), d.pool, write)
	if err != nil {
		status := statusFor(err)
		if status == http.StatusInternalServerError {
			d.fail(w, r, err)
			return
		}
		view := fragments.FormView{
			Title:         "New bank account",
			Action:        webcomponents.WithFor(routePath(app, nameCreateSubmit), r),
			Cancel:        routePath(app, nameList),
			Submit:        "Create bank account",
			Error:         err.Error(),
			Name:          write.Name,
			AccountNumber: write.AccountNumber,
			IFSC:          normalizeIFSC(write.IfscCode),
			IFSCDisplay:   bankLabelByIFSC(r.Context(), d.pool, write.IfscCode),
			IFSCPicker:    ifscPickerHref(app),
		}
		crumbs := []fragments.Crumb{
			{Label: "Bank Accounts", Href: routePath(app, nameList)},
			{Label: "New bank account"},
		}
		p := d.page("New bank account", crumbs, d.listSidebar(), fragments.AccountForm(view), false)
		renderPage(app, w, r, status, p)
		return
	}
	webcomponents.FinishFkeyOrRedirect(w, r, itoa64(created.ID), created.Name, routePath(app, nameDetail, itoa64(created.ID)), nil)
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
	account, found, err := findBankAccount(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		d.fail(w, r, NotFoundError{Message: "bank account not found"})
		return
	}
	idStr := itoa64(account.ID)
	view := fragments.FormView{
		Title:         "Edit bank account",
		Action:        routePath(app, nameEditSubmit, idStr),
		DeleteHref:    routePath(app, nameDelete, idStr),
		Submit:        "Save",
		Name:          account.Name,
		AccountNumber: account.AccountNumber,
		IFSC:          account.IfscCode,
		IFSCDisplay:   bankLabel(account.IfscCode, account.BankName, account.BranchName),
		IFSCPicker:    ifscPickerHref(app),
	}
	crumbs := []fragments.Crumb{
		{Label: "Bank Accounts", Href: routePath(app, nameList)},
		{Label: account.Name, Href: routePath(app, nameDetail, idStr)},
		{Label: "Edit"},
	}
	p := d.page("Edit "+account.Name, crumbs, d.detailSidebar(account), fragments.AccountForm(view), true)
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
	existing, found, err := findBankAccount(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		d.fail(w, r, NotFoundError{Message: "bank account not found"})
		return
	}
	vals := requestValues(r)
	write := formToWrite(vals)
	updated, err := updateBankAccount(r.Context(), d.pool, id, write)
	if err != nil {
		status := statusFor(err)
		if status == http.StatusInternalServerError {
			d.fail(w, r, err)
			return
		}
		idStr := itoa64(id)
		view := fragments.FormView{
			Title:         "Edit bank account",
			Action:        routePath(app, nameEditSubmit, idStr),
			DeleteHref:    routePath(app, nameDelete, idStr),
			Submit:        "Save",
			Error:         err.Error(),
			Name:          write.Name,
			AccountNumber: write.AccountNumber,
			IFSC:          normalizeIFSC(write.IfscCode),
			IFSCDisplay:   bankLabelByIFSC(r.Context(), d.pool, write.IfscCode),
			IFSCPicker:    ifscPickerHref(app),
		}
		crumbs := []fragments.Crumb{
			{Label: "Bank Accounts", Href: routePath(app, nameList)},
			{Label: existing.Name, Href: routePath(app, nameDetail, idStr)},
			{Label: "Edit"},
		}
		p := d.page("Edit "+existing.Name, crumbs, d.detailSidebar(existing), fragments.AccountForm(view), false)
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
	account, found, err := findBankAccount(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		d.fail(w, r, NotFoundError{Message: "bank account not found"})
		return
	}
	idStr := itoa64(account.ID)
	view := fragments.DeleteView{
		Title:   "Confirm Deletion",
		Action:  routePath(app, nameDeleteSubmit, idStr),
		Cancel:  routePath(app, nameDetail, idStr),
		Message: "Are you sure you want to delete this bank account?",
	}
	crumbs := []fragments.Crumb{
		{Label: "Bank Accounts", Href: routePath(app, nameList)},
		{Label: account.Name, Href: routePath(app, nameDetail, idStr)},
		{Label: "Delete"},
	}
	p := d.page("Delete "+account.Name, crumbs, d.detailSidebar(account), fragments.DeleteConfirm(view), true)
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
	if err := deleteBankAccount(r.Context(), d.pool, id); err != nil {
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
			Message: "Are you sure you want to delete this bank account?",
			Error:   err.Error(),
		}
		crumbs := []fragments.Crumb{
			{Label: "Bank Accounts", Href: routePath(app, nameList)},
			{Label: "Delete"},
		}
		p := d.page("Delete bank account", crumbs, d.listSidebar(), fragments.DeleteConfirm(view), false)
		renderPage(app, w, r, status, p)
		return
	}
	http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
}

func formToWrite(vals url.Values) BankAccountWrite {
	return BankAccountWrite{
		Name:          vals.Get("name"),
		AccountNumber: vals.Get("account_number"),
		IfscCode:      vals.Get("ifsc_code"),
	}
}

// ifscPickerHref is the IFSC picker URL wired to the form's foreign-key input.
func ifscPickerHref(app *core.App) string {
	return webcomponents.AppendQuery(routePath(app, nameBankSelect), "for", "bank_account_ifsc")
}

// requestValues extracts parameters according to HTTP method.
// For QUERY requests it seeds values from URL query parameters and lets up to 1 MiB
// of the request body override matching keys.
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
		// lariv-form submits FormData, which is multipart/form-data. ParseForm alone does not
		// read that body.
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
		return 0, ValidationError{Message: "invalid bank account id"}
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

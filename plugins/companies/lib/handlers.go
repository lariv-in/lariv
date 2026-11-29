package lib

import (
	"context"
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
	"github.com/lariv-in/lariv/plugins/companies/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const defaultPageSize = 25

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
		log.Printf("companies: %s %s: %v", r.Method, r.URL.Path, err)
	}
	crumbs := []fragments.Crumb{{Label: "Companies", Href: routePath(d.app, nameList)}}
	page := d.page("Companies", crumbs, d.listSidebar(), fragments.ErrorPage("Could not complete that", err.Error()), false)
	renderPage(d.app, w, r, status, page)
}

func (d deps) listSidebar() templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "Companies",
				Items: []fragments.SidebarItem{
					{Title: "Companies", Href: routePath(d.app, nameList), Active: true},
				},
			},
		},
	})
}

func (d deps) detailSidebar(c Company) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "Company: " + c.Name,
				Items: []fragments.SidebarItem{
					{Title: "Company Detail", Href: routePath(d.app, nameDetail, itoa64(c.ID)), Active: true},
				},
			},
			{
				Title: "Companies",
				Items: []fragments.SidebarItem{
					{Title: "Companies", Href: routePath(d.app, nameList)},
				},
			},
		},
	})
}

var companyColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "address_line_1", Label: "Address line 1"},
	{Key: "address_line_2", Label: "Address line 2"},
	{Key: "city", Label: "City"},
	{Key: "pincode", Label: "Pincode"},
	{Key: "state", Label: "State"},
	{Key: "website", Label: "Website"},
	{Key: "gstin", Label: "GSTIN"},
	{Key: "cin", Label: "CIN"},
	{Key: "pan", Label: "PAN"},
	{Key: "phone", Label: "Phone"},
	{Key: "email", Label: "Email"},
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
	pageSize := parsePositiveInt(vals.Get("page_size"), defaultPageSize)
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), companyColumnSpecs)

	rows, total, err := listCompanies(r.Context(), d.pool, d.model, d.actor, q, sort, page, pageSize, colEnabled)
	var searchErr string
	status := http.StatusOK
	if err != nil {
		if valErr, ok := errors.AsType[ValidationError](err); ok {
			searchErr = valErr.Message
			status = http.StatusUnprocessableEntity
		} else {
			d.fail(w, r, err)
			return
		}
	}

	view := d.buildListView(rows, total, q, sort, page, pageSize, searchErr, colOpts, colEnabled, colEncoded)
	crumbs := []fragments.Crumb{{Label: "Companies"}}
	p := d.page("Companies", crumbs, d.listSidebar(), fragments.ListPage(view), false)
	renderPage(app, w, r, status, p)
}

func (d deps) buildListView(rows []Company, total int64, q, sort string, page, pageSize int, searchErr string, colOpts []webcomponents.ColumnOption, colEnabled map[string]bool, colEncoded string) fragments.ListView {
	basePath := routePath(d.app, nameList)
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	rowViews := make([]fragments.CompanyRow, 0, len(rows))
	for _, c := range rows {
		rowViews = append(rowViews, companyRowView(d.app, c))
	}
	schema := ""
	if s, err := d.model.LuceneSchema(); err == nil {
		schema = s
	}
	sortHeaders := make(map[string]fragments.SortHeader, len(companyColumnSpecs))
	for _, spec := range companyColumnSpecs {
		sortHeaders[spec.Key] = buildSortHeader(spec.Key, spec.Label, sort, func(nextSort string) string {
			return pageURL(basePath, q, nextSort, 1, colEncoded)
		})
	}
	return fragments.ListView{
		Action:      basePath,
		CreateHref:  routePath(d.app, nameCreate),
		Query:       q,
		Schema:      schema,
		Sort:        sort,
		SortHeaders: sortHeaders,
		Error:       searchErr,
		Columns:     colOpts,
		Enabled:     colEnabled,
		Rows:        rowViews,
		Page:        page,
		Pages:       pages,
		PageLinks: buildPageLinks(page, pages, func(p int) string {
			return pageURL(basePath, q, sort, p, colEncoded)
		}),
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
	pageSize := parsePositiveInt(vals.Get("page_size"), defaultPageSize)
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), companyColumnSpecs)

	rows, total, err := listCompanies(r.Context(), d.pool, d.model, d.actor, q, sort, page, pageSize, colEnabled)
	var searchErr string
	status := http.StatusOK
	if err != nil {
		if valErr, ok := errors.AsType[ValidationError](err); ok {
			searchErr = valErr.Message
			status = http.StatusUnprocessableEntity
		} else {
			d.fail(w, r, err)
			return
		}
	}

	basePath := routePath(d.app, nameSelect)
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	rowViews := make([]fragments.CompanyRow, 0, len(rows))
	for _, c := range rows {
		rowViews = append(rowViews, companyRowView(d.app, c))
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
		PageLinks: buildPageLinks(page, pages, func(p int) string {
			return pickerPageURL(basePath, forID, multi, q, sort, p, colEncoded)
		}),
	}
	crumbs := []fragments.Crumb{{Label: "Companies", Href: routePath(d.app, nameList)}, {Label: "Select"}}
	p := d.page("Select company", crumbs, d.listSidebar(), fragments.PickerPage(view), true)
	renderPage(app, w, r, status, p)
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
	c, found, err := findCompanyScoped(r.Context(), d.pool, d.actor, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	view, err := d.buildDetailView(r.Context(), c, "", "")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	crumbs := []fragments.Crumb{
		{Label: "Companies", Href: routePath(d.app, nameList)},
		{Label: c.Name},
	}
	p := d.page(c.Name, crumbs, d.detailSidebar(c), fragments.DetailPage(view), false)
	renderPage(app, w, r, http.StatusOK, p)
}

func (d deps) buildDetailView(ctx context.Context, c Company, memberErr, memberEmail string) (fragments.DetailView, error) {
	isOwner, err := userOwnsCompany(ctx, d.pool, c.ID, d.actor.UserID)
	if err != nil {
		return fragments.DetailView{}, err
	}
	memberships, err := listMembershipsForCompany(ctx, d.pool, c.ID)
	if err != nil {
		return fragments.DetailView{}, err
	}
	userIDs := make([]int64, 0, len(memberships))
	for _, m := range memberships {
		if m.UserID != d.actor.UserID {
			userIDs = append(userIDs, m.UserID)
		}
	}
	names, err := userDisplayNames(ctx, d.pool, userIDs)
	if err != nil {
		names = map[int64]string{}
	}
	memberRows := make([]fragments.MemberRow, 0, len(memberships))
	for _, m := range memberships {
		isSelf := m.UserID == d.actor.UserID
		label := names[m.UserID]
		if isSelf {
			if selfName, err := userDisplayNames(ctx, d.pool, []int64{d.actor.UserID}); err == nil && selfName[d.actor.UserID] != "" {
				label = selfName[d.actor.UserID] + " (you)"
			} else {
				label = "You"
			}
		} else if label == "" {
			label = fmt.Sprintf("User #%d", m.UserID)
		}
		removeHref := ""
		if isOwner && !isSelf {
			removeHref = routePath(d.app, nameMemberRemove, itoa64(c.ID), itoa64(m.ID))
		}
		userHref, _ := httplib.Path(d.app, "users", "user", itoa64(m.UserID))
		memberRows = append(memberRows, fragments.MemberRow{
			IDText:     itoa64(m.ID),
			Label:      label,
			UserHref:   userHref,
			OwnedBy:    m.OwnedBy,
			IsSelf:     isSelf,
			RemoveHref: removeHref,
		})
	}

	editHref := ""
	deleteHref := ""
	addMemberHref := ""
	if isOwner {
		editHref = routePath(d.app, nameEdit, itoa64(c.ID))
		deleteHref = routePath(d.app, nameDelete, itoa64(c.ID))
		addMemberHref = routePath(d.app, nameMemberAdd, itoa64(c.ID))
	}

	return fragments.DetailView{
		IDText:        itoa64(c.ID),
		Name:          c.Name,
		AddressLine1:  derefTrim(c.AddressLine1),
		AddressLine2:  derefTrim(c.AddressLine2),
		City:          derefTrim(c.City),
		Pincode:       derefTrim(c.Pincode),
		State:         StateWithCode(derefTrim(c.State), derefTrim(c.GSTIN)),
		Website:       derefTrim(c.Website),
		GSTIN:         derefTrim(c.GSTIN),
		CIN:           derefTrim(c.CIN),
		PAN:           derefTrim(c.PAN),
		Phone:         derefTrim(c.Phone),
		Email:         derefTrim(c.Email),
		IsOwner:       isOwner,
		EditHref:      editHref,
		DeleteHref:    deleteHref,
		AddMemberHref: addMemberHref,
		Members:       memberRows,
		MemberError:   memberErr,
		MemberEmail:   memberEmail,
	}, nil
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	d := deps{app: app, actor: actor}
	v := fragments.FormView{
		Title:        "New company",
		Action:       webcomponents.WithFor(routePath(app, nameCreate), r),
		Cancel:       routePath(app, nameList),
		Submit:       "Create company",
		Name:         webcomponents.PrefilledName("", r),
		StateOptions: stateSelectOptions(""),
	}
	crumbs := []fragments.Crumb{{Label: "Companies", Href: routePath(app, nameList)}, {Label: "New"}}
	p := d.page("New company", crumbs, d.listSidebar(), fragments.CompanyForm(v), true)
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
	writeIn, formErr := parseCompanyForm(vals)
	var created Company
	if formErr == nil {
		pool, err := poolFromBus(app)
		if err != nil {
			serverError(w, err)
			return
		}
		d.pool = pool
		created, err = createCompany(r.Context(), d.pool, writeIn, d.actor.UserID)
		if err != nil {
			formErr = err
		}
	}
	if formErr != nil {
		status := statusFor(formErr)
		if status == http.StatusInternalServerError {
			log.Printf("companies: createSubmit: %v", formErr)
		} else {
			status = http.StatusUnprocessableEntity
		}
		v := formViewFromValues("New company", webcomponents.WithFor(routePath(app, nameCreate), r), routePath(app, nameList), "Create company", "", vals, formErr.Error())
		crumbs := []fragments.Crumb{{Label: "Companies", Href: routePath(app, nameList)}, {Label: "New"}}
		p := d.page("New company", crumbs, d.listSidebar(), fragments.CompanyForm(v), false)
		renderPage(app, w, r, status, p)
		return
	}

	if err := setActiveCompany(r.Context(), d.pool, d.actor.UserID, &created.ID); err != nil {
		log.Printf("companies: set active company %d for user %d: %v", created.ID, d.actor.UserID, err)
	}
	if err := runAfterCreate(app, r.Context(), created.ID, d.actor.UserID); err != nil {
		log.Printf("companies: after_create hook for company %d: %v", created.ID, err)
	}
	webcomponents.FinishFkeyOrRedirect(w, r, itoa64(created.ID), created.Name, routePath(app, nameDetail, itoa64(created.ID)), nil)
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
	c, found, err := findCompanyScoped(r.Context(), d.pool, d.actor, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	isOwner, err := userOwnsCompany(r.Context(), d.pool, id, d.actor.UserID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !isOwner {
		http.Redirect(w, r, routePath(app, nameDetail, itoa64(id)), http.StatusSeeOther)
		return
	}

	stateVal := DropdownValue(derefTrim(c.State))
	v := fragments.FormView{
		Title:        "Edit company",
		Action:       routePath(app, nameEdit, itoa64(id)),
		Cancel:       routePath(app, nameDetail, itoa64(id)),
		DeleteHref:   routePath(app, nameDelete, itoa64(id)),
		Submit:       "Save",
		Name:         c.Name,
		AddressLine1: derefTrim(c.AddressLine1),
		AddressLine2: derefTrim(c.AddressLine2),
		City:         derefTrim(c.City),
		Pincode:      derefTrim(c.Pincode),
		State:        stateVal,
		StateOptions: stateSelectOptions(stateVal),
		Website:      derefTrim(c.Website),
		GSTIN:        derefTrim(c.GSTIN),
		CIN:          derefTrim(c.CIN),
		PAN:          derefTrim(c.PAN),
		Phone:        derefTrim(c.Phone),
		Email:        derefTrim(c.Email),
	}
	crumbs := []fragments.Crumb{
		{Label: "Companies", Href: routePath(app, nameList)},
		{Label: c.Name, Href: routePath(app, nameDetail, itoa64(id))},
		{Label: "Edit"},
	}
	p := d.page("Edit "+c.Name, crumbs, d.detailSidebar(c), fragments.CompanyForm(v), true)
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
	c, found, err := findCompanyScoped(r.Context(), d.pool, d.actor, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	isOwner, err := userOwnsCompany(r.Context(), d.pool, id, d.actor.UserID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !isOwner {
		http.Redirect(w, r, routePath(app, nameDetail, itoa64(id)), http.StatusSeeOther)
		return
	}

	vals := requestValues(r)
	writeIn, formErr := parseCompanyForm(vals)
	if formErr == nil {
		_, formErr = updateCompany(r.Context(), d.pool, id, writeIn)
	}
	if formErr != nil {
		status := statusFor(formErr)
		if status == http.StatusInternalServerError {
			log.Printf("companies: editSubmit %d: %v", id, formErr)
		} else {
			status = http.StatusUnprocessableEntity
		}
		v := formViewFromValues(
			"Edit company",
			routePath(app, nameEdit, itoa64(id)),
			routePath(app, nameDetail, itoa64(id)),
			"Save",
			routePath(app, nameDelete, itoa64(id)),
			vals,
			formErr.Error(),
		)
		crumbs := []fragments.Crumb{
			{Label: "Companies", Href: routePath(app, nameList)},
			{Label: c.Name, Href: routePath(app, nameDetail, itoa64(id))},
			{Label: "Edit"},
		}
		p := d.page("Edit "+c.Name, crumbs, d.detailSidebar(c), fragments.CompanyForm(v), false)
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
	c, found, err := findCompanyScoped(r.Context(), d.pool, d.actor, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	isOwner, err := userOwnsCompany(r.Context(), d.pool, id, d.actor.UserID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !isOwner {
		http.Redirect(w, r, routePath(app, nameDetail, itoa64(id)), http.StatusSeeOther)
		return
	}

	v := fragments.DeleteView{
		Title:   "Delete company",
		Action:  routePath(app, nameDelete, itoa64(id)),
		Cancel:  routePath(app, nameDetail, itoa64(id)),
		Message: "Are you sure you want to delete this company?",
	}
	crumbs := []fragments.Crumb{
		{Label: "Companies", Href: routePath(app, nameList)},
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
	c, found, err := findCompanyScoped(r.Context(), d.pool, d.actor, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	isOwner, err := userOwnsCompany(r.Context(), d.pool, id, d.actor.UserID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !isOwner {
		http.Redirect(w, r, routePath(app, nameDetail, itoa64(id)), http.StatusSeeOther)
		return
	}

	if err := deleteCompany(r.Context(), d.pool, id); err != nil {
		log.Printf("companies: deleteSubmit %d: %v", id, err)
		v := fragments.DeleteView{
			Title:   "Delete company",
			Action:  routePath(app, nameDelete, itoa64(id)),
			Cancel:  routePath(app, nameDetail, itoa64(id)),
			Message: "Are you sure you want to delete this company?",
			Error:   err.Error(),
		}
		crumbs := []fragments.Crumb{
			{Label: "Companies", Href: routePath(app, nameList)},
			{Label: c.Name, Href: routePath(app, nameDetail, itoa64(id))},
			{Label: "Delete"},
		}
		p := d.page("Delete "+c.Name, crumbs, d.detailSidebar(c), fragments.DeleteConfirm(v), false)
		renderPage(app, w, r, http.StatusUnprocessableEntity, p)
		return
	}
	http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
}

func memberAddSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	c, found, err := findCompanyScoped(r.Context(), d.pool, d.actor, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !found {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	isOwner, err := userOwnsCompany(r.Context(), d.pool, id, d.actor.UserID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !isOwner {
		http.Redirect(w, r, routePath(app, nameDetail, itoa64(id)), http.StatusSeeOther)
		return
	}

	vals := requestValues(r)
	email := strings.TrimSpace(vals.Get("email"))
	addErr := func() error {
		if email == "" || !strings.Contains(email, "@") {
			return ValidationError{Message: "enter a valid email address"}
		}
		findUser, ok := d.app.GetItem[usersLib.FindByIdentifierFunc]("users", "services", "find_by_identifier")
		if !ok || findUser == nil {
			return errors.New("users.services.find_by_identifier not available")
		}
		user, exists, err := findUser(r.Context(), email)
		if err != nil {
			return err
		}
		if !exists {
			return ValidationError{Message: fmt.Sprintf("no user with email %s", email)}
		}
		_, already, err := membershipForUser(r.Context(), d.pool, id, user.ID)
		if err != nil {
			return err
		}
		if already {
			return ValidationError{Message: "that user is already a member"}
		}
		_, err = addMembershipTx(r.Context(), d.pool, id, user.ID, false)
		return err
	}()

	if addErr != nil {
		status := statusFor(addErr)
		if status == http.StatusInternalServerError {
			log.Printf("companies: memberAddSubmit %d: %v", id, addErr)
		} else {
			status = http.StatusUnprocessableEntity
		}
		view, err := d.buildDetailView(r.Context(), c, addErr.Error(), email)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		crumbs := []fragments.Crumb{
			{Label: "Companies", Href: routePath(d.app, nameList)},
			{Label: c.Name},
		}
		p := d.page(c.Name, crumbs, d.detailSidebar(c), fragments.DetailPage(view), false)
		renderPage(app, w, r, status, p)
		return
	}

	http.Redirect(w, r, routePath(app, nameDetail, itoa64(id)), http.StatusSeeOther)
}

func memberRemoveSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
		return
	}
	membershipID, err := pathID(r, "membership_id")
	if err != nil {
		http.Redirect(w, r, routePath(app, nameDetail, itoa64(id)), http.StatusSeeOther)
		return
	}
	isOwner, err := userOwnsCompany(r.Context(), d.pool, id, d.actor.UserID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if !isOwner {
		http.Redirect(w, r, routePath(app, nameDetail, itoa64(id)), http.StatusSeeOther)
		return
	}
	if err := removeMembership(r.Context(), d.pool, id, membershipID); err != nil {
		log.Printf("companies: remove membership %d: %v", membershipID, err)
	}
	http.Redirect(w, r, routePath(app, nameDetail, itoa64(id)), http.StatusSeeOther)
}

func parseCompanyForm(vals url.Values) (CompanyWrite, error) {
	name, err := requireCompanyName(vals.Get("name"))
	if err != nil {
		return CompanyWrite{}, err
	}
	state, err := ParseState(vals.Get("state"))
	if err != nil {
		return CompanyWrite{}, ValidationError{Message: err.Error()}
	}
	return CompanyWrite{
		Name:         name,
		AddressLine1: optString(vals.Get("address_line_1")),
		AddressLine2: optString(vals.Get("address_line_2")),
		City:         optString(vals.Get("city")),
		Pincode:      optString(vals.Get("pincode")),
		State:        state,
		Website:      optString(vals.Get("website")),
		GSTIN:        optString(vals.Get("gstin")),
		CIN:          optString(vals.Get("cin")),
		PAN:          optString(vals.Get("pan")),
		Phone:        optString(vals.Get("phone")),
		Email:        optString(vals.Get("email")),
	}, nil
}

func formViewFromValues(title, action, cancel, submit, deleteHref string, vals url.Values, errMsg string) fragments.FormView {
	stateVal := DropdownValue(vals.Get("state"))
	return fragments.FormView{
		Title:        title,
		Action:       action,
		Cancel:       cancel,
		DeleteHref:   deleteHref,
		Submit:       submit,
		Error:        errMsg,
		Name:         vals.Get("name"),
		AddressLine1: vals.Get("address_line_1"),
		AddressLine2: vals.Get("address_line_2"),
		City:         vals.Get("city"),
		Pincode:      vals.Get("pincode"),
		State:        stateVal,
		StateOptions: stateSelectOptions(stateVal),
		Website:      vals.Get("website"),
		GSTIN:        vals.Get("gstin"),
		CIN:          vals.Get("cin"),
		PAN:          vals.Get("pan"),
		Phone:        vals.Get("phone"),
		Email:        vals.Get("email"),
	}
}

func stateSelectOptions(selected string) []fragments.SelectOption {
	opts := make([]fragments.SelectOption, 0, len(GSTStateChoices))
	for _, ch := range GSTStateChoices {
		opts = append(opts, fragments.SelectOption{
			Value:    ch.Code,
			Label:    ch.Label,
			Selected: ch.Code == selected,
		})
	}
	return opts
}

func optString(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func companyRowView(app *core.App, c Company) fragments.CompanyRow {
	return fragments.CompanyRow{
		IDText:       itoa64(c.ID),
		Name:         c.Name,
		AddressLine1: derefTrim(c.AddressLine1),
		AddressLine2: derefTrim(c.AddressLine2),
		City:         derefTrim(c.City),
		Pincode:      derefTrim(c.Pincode),
		State:        StateWithCode(derefTrim(c.State), derefTrim(c.GSTIN)),
		Website:      derefTrim(c.Website),
		GSTIN:        derefTrim(c.GSTIN),
		CIN:          derefTrim(c.CIN),
		PAN:          derefTrim(c.PAN),
		Phone:        derefTrim(c.Phone),
		Email:        derefTrim(c.Email),
		Href:         routePath(app, nameDetail, itoa64(c.ID)),
	}
}

func pathID(r *http.Request, param string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(param), 10, 64)
	if err != nil || id <= 0 {
		return 0, ValidationError{Message: "invalid id"}
	}
	return id, nil
}

func parsePositiveInt(raw string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return fallback
	}
	return n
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

func buildSortHeader(key, label, currentSort string, hrefFor func(string) string) fragments.SortHeader {
	trimmed := strings.TrimSpace(currentSort)
	curDesc := strings.HasPrefix(trimmed, "-")
	curKey := strings.TrimPrefix(trimmed, "-")
	var dir, next string
	if strings.EqualFold(curKey, key) {
		if curDesc {
			dir = "desc"
			next = ""
		} else {
			dir = "asc"
			next = "-" + key
		}
	} else {
		next = key
	}
	return fragments.SortHeader{
		Label: label,
		Href:  hrefFor(next),
		Dir:   dir,
	}
}

func buildPageLinks(current, total int, hrefFor func(int) string) []fragments.PageLink {
	if total <= 1 {
		return nil
	}
	links := make([]fragments.PageLink, 0, total)
	for p := 1; p <= total; p++ {
		links = append(links, fragments.PageLink{
			Label:   strconv.Itoa(p),
			Href:    hrefFor(p),
			Current: p == current,
		})
	}
	return links
}

func pageURL(basePath, q, sort string, page int, columns string) string {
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
	enc := v.Encode()
	if enc == "" {
		return basePath
	}
	return basePath + "?" + enc
}

func pickerPageURL(basePath, forID string, multi bool, q, sort string, page int, columns string) string {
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
	enc := v.Encode()
	if enc == "" {
		return basePath
	}
	return basePath + "?" + enc
}

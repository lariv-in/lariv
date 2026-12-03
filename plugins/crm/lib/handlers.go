package lib

import (
	"context"
	"encoding/json"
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
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/crm/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const defaultPageSize = 12

type deps struct {
	app   *core.App
	pool  *pgxpool.Pool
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
	return deps{app: app, pool: pool, actor: actor}, true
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
		log.Printf("crm: %s %s: %v", r.Method, r.URL.Path, err)
	}
	crumbs := []fragments.Crumb{{Label: "Leads", Href: routePath(d.app, nameLeadsList)}}
	page := d.page("CRM", crumbs, d.crmSidebar("leads"), fragments.ErrorPage("Could not complete that", err.Error()), false)
	renderPage(d.app, w, r, status, page)
}

// crmSidebarItems builds the CRM navigation. The leads group expands into one
// item per lifecycle state, mirroring the invoices sidebar.
func (d deps) crmSidebarItems(active string) []fragments.SidebarItem {
	leadItems := []fragments.SidebarItem{
		{Title: "Active", Href: routePath(d.app, nameActiveLeadsList), Active: active == "leads-active"},
		{Title: "Converted", Href: routePath(d.app, nameConvertedLeadsList), Active: active == "leads-converted"},
		{Title: "Failed", Href: routePath(d.app, nameFailedLeadsList), Active: active == "leads-failed"},
	}
	leadsOpen := active == "leads" || active == "leads-active" || active == "leads-converted" || active == "leads-failed"
	return []fragments.SidebarItem{
		{Title: "Leads", Open: leadsOpen, Children: leadItems},
		{Title: "Tags", Href: routePath(d.app, nameLeadTagsList), Active: active == "tags"},
	}
}

func (d deps) crmSidebar(active string) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "CRM",
				Items: d.crmSidebarItems(active),
			},
		},
	})
}

func (d deps) leadDetailSidebar(title string, detailHref string, status string) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: title,
				Items: []fragments.SidebarItem{
					{Title: "Detail", Href: detailHref, Active: true},
				},
			},
			{
				Title: "CRM",
				Items: d.crmSidebarItems("leads-" + status),
			},
		},
	})
}

func (d deps) tagDetailSidebar(tag LeadTag) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{
		Sections: []fragments.SidebarSection{
			{
				Title: "Tag: " + tag.Name,
				Items: []fragments.SidebarItem{
					{Title: "Detail", Href: routePath(d.app, nameLeadTagDetail, itoa64(tag.ID)), Active: true},
				},
			},
			{
				Title: "CRM",
				Items: d.crmSidebarItems("tags"),
			},
		},
	})
}

var leadColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "company", Label: "Company"},
	{Key: "email", Label: "Email"},
	{Key: "source", Label: "Source"},
	{Key: "status", Label: "Status"},
}

var leadTagColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "color", Label: "Color"},
}

func (d deps) buildLeadTableView(ctx context.Context, title string, baseHref string, status string, tagID int64, vals url.Values) (fragments.LeadTableView, error) {
	model, err := LeadModel(d.app)
	if err != nil {
		return fragments.LeadTableView{}, err
	}
	q := strings.TrimSpace(vals.Get("q"))
	sortCol := strings.TrimSpace(vals.Get("sort"))
	pageNum := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	colParam := strings.TrimSpace(vals.Get("columns"))
	cols, enabled, _ := webcomponents.ParseColumns(colParam, leadColumnSpecs)

	rows, total, err := listLeads(ctx, d.pool, model, status, tagID, q, sortCol, pageNum, pageSize)
	var listErr string
	if err != nil {
		if valErr, ok := errors.AsType[ValidationError](err); ok {
			listErr = valErr.Message
		} else {
			return fragments.LeadTableView{}, err
		}
	}

	viewRows := make([]fragments.LeadRow, 0, len(rows))
	for _, r := range rows {
		href := routePath(d.app, nameLeadDetail, itoa64(r.LeadID))
		if r.ConvertedID > 0 {
			href = routePath(d.app, nameConvertedLeadDetail, itoa64(r.ConvertedID))
		} else if r.FailedID > 0 {
			href = routePath(d.app, nameFailedLeadDetail, itoa64(r.FailedID))
		}
		var deleteHref string
		if r.Status == LeadStatusActive {
			deleteHref = routePath(d.app, nameLeadDelete, itoa64(r.LeadID))
		}
		viewRows = append(viewRows, fragments.LeadRow{
			ID:         r.LeadID,
			Name:       r.Name,
			Company:    r.Company,
			Email:      r.Email,
			Source:     r.Source,
			Status:     r.Status,
			Href:       href,
			EditHref:   routePath(d.app, nameLeadEdit, itoa64(r.LeadID)),
			DeleteHref: deleteHref,
		})
	}

	pages := totalPages(total, pageSize)
	schema, _ := model.LuceneSchema()

	extra := url.Values{}
	if q != "" {
		extra.Set("q", q)
	}
	if sortCol != "" {
		extra.Set("sort", sortCol)
	}
	if colParam != "" {
		extra.Set("columns", colParam)
	}
	if pageSize != defaultPageSize {
		extra.Set("page_size", strconv.Itoa(pageSize))
	}

	var prevHref, nextHref string
	if pageNum > 1 {
		prevHref = buildPageURL(baseHref, extra, pageNum-1)
	}
	if pageNum < pages {
		nextHref = buildPageURL(baseHref, extra, pageNum+1)
	}

	return fragments.LeadTableView{
		Title:       title,
		Action:      baseHref,
		Query:       q,
		Sort:        sortCol,
		Schema:      schema,
		Error:       listErr,
		Columns:     cols,
		Enabled:     enabled,
		CreateHref:  routePath(d.app, nameLeadCreate),
		NameHref:    buildSortURL(baseHref, extra, "Name", sortCol),
		CompanyHref: buildSortURL(baseHref, extra, "Company", sortCol),
		EmailHref:   buildSortURL(baseHref, extra, "Email", sortCol),
		SourceHref:  buildSortURL(baseHref, extra, "Source", sortCol),
		Rows:        viewRows,
		Page:        pageNum,
		Pages:       pages,
		PageSize:    pageSize,
		PrevHref:    prevHref,
		NextHref:    nextHref,
	}, nil
}

func activeLeadsListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderLeadListPage(app, w, r, LeadStatusActive, nameActiveLeadsList, "Active", "leads-active")
}

func convertedLeadsListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderLeadListPage(app, w, r, LeadStatusConverted, nameConvertedLeadsList, "Converted", "leads-converted")
}

func failedLeadsListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderLeadListPage(app, w, r, LeadStatusFailed, nameFailedLeadsList, "Failed", "leads-failed")
}

func renderLeadListPage(app *core.App, w http.ResponseWriter, r *http.Request, status, routeName, title, activeKey string) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	vals := requestValues(r)
	baseHref := routePath(app, routeName)
	tv, err := d.buildLeadTableView(r.Context(), title, baseHref, status, 0, vals)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	crumbs := []fragments.Crumb{
		{Label: "Leads", Href: routePath(app, nameActiveLeadsList)},
		{Label: title},
	}
	page := d.page(title, crumbs, d.crmSidebar(activeKey), fragments.LeadsHubPage(tv), false)
	renderPage(app, w, r, http.StatusOK, page)
}

func (d deps) customerPickerHref() string {
	p, err := httplib.Path(d.app, "transacting_party", "select")
	if err != nil {
		return ""
	}
	return webcomponents.AppendQuery(p, "for", "transacting_party")
}

func (d deps) userPickerHref(forID string) string {
	p, err := httplib.Path(d.app, "users", "select")
	if err != nil {
		return ""
	}
	return webcomponents.AppendQuery(p, "for", forID)
}

func (d deps) tagPickerHref() string {
	p := routePath(d.app, nameLeadTagsSelect)
	if p == "" {
		return ""
	}
	return p + "?multi=1&for=tags"
}

// tagSelectedHref is the endpoint that renders the tags selected on the lead form as a table.
func (d deps) tagSelectedHref() string {
	return routePath(d.app, nameLeadTagsSelected)
}

func (d deps) tagCreateHref() string {
	return routePath(d.app, nameLeadTagCreate)
}

func encodeManyToManyItems(tags []LeadTag) string {
	type m2mItem struct {
		Key   string `json:"Key"`
		Value string `json:"Value"`
	}
	items := make([]m2mItem, 0, len(tags))
	for _, t := range tags {
		items = append(items, m2mItem{
			Key:   itoa64(t.ID),
			Value: t.Name,
		})
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func leadCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	v := fragments.LeadFormView{
		Title:                "New lead",
		Action:               routePath(app, nameLeadCreateSubmit),
		Submit:               "Create",
		Cancel:               routePath(app, nameLeadsList),
		TransactingPartyHref: d.customerPickerHref(),
		TagsHref:             d.tagPickerHref(),
		TagsCreateHref:       d.tagCreateHref(),
		TagsSelectedHref:     d.tagSelectedHref(),
		TagsJSON:             "[]",
		SalespersonHref:      d.userPickerHref("assigned_to"),
		SourceChoices:        leadSourceOptions(""),
	}
	crumbs := []fragments.Crumb{
		{Label: "Leads", Href: routePath(app, nameLeadsList)},
		{Label: "New"},
	}
	renderPage(app, w, r, http.StatusOK, d.page("New lead", crumbs, d.crmSidebar("leads"), fragments.LeadForm(v), true))
}

func leadCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	vals := requestValues(r)
	input, formView, err := d.parseLeadForm(r.Context(), vals, 0, false)
	if err != nil {
		formView.Title = "New lead"
		formView.Action = routePath(app, nameLeadCreateSubmit)
		formView.Submit = "Create"
		formView.Cancel = routePath(app, nameLeadsList)
		formView.Error = err.Error()
		crumbs := []fragments.Crumb{
			{Label: "Leads", Href: routePath(app, nameLeadsList)},
			{Label: "New"},
		}
		renderPage(app, w, r, http.StatusUnprocessableEntity, d.page("New lead", crumbs, d.crmSidebar("leads"), fragments.LeadForm(formView), false))
		return
	}
	if err := requireExistingCustomerFromBus(app, r.Context(), input.TransactingPartyID); err != nil {
		formView.Title = "New lead"
		formView.Action = routePath(app, nameLeadCreateSubmit)
		formView.Submit = "Create"
		formView.Cancel = routePath(app, nameLeadsList)
		formView.Error = err.Error()
		crumbs := []fragments.Crumb{
			{Label: "Leads", Href: routePath(app, nameLeadsList)},
			{Label: "New"},
		}
		renderPage(app, w, r, http.StatusUnprocessableEntity, d.page("New lead", crumbs, d.crmSidebar("leads"), fragments.LeadForm(formView), false))
		return
	}
	id, err := createLead(r.Context(), d.pool, input)
	if err != nil {
		formView.Title = "New lead"
		formView.Action = routePath(app, nameLeadCreateSubmit)
		formView.Submit = "Create"
		formView.Cancel = routePath(app, nameLeadsList)
		formView.Error = err.Error()
		crumbs := []fragments.Crumb{
			{Label: "Leads", Href: routePath(app, nameLeadsList)},
			{Label: "New"},
		}
		renderPage(app, w, r, statusFor(err), d.page("New lead", crumbs, d.crmSidebar("leads"), fragments.LeadForm(formView), false))
		return
	}
	http.Redirect(w, r, routePath(app, nameLeadDetail, itoa64(id)), http.StatusSeeOther)
}

func (d deps) parseLeadForm(ctx context.Context, vals url.Values, leadID int64, showReason bool) (LeadWrite, fragments.LeadFormView, error) {
	customerID, _ := strconv.ParseInt(strings.TrimSpace(vals.Get("transacting_party_id")), 10, 64)
	sourceRaw := strings.TrimSpace(vals.Get("source"))
	assignedToID, _ := strconv.ParseInt(strings.TrimSpace(vals.Get("assigned_to_id")), 10, 64)
	expectedRaw := strings.TrimSpace(vals.Get("order_expected_date"))
	notesRaw := vals.Get("notes")
	reasonRaw := vals.Get("reason")

	tagIDs := parseIDSlice(vals["tags"])
	tags, _ := loadLeadTagsByIDs(ctx, d.pool, tagIDs)

	var assignedDisplay string
	if assignedToID > 0 {
		names := lookupUserNames(ctx, d.pool, []int64{assignedToID})
		assignedDisplay = names[assignedToID]
	}

	view := fragments.LeadFormView{
		TransactingPartyID:      itoa64IfPos(customerID),
		TransactingPartyDisplay: customerDisplayNameFromBus(d.app, ctx, customerID),
		TransactingPartyHref:    d.customerPickerHref(),
		Source:                  sourceRaw,
		SourceChoices:           leadSourceOptions(sourceRaw),
		TagsJSON:                encodeManyToManyItems(tags),
		TagsHref:                d.tagPickerHref(),
		TagsCreateHref:          d.tagCreateHref(),
		TagsSelectedHref:        d.tagSelectedHref(),
		SalespersonID:           itoa64IfPos(assignedToID),
		SalespersonDisplay:      assignedDisplay,
		SalespersonHref:         d.userPickerHref("assigned_to"),
		OrderExpectedDate:       expectedRaw,
		Notes:                   notesRaw,
		Reason:                  reasonRaw,
		ShowReason:              showReason,
	}

	if customerID <= 0 {
		return LeadWrite{}, view, ValidationError{Message: "transacting party is required"}
	}
	src, ok := ParseLeadSource(sourceRaw)
	if !ok {
		return LeadWrite{}, view, ValidationError{Message: "invalid lead source"}
	}
	var srcPtr *string
	if src != "" {
		srcPtr = &src
	}
	var notesPtr *string
	if strings.TrimSpace(notesRaw) != "" {
		n := notesRaw
		notesPtr = &n
	}
	var assignedPtr *int64
	if assignedToID > 0 {
		if !userExists(ctx, d.pool, assignedToID) {
			return LeadWrite{}, view, ValidationError{Message: "salesperson not found"}
		}
		assignedPtr = &assignedToID
	}
	var expectedPtr *time.Time
	if expectedRaw != "" {
		dt, err := time.Parse("2006-01-02", expectedRaw)
		if err != nil {
			return LeadWrite{}, view, ValidationError{Message: "invalid order expected date (expected YYYY-MM-DD)"}
		}
		expectedPtr = &dt
	}

	return LeadWrite{
		TransactingPartyID: customerID,
		Source:             srcPtr,
		Notes:              notesPtr,
		AssignedToID:       assignedPtr,
		OrderExpectedDate:  expectedPtr,
		TagIDs:             tagIDs,
		ReplaceTags:        true,
	}, view, nil
}

func (d deps) buildLeadDetailView(ctx context.Context, rec LeadRecord) (fragments.LeadDetailView, error) {
	updates, err := listLeadUpdates(ctx, d.pool, rec.ID, "", 100)
	if err != nil {
		return fragments.LeadDetailView{}, err
	}
	authorIDs := make([]int64, 0, len(updates))
	for _, u := range updates {
		authorIDs = append(authorIDs, u.CreatedByID)
	}
	authorNames := lookupUserNames(ctx, d.pool, authorIDs)

	loc := usersLib.Location(d.app, ctx)
	updateViews := make([]fragments.LeadUpdateItemView, 0, len(updates))
	for _, u := range updates {
		updateViews = append(updateViews, fragments.LeadUpdateItemView{
			ID:          u.ID,
			Datetime:    u.Datetime.In(loc).Format("2006-01-02 15:04 MST"),
			Author:      authorNames[u.CreatedByID],
			Description: u.Description,
			DetailHref:  routePath(d.app, nameLeadUpdateDetail, itoa64(u.ID)),
			EditHref:    routePath(d.app, nameLeadUpdateEdit, itoa64(u.ID)),
		})
	}

	timelines, err := listLeadTimelines(ctx, d.pool, rec.ID)
	if err != nil {
		return fragments.LeadDetailView{}, err
	}
	timelineViews := make([]fragments.LeadTimelineItemView, 0, len(timelines))
	for _, tl := range timelines {
		timelineViews = append(timelineViews, fragments.LeadTimelineItemView{
			CreatedAt: tl.CreatedAt.In(loc).Format("2006-01-02 15:04 MST"),
			Content:   tl.Content,
		})
	}

	tagChips := make([]fragments.LeadTagChipView, 0, len(rec.Tags))
	for _, t := range rec.Tags {
		tagChips = append(tagChips, fragments.LeadTagChipView{
			ID:    t.ID,
			Name:  t.Name,
			Color: t.Color,
			Href:  routePath(d.app, nameLeadTagDetail, itoa64(t.ID)),
		})
	}

	var sourceLabel, notes, expectedDate string
	if rec.Source != nil {
		sourceLabel = LeadSourceLabel(*rec.Source)
	}
	if rec.Notes != nil {
		notes = *rec.Notes
	}
	if rec.OrderExpectedDate != nil {
		expectedDate = rec.OrderExpectedDate.Format("2006-01-02")
	}

	var convertedAt, failedAt string
	if rec.ConvertedAt != nil {
		convertedAt = rec.ConvertedAt.In(loc).Format("2006-01-02 15:04 MST")
	}
	if rec.FailedAt != nil {
		failedAt = rec.FailedAt.In(loc).Format("2006-01-02 15:04 MST")
	}

	var reactivateHref string
	if rec.ConvertedID > 0 {
		reactivateHref = routePath(d.app, nameConvertedLeadReactivate, itoa64(rec.ConvertedID))
	} else if rec.FailedID > 0 {
		reactivateHref = routePath(d.app, nameFailedLeadReactivate, itoa64(rec.FailedID))
	}

	return fragments.LeadDetailView{
		LeadID:               rec.ID,
		ConvertedID:          rec.ConvertedID,
		FailedID:             rec.FailedID,
		Status:               rec.Status,
		DisplayName:          rec.DisplayName,
		TransactingPartyHref: rec.TransactingPartyHref,
		Email:                rec.Email,
		Source:               sourceLabel,
		Salesperson:          rec.AssignedToName,
		OrderExpectedDate:    expectedDate,
		Notes:                notes,
		ConvertedAt:          convertedAt,
		FailedAt:             failedAt,
		FailedReason:         rec.FailedReason,
		Tags:                 tagChips,
		TagsJSON:             encodeManyToManyItems(rec.Tags),
		TagsSelectedHref:     d.tagSelectedHref(),
		Updates:              updateViews,
		Timelines:            timelineViews,
		QuickUpdateAction:    routePath(d.app, nameLeadUpdateAdd, itoa64(rec.ID)),
		DefaultDatetime:      time.Now().In(loc).Format("2006-01-02T15:04"),
		ConvertHref:          routePath(d.app, nameLeadConvert, itoa64(rec.ID)),
		FailHref:             routePath(d.app, nameLeadFail, itoa64(rec.ID)),
		EditHref:             routePath(d.app, nameLeadEdit, itoa64(rec.ID)),
		ReactivateAction:     reactivateHref,
	}, nil
}

func leadDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		http.Redirect(w, r, routePath(app, nameLeadsList), http.StatusSeeOther)
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if rec.Status == LeadStatusConverted {
		http.Redirect(w, r, routePath(app, nameConvertedLeadDetail, itoa64(rec.ConvertedID)), http.StatusSeeOther)
		return
	}
	if rec.Status == LeadStatusFailed {
		http.Redirect(w, r, routePath(app, nameFailedLeadDetail, itoa64(rec.FailedID)), http.StatusSeeOther)
		return
	}
	v, err := d.buildLeadDetailView(r.Context(), rec)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	detailHref := routePath(app, nameLeadDetail, itoa64(id))
	crumbs := []fragments.Crumb{
		{Label: "Leads", Href: routePath(app, nameActiveLeadsList)},
		{Label: rec.DisplayName},
	}
	renderPage(app, w, r, http.StatusOK, d.page(rec.DisplayName, crumbs, d.leadDetailSidebar("Lead: "+rec.DisplayName, detailHref, rec.Status), fragments.LeadDetailPage(v), false))
}

func convertedLeadDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	convID, err := parsePathID(r, "id")
	if err != nil {
		http.Redirect(w, r, routePath(app, nameLeadsList), http.StatusSeeOther)
		return
	}
	leadID, err := resolveLeadIDByConvertedID(r.Context(), d.pool, convID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, leadID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	v, err := d.buildLeadDetailView(r.Context(), rec)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	detailHref := routePath(app, nameConvertedLeadDetail, itoa64(convID))
	crumbs := []fragments.Crumb{
		{Label: "Leads", Href: routePath(app, nameConvertedLeadsList)},
		{Label: rec.DisplayName},
	}
	renderPage(app, w, r, http.StatusOK, d.page("Converted: "+rec.DisplayName, crumbs, d.leadDetailSidebar("Converted lead: "+rec.DisplayName, detailHref, rec.Status), fragments.LeadDetailPage(v), false))
}

func failedLeadDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	failID, err := parsePathID(r, "id")
	if err != nil {
		http.Redirect(w, r, routePath(app, nameLeadsList), http.StatusSeeOther)
		return
	}
	leadID, err := resolveLeadIDByFailedID(r.Context(), d.pool, failID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, leadID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	v, err := d.buildLeadDetailView(r.Context(), rec)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	detailHref := routePath(app, nameFailedLeadDetail, itoa64(failID))
	crumbs := []fragments.Crumb{
		{Label: "Leads", Href: routePath(app, nameFailedLeadsList)},
		{Label: rec.DisplayName},
	}
	renderPage(app, w, r, http.StatusOK, d.page("Failed: "+rec.DisplayName, crumbs, d.leadDetailSidebar("Failed lead: "+rec.DisplayName, detailHref, rec.Status), fragments.LeadDetailPage(v), false))
}

func (d deps) leadReturnHref(rec LeadRecord) string {
	if rec.Status == LeadStatusConverted && rec.ConvertedID > 0 {
		return routePath(d.app, nameConvertedLeadDetail, itoa64(rec.ConvertedID))
	}
	if rec.Status == LeadStatusFailed && rec.FailedID > 0 {
		return routePath(d.app, nameFailedLeadDetail, itoa64(rec.FailedID))
	}
	return routePath(d.app, nameLeadDetail, itoa64(rec.ID))
}

func leadEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead id"})
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	var src, notes, expected string
	if rec.Source != nil {
		src = *rec.Source
	}
	if rec.Notes != nil {
		notes = *rec.Notes
	}
	if rec.OrderExpectedDate != nil {
		expected = rec.OrderExpectedDate.Format("2006-01-02")
	}
	var assignedID string
	if rec.AssignedToID != nil && *rec.AssignedToID > 0 {
		assignedID = itoa64(*rec.AssignedToID)
	}
	retHref := d.leadReturnHref(rec)
	var deleteHref string
	if rec.Status == LeadStatusActive {
		deleteHref = routePath(app, nameLeadDelete, itoa64(rec.ID))
	}
	v := fragments.LeadFormView{
		Title:                   "Edit lead",
		Action:                  routePath(app, nameLeadEditSubmit, itoa64(rec.ID)),
		Submit:                  "Save",
		DeleteHref:              deleteHref,
		TransactingPartyID:      itoa64(rec.TransactingPartyID),
		TransactingPartyDisplay: rec.DisplayName,
		TransactingPartyHref:    d.customerPickerHref(),
		Source:                  src,
		SourceChoices:           leadSourceOptions(src),
		TagsJSON:                encodeManyToManyItems(rec.Tags),
		TagsHref:                d.tagPickerHref(),
		TagsCreateHref:          d.tagCreateHref(),
		TagsSelectedHref:        d.tagSelectedHref(),
		SalespersonID:           assignedID,
		SalespersonDisplay:      rec.AssignedToName,
		SalespersonHref:         d.userPickerHref("assigned_to"),
		OrderExpectedDate:       expected,
		Notes:                   notes,
		Reason:                  rec.FailedReason,
		ShowReason:              rec.Status == LeadStatusFailed,
	}
	crumbs := []fragments.Crumb{
		{Label: "Leads", Href: routePath(app, nameLeadsList)},
		{Label: rec.DisplayName, Href: retHref},
		{Label: "Edit"},
	}
	renderPage(app, w, r, http.StatusOK, d.page("Edit "+rec.DisplayName, crumbs, d.leadDetailSidebar("Lead: "+rec.DisplayName, retHref, rec.Status), fragments.LeadForm(v), true))
}

func leadEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead id"})
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	retHref := d.leadReturnHref(rec)
	vals := requestValues(r)
	input, formView, err := d.parseLeadForm(r.Context(), vals, id, rec.Status == LeadStatusFailed)
	if err == nil {
		err = requireExistingCustomerFromBus(app, r.Context(), input.TransactingPartyID)
	}
	if err == nil {
		_, err = updateLead(r.Context(), d.pool, id, input)
	}
	if err == nil && rec.Status == LeadStatusFailed {
		reason := vals.Get("reason")
		err = updateFailedReason(r.Context(), d.pool, id, &reason)
	}
	if err != nil {
		formView.Title = "Edit lead"
		formView.Action = routePath(app, nameLeadEditSubmit, itoa64(id))
		formView.Submit = "Save"
		formView.Cancel = retHref
		if rec.Status == LeadStatusActive {
			formView.DeleteHref = routePath(app, nameLeadDelete, itoa64(id))
		}
		formView.Error = err.Error()
		crumbs := []fragments.Crumb{
			{Label: "Leads", Href: routePath(app, nameLeadsList)},
			{Label: rec.DisplayName, Href: retHref},
			{Label: "Edit"},
		}
		renderPage(app, w, r, statusFor(err), d.page("Edit "+rec.DisplayName, crumbs, d.leadDetailSidebar("Lead: "+rec.DisplayName, retHref, rec.Status), fragments.LeadForm(formView), false))
		return
	}
	http.Redirect(w, r, retHref, http.StatusSeeOther)
}

func leadDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead id"})
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	retHref := d.leadReturnHref(rec)
	v := fragments.DeleteView{
		Title:   "Delete lead",
		Action:  routePath(app, nameLeadDeleteSubmit, itoa64(id)),
		Cancel:  retHref,
		Message: "Are you sure you want to delete this lead?",
	}
	crumbs := []fragments.Crumb{
		{Label: "Leads", Href: routePath(app, nameLeadsList)},
		{Label: rec.DisplayName, Href: retHref},
		{Label: "Delete"},
	}
	renderPage(app, w, r, http.StatusOK, d.page("Delete "+rec.DisplayName, crumbs, d.leadDetailSidebar("Lead: "+rec.DisplayName, retHref, rec.Status), fragments.DeleteConfirm(v), true))
}

func leadDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead id"})
		return
	}
	if err := deleteLead(r.Context(), d.pool, id); err != nil {
		v := fragments.DeleteView{
			Title:   "Delete lead",
			Action:  routePath(app, nameLeadDeleteSubmit, itoa64(id)),
			Cancel:  routePath(app, nameLeadDetail, itoa64(id)),
			Message: "Are you sure you want to delete this lead?",
			Error:   err.Error(),
		}
		crumbs := []fragments.Crumb{{Label: "Leads", Href: routePath(app, nameLeadsList)}, {Label: "Delete"}}
		renderPage(app, w, r, statusFor(err), d.page("Delete lead", crumbs, d.crmSidebar("leads"), fragments.DeleteConfirm(v), false))
		return
	}
	http.Redirect(w, r, routePath(app, nameLeadsList), http.StatusSeeOther)
}

func leadConvertForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead id"})
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	retHref := d.leadReturnHref(rec)
	v := fragments.ConvertLeadView{
		Title:  "Convert lead",
		Action: routePath(app, nameLeadConvertSubmit, itoa64(id)),
		Cancel: retHref,
	}
	crumbs := []fragments.Crumb{
		{Label: "Leads", Href: routePath(app, nameLeadsList)},
		{Label: rec.DisplayName, Href: retHref},
		{Label: "Convert"},
	}
	renderPage(app, w, r, http.StatusOK, d.page("Convert "+rec.DisplayName, crumbs, d.leadDetailSidebar("Lead: "+rec.DisplayName, retHref, rec.Status), fragments.ConvertLeadForm(v), true))
}

func leadConvertSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead id"})
		return
	}
	convID, err := convertLead(r.Context(), d.pool, id)
	if err != nil {
		v := fragments.ConvertLeadView{
			Title:  "Convert lead",
			Action: routePath(app, nameLeadConvertSubmit, itoa64(id)),
			Cancel: routePath(app, nameLeadDetail, itoa64(id)),
			Error:  err.Error(),
		}
		crumbs := []fragments.Crumb{{Label: "Leads", Href: routePath(app, nameLeadsList)}, {Label: "Convert"}}
		renderPage(app, w, r, statusFor(err), d.page("Convert lead", crumbs, d.crmSidebar("leads"), fragments.ConvertLeadForm(v), false))
		return
	}
	http.Redirect(w, r, routePath(app, nameConvertedLeadDetail, itoa64(convID)), http.StatusSeeOther)
}

func leadFailForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead id"})
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	retHref := d.leadReturnHref(rec)
	v := fragments.FailLeadView{
		Title:  "Mark lead failed",
		Action: routePath(app, nameLeadFailSubmit, itoa64(id)),
		Cancel: retHref,
	}
	crumbs := []fragments.Crumb{
		{Label: "Leads", Href: routePath(app, nameLeadsList)},
		{Label: rec.DisplayName, Href: retHref},
		{Label: "Mark failed"},
	}
	renderPage(app, w, r, http.StatusOK, d.page("Mark failed: "+rec.DisplayName, crumbs, d.leadDetailSidebar("Lead: "+rec.DisplayName, retHref, rec.Status), fragments.FailLeadForm(v), true))
}

func leadFailSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead id"})
		return
	}
	vals := requestValues(r)
	reason := vals.Get("reason")
	failID, err := failLead(r.Context(), d.pool, id, &reason)
	if err != nil {
		v := fragments.FailLeadView{
			Title:  "Mark lead failed",
			Action: routePath(app, nameLeadFailSubmit, itoa64(id)),
			Cancel: routePath(app, nameLeadDetail, itoa64(id)),
			Reason: reason,
			Error:  err.Error(),
		}
		crumbs := []fragments.Crumb{{Label: "Leads", Href: routePath(app, nameLeadsList)}, {Label: "Mark failed"}}
		renderPage(app, w, r, statusFor(err), d.page("Mark lead failed", crumbs, d.crmSidebar("leads"), fragments.FailLeadForm(v), false))
		return
	}
	http.Redirect(w, r, routePath(app, nameFailedLeadDetail, itoa64(failID)), http.StatusSeeOther)
}

func convertedLeadReactivateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	convID, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid converted lead id"})
		return
	}
	leadID, err := resolveLeadIDByConvertedID(r.Context(), d.pool, convID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := reactivateLead(r.Context(), d.pool, leadID); err != nil {
		d.fail(w, r, err)
		return
	}
	http.Redirect(w, r, routePath(app, nameLeadDetail, itoa64(leadID)), http.StatusSeeOther)
}

func failedLeadReactivateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	failID, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid failed lead id"})
		return
	}
	leadID, err := resolveLeadIDByFailedID(r.Context(), d.pool, failID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := reactivateLead(r.Context(), d.pool, leadID); err != nil {
		d.fail(w, r, err)
		return
	}
	http.Redirect(w, r, routePath(app, nameLeadDetail, itoa64(leadID)), http.StatusSeeOther)
}

// LeadTag handlers

func leadTagsListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	model, err := LeadTagModel(app)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sortCol := strings.TrimSpace(vals.Get("sort"))
	pageNum := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	colParam := strings.TrimSpace(vals.Get("columns"))
	cols, enabled, _ := webcomponents.ParseColumns(colParam, leadTagColumnSpecs)

	tags, total, err := listLeadTags(r.Context(), d.pool, model, q, sortCol, pageNum, pageSize)
	var listErr string
	if err != nil {
		if valErr, ok := errors.AsType[ValidationError](err); ok {
			listErr = valErr.Message
		} else {
			d.fail(w, r, err)
			return
		}
	}

	rows := make([]fragments.LeadTagRow, 0, len(tags))
	for _, t := range tags {
		rows = append(rows, fragments.LeadTagRow{
			ID:         t.ID,
			IDText:     itoa64(t.ID),
			Name:       t.Name,
			Color:      t.Color,
			Href:       routePath(app, nameLeadTagDetail, itoa64(t.ID)),
			EditHref:   routePath(app, nameLeadTagEdit, itoa64(t.ID)),
			DeleteHref: routePath(app, nameLeadTagDelete, itoa64(t.ID)),
		})
	}
	pages := totalPages(total, pageSize)
	baseHref := routePath(app, nameLeadTagsList)
	extra := url.Values{}
	if q != "" {
		extra.Set("q", q)
	}
	if sortCol != "" {
		extra.Set("sort", sortCol)
	}
	if colParam != "" {
		extra.Set("columns", colParam)
	}
	if pageSize != defaultPageSize {
		extra.Set("page_size", strconv.Itoa(pageSize))
	}
	var prevHref, nextHref string
	if pageNum > 1 {
		prevHref = buildPageURL(baseHref, extra, pageNum-1)
	}
	if pageNum < pages {
		nextHref = buildPageURL(baseHref, extra, pageNum+1)
	}
	schema, _ := model.LuceneSchema()
	v := fragments.LeadTagListView{
		Title:      model.Title(),
		Action:     baseHref,
		Query:      q,
		Sort:       sortCol,
		Schema:     schema,
		Error:      listErr,
		Columns:    cols,
		Enabled:    enabled,
		CreateHref: routePath(app, nameLeadTagCreate),
		NameHref:   buildSortURL(baseHref, extra, "Name", sortCol),
		Rows:       rows,
		Page:       pageNum,
		Pages:      pages,
		PageSize:   pageSize,
		PrevHref:   prevHref,
		NextHref:   nextHref,
	}
	crumbs := []fragments.Crumb{{Label: "Tags"}}
	renderPage(app, w, r, http.StatusOK, d.page("Lead tags", crumbs, d.crmSidebar("tags"), fragments.LeadTagListPage(v), false))
}

func leadTagsSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	model, err := LeadTagModel(app)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	forID := strings.TrimSpace(vals.Get("for"))
	multi := vals.Get("multi") != "0" // lead tags picker is multi-select by default
	pageNum := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	colParam := strings.TrimSpace(vals.Get("columns"))
	cols, enabled, _ := webcomponents.ParseColumns(colParam, leadTagColumnSpecs)

	tags, total, err := listLeadTags(r.Context(), d.pool, model, q, "", pageNum, pageSize)
	var listErr string
	if err != nil {
		if valErr, ok := errors.AsType[ValidationError](err); ok {
			listErr = valErr.Message
		} else {
			d.fail(w, r, err)
			return
		}
	}

	rows := make([]fragments.LeadTagRow, 0, len(tags))
	for _, t := range tags {
		rows = append(rows, fragments.LeadTagRow{
			ID:     t.ID,
			IDText: itoa64(t.ID),
			Name:   t.Name,
			Color:  t.Color,
		})
	}
	pages := totalPages(total, pageSize)
	baseHref := routePath(app, nameLeadTagsSelect)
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
	if colParam != "" {
		extra.Set("columns", colParam)
	}
	if pageSize != defaultPageSize {
		extra.Set("page_size", strconv.Itoa(pageSize))
	}
	var prevHref, nextHref string
	if pageNum > 1 {
		prevHref = buildPageURL(baseHref, extra, pageNum-1)
	}
	if pageNum < pages {
		nextHref = buildPageURL(baseHref, extra, pageNum+1)
	}
	schema, _ := model.LuceneSchema()
	createHref := webcomponents.AppendQuery(routePath(app, nameLeadTagCreate), "for", webcomponents.SanitizeForID(forID))
	v := fragments.LeadTagPickerView{
		Title:      model.Title(),
		Action:     baseHref,
		ForID:      forID,
		Multi:      multi,
		Query:      q,
		Schema:     schema,
		Error:      listErr,
		Columns:    cols,
		Enabled:    enabled,
		CreateHref: createHref,
		Rows:       rows,
		Page:       pageNum,
		Pages:      pages,
		PageSize:   pageSize,
		PrevHref:   prevHref,
		NextHref:   nextHref,
	}
	crumbs := []fragments.Crumb{{Label: "Select tags"}}
	renderPage(app, w, r, http.StatusOK, d.page("Select tags", crumbs, d.crmSidebar("tags"), fragments.LeadTagPickerPage(v), true))
}

// leadTagSelectedColumns are the columns of the selected-tags table on the lead form.
var leadTagSelectedColumns = []webcomponents.SelectedColumn{
	{Key: "name", Label: "Name", Sortable: true},
	{Key: "color", Label: "Color", Sortable: true},
}

// leadTagsSelectedPage renders one page of the tags currently selected on the lead form.
// The form's tags input sends the selected ids with every sort, page or page-size change.
func leadTagsSelectedPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	q := webcomponents.ParseSelectedLines(r, leadTagSelectedColumns)
	tags, total, err := listLeadTagsByIDs(r.Context(), d.pool, q.Int64IDs(), q.Sort, q.Page, q.PageSize)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	rows := make([]webcomponents.SelectedRow, 0, len(tags))
	for _, t := range tags {
		rows = append(rows, webcomponents.SelectedRow{Key: itoa64(t.ID), Cells: []string{t.Name, t.Color}})
	}
	webcomponents.WriteSelectedLines(app, w, r, webcomponents.SelectedLinesView{
		ID:           "tags",
		Action:       routePath(app, nameLeadTagsSelected),
		Columns:      leadTagSelectedColumns,
		ColumnsQuery: q.Columns,
		Rows:         rows,
		Sort:         q.Sort,
		Page:         min(q.Page, totalPages(total, q.PageSize)),
		PageSize:     q.PageSize,
		Total:        total,
		Empty:        "No tags selected.",
		ReadOnly:     q.ReadOnly,
	})
}

func leadTagCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	v := fragments.LeadTagFormView{
		Title:  "New lead tag",
		Action: webcomponents.WithFor(routePath(app, nameLeadTagCreateSubmit), r),
		Submit: "Create",
		Cancel: routePath(app, nameLeadTagsList),
		Name:   webcomponents.PrefilledName("", r),
		Color:  RandomTagColor(),
	}
	crumbs := []fragments.Crumb{
		{Label: "Tags", Href: routePath(app, nameLeadTagsList)},
		{Label: "New"},
	}
	renderPage(app, w, r, http.StatusOK, d.page("New lead tag", crumbs, d.crmSidebar("tags"), fragments.LeadTagForm(v), true))
}

func leadTagCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	vals := requestValues(r)
	name := vals.Get("name")
	color := vals.Get("color")
	action := webcomponents.WithFor(routePath(app, nameLeadTagCreateSubmit), r)

	tag, err := createLeadTag(r.Context(), d.pool, name, color)
	if err != nil {
		v := fragments.LeadTagFormView{
			Title:  "New lead tag",
			Action: action,
			Submit: "Create",
			Cancel: routePath(app, nameLeadTagsList),
			Name:   name,
			Color:  color,
			Error:  err.Error(),
		}
		crumbs := []fragments.Crumb{
			{Label: "Tags", Href: routePath(app, nameLeadTagsList)},
			{Label: "New"},
		}
		renderPage(app, w, r, statusFor(err), d.page("New lead tag", crumbs, d.crmSidebar("tags"), fragments.LeadTagForm(v), false))
		return
	}
	extra := map[string]string{}
	if color != "" {
		extra["color"] = color
	}
	webcomponents.FinishFkeyOrRedirect(w, r, itoa64(tag.ID), tag.Name, routePath(app, nameLeadTagDetail, itoa64(tag.ID)), extra)
}

func leadTagDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		http.Redirect(w, r, routePath(app, nameLeadTagsList), http.StatusSeeOther)
		return
	}
	tag, err := getLeadTag(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	vals := requestValues(r)
	baseHref := routePath(app, nameLeadTagDetail, itoa64(tag.ID))
	tv, err := d.buildLeadTableView(r.Context(), "Leads", baseHref, "", tag.ID, vals)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	v := fragments.LeadTagDetailView{
		ID:       tag.ID,
		Name:     tag.Name,
		Color:    tag.Color,
		EditHref: routePath(app, nameLeadTagEdit, itoa64(tag.ID)),
		Leads:    tv,
	}
	crumbs := []fragments.Crumb{
		{Label: "Tags", Href: routePath(app, nameLeadTagsList)},
		{Label: tag.Name},
	}
	renderPage(app, w, r, http.StatusOK, d.page(tag.Name, crumbs, d.tagDetailSidebar(tag), fragments.LeadTagDetailPage(v), false))
}

func leadTagEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead tag id"})
		return
	}
	tag, err := getLeadTag(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	detailHref := routePath(app, nameLeadTagDetail, itoa64(tag.ID))
	v := fragments.LeadTagFormView{
		Title:      "Edit lead tag",
		Action:     routePath(app, nameLeadTagEditSubmit, itoa64(tag.ID)),
		Submit:     "Save",
		DeleteHref: routePath(app, nameLeadTagDelete, itoa64(tag.ID)),
		Name:       tag.Name,
		Color:      tag.Color,
	}
	crumbs := []fragments.Crumb{
		{Label: "Tags", Href: routePath(app, nameLeadTagsList)},
		{Label: tag.Name, Href: detailHref},
		{Label: "Edit"},
	}
	renderPage(app, w, r, http.StatusOK, d.page("Edit "+tag.Name, crumbs, d.tagDetailSidebar(tag), fragments.LeadTagForm(v), true))
}

func leadTagEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead tag id"})
		return
	}
	vals := requestValues(r)
	name := vals.Get("name")
	color := vals.Get("color")
	detailHref := routePath(app, nameLeadTagDetail, itoa64(id))

	if _, err := updateLeadTag(r.Context(), d.pool, id, name, color); err != nil {
		v := fragments.LeadTagFormView{
			Title:      "Edit lead tag",
			Action:     routePath(app, nameLeadTagEditSubmit, itoa64(id)),
			Submit:     "Save",
			DeleteHref: routePath(app, nameLeadTagDelete, itoa64(id)),
			Name:       name,
			Color:      color,
			Error:      err.Error(),
		}
		crumbs := []fragments.Crumb{
			{Label: "Tags", Href: routePath(app, nameLeadTagsList)},
			{Label: "Edit"},
		}
		renderPage(app, w, r, statusFor(err), d.page("Edit lead tag", crumbs, d.crmSidebar("tags"), fragments.LeadTagForm(v), false))
		return
	}
	http.Redirect(w, r, detailHref, http.StatusSeeOther)
}

func leadTagDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead tag id"})
		return
	}
	tag, err := getLeadTag(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	detailHref := routePath(app, nameLeadTagDetail, itoa64(tag.ID))
	v := fragments.DeleteView{
		Title:   "Delete lead tag",
		Action:  routePath(app, nameLeadTagDeleteSubmit, itoa64(tag.ID)),
		Cancel:  detailHref,
		Message: "Are you sure you want to delete this lead tag?",
	}
	crumbs := []fragments.Crumb{
		{Label: "Tags", Href: routePath(app, nameLeadTagsList)},
		{Label: tag.Name, Href: detailHref},
		{Label: "Delete"},
	}
	renderPage(app, w, r, http.StatusOK, d.page("Delete "+tag.Name, crumbs, d.tagDetailSidebar(tag), fragments.DeleteConfirm(v), true))
}

func leadTagDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead tag id"})
		return
	}
	if err := deleteLeadTag(r.Context(), d.pool, id); err != nil {
		v := fragments.DeleteView{
			Title:   "Delete lead tag",
			Action:  routePath(app, nameLeadTagDeleteSubmit, itoa64(id)),
			Cancel:  routePath(app, nameLeadTagDetail, itoa64(id)),
			Message: "Are you sure you want to delete this lead tag?",
			Error:   err.Error(),
		}
		crumbs := []fragments.Crumb{{Label: "Tags", Href: routePath(app, nameLeadTagsList)}, {Label: "Delete"}}
		renderPage(app, w, r, statusFor(err), d.page("Delete lead tag", crumbs, d.crmSidebar("tags"), fragments.DeleteConfirm(v), false))
		return
	}
	http.Redirect(w, r, routePath(app, nameLeadTagsList), http.StatusSeeOther)
}

// LeadUpdate handlers

func parseDatetimeLocal(raw string, loc *time.Location) (time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, false
	}
	if loc == nil {
		loc = time.UTC
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, trimmed, loc); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func leadUpdateAddSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	leadID, err := parsePathID(r, "lead_id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead id"})
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, leadID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	retHref := d.leadReturnHref(rec)
	vals := requestValues(r)
	dt, okDT := parseDatetimeLocal(vals.Get("datetime"), usersLib.Location(app, r.Context()))
	desc := strings.TrimSpace(vals.Get("description"))
	if desc == "" {
		d.fail(w, r, ValidationError{Message: "description is required"})
		return
	}
	if !okDT {
		dt = time.Now().UTC()
	}
	if _, err := createLeadUpdate(r.Context(), d.pool, LeadUpdateWrite{
		LeadID:      leadID,
		CreatedByID: d.actor.UserID,
		Datetime:    dt,
		Description: desc,
	}); err != nil {
		d.fail(w, r, err)
		return
	}
	http.Redirect(w, r, retHref, http.StatusSeeOther)
}

func leadUpdateDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead update id"})
		return
	}
	u, err := getLeadUpdate(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, u.LeadID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	retHref := d.leadReturnHref(rec)
	names := lookupUserNames(r.Context(), d.pool, []int64{u.CreatedByID})
	v := fragments.LeadUpdateDetailView{
		ID:          u.ID,
		LeadID:      u.LeadID,
		LeadName:    rec.DisplayName,
		LeadHref:    retHref,
		CreatedBy:   names[u.CreatedByID],
		Datetime:    u.Datetime.In(usersLib.Location(app, r.Context())).Format("2006-01-02 15:04 MST"),
		Description: u.Description,
		EditHref:    routePath(app, nameLeadUpdateEdit, itoa64(u.ID)),
	}
	crumbs := []fragments.Crumb{
		{Label: "Leads", Href: routePath(app, nameLeadsList)},
		{Label: rec.DisplayName, Href: retHref},
		{Label: "Update"},
	}
	renderPage(app, w, r, http.StatusOK, d.page("Lead update", crumbs, d.leadDetailSidebar("Lead: "+rec.DisplayName, retHref, rec.Status), fragments.LeadUpdateDetailPage(v), false))
}

func leadUpdateEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead update id"})
		return
	}
	u, err := getLeadUpdate(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, u.LeadID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	retHref := d.leadReturnHref(rec)
	names := lookupUserNames(r.Context(), d.pool, []int64{u.CreatedByID})
	v := fragments.LeadUpdateFormView{
		Title:            "Edit update",
		Action:           routePath(app, nameLeadUpdateEditSubmit, itoa64(u.ID)),
		Submit:           "Save",
		DeleteHref:       routePath(app, nameLeadUpdateDelete, itoa64(u.ID)),
		CreatedByID:      itoa64(u.CreatedByID),
		CreatedByDisplay: names[u.CreatedByID],
		CreatedByHref:    d.userPickerHref("created_by"),
		Datetime:         u.Datetime.In(usersLib.Location(app, r.Context())).Format("2006-01-02T15:04"),
		Description:      u.Description,
	}
	crumbs := []fragments.Crumb{
		{Label: "Leads", Href: routePath(app, nameLeadsList)},
		{Label: rec.DisplayName, Href: retHref},
		{Label: "Edit update"},
	}
	renderPage(app, w, r, http.StatusOK, d.page("Edit update", crumbs, d.leadDetailSidebar("Lead: "+rec.DisplayName, retHref, rec.Status), fragments.LeadUpdateForm(v), true))
}

func leadUpdateEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead update id"})
		return
	}
	existing, err := getLeadUpdate(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, existing.LeadID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	retHref := d.leadReturnHref(rec)
	vals := requestValues(r)

	createdByID, _ := strconv.ParseInt(strings.TrimSpace(vals.Get("created_by_id")), 10, 64)
	if createdByID <= 0 {
		createdByID = existing.CreatedByID
	}
	dtRaw := strings.TrimSpace(vals.Get("datetime"))
	desc := vals.Get("description")

	var formErr error
	if !userExists(r.Context(), d.pool, createdByID) {
		formErr = ValidationError{Message: "created by is required"}
	} else if strings.TrimSpace(desc) == "" {
		formErr = ValidationError{Message: "description is required"}
	} else {
		dt, okDT := parseDatetimeLocal(dtRaw, usersLib.Location(app, r.Context()))
		if !okDT {
			formErr = ValidationError{Message: "invalid date & time"}
		} else {
			_, formErr = updateLeadUpdate(r.Context(), d.pool, id, LeadUpdateWrite{
				LeadID:      existing.LeadID,
				CreatedByID: createdByID,
				Datetime:    dt,
				Description: desc,
			})
		}
	}

	if formErr != nil {
		names := lookupUserNames(r.Context(), d.pool, []int64{createdByID})
		v := fragments.LeadUpdateFormView{
			Title:            "Edit update",
			Action:           routePath(app, nameLeadUpdateEditSubmit, itoa64(id)),
			Submit:           "Save",
			DeleteHref:       routePath(app, nameLeadUpdateDelete, itoa64(id)),
			CreatedByID:      itoa64(createdByID),
			CreatedByDisplay: names[createdByID],
			CreatedByHref:    d.userPickerHref("created_by"),
			Datetime:         dtRaw,
			Description:      desc,
			Error:            formErr.Error(),
		}
		crumbs := []fragments.Crumb{
			{Label: "Leads", Href: routePath(app, nameLeadsList)},
			{Label: rec.DisplayName, Href: retHref},
			{Label: "Edit update"},
		}
		renderPage(app, w, r, statusFor(formErr), d.page("Edit update", crumbs, d.leadDetailSidebar("Lead: "+rec.DisplayName, retHref, rec.Status), fragments.LeadUpdateForm(v), false))
		return
	}
	http.Redirect(w, r, retHref, http.StatusSeeOther)
}

func leadUpdateDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead update id"})
		return
	}
	u, err := getLeadUpdate(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	rec, err := getLeadRecord(app, r.Context(), d.pool, u.LeadID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	retHref := d.leadReturnHref(rec)
	v := fragments.DeleteView{
		Title:   "Delete update",
		Action:  routePath(app, nameLeadUpdateDeleteSubmit, itoa64(id)),
		Cancel:  retHref,
		Message: "Are you sure you want to delete this update?",
	}
	crumbs := []fragments.Crumb{
		{Label: "Leads", Href: routePath(app, nameLeadsList)},
		{Label: rec.DisplayName, Href: retHref},
		{Label: "Delete update"},
	}
	renderPage(app, w, r, http.StatusOK, d.page("Delete update", crumbs, d.leadDetailSidebar("Lead: "+rec.DisplayName, retHref, rec.Status), fragments.DeleteConfirm(v), true))
}

func leadUpdateDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id, err := parsePathID(r, "id")
	if err != nil {
		d.fail(w, r, ValidationError{Message: "invalid lead update id"})
		return
	}
	u, err := getLeadUpdate(r.Context(), d.pool, id)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := deleteLeadUpdate(r.Context(), d.pool, id); err != nil {
		v := fragments.DeleteView{
			Title:   "Delete update",
			Action:  routePath(app, nameLeadUpdateDeleteSubmit, itoa64(id)),
			Cancel:  routePath(app, nameLeadDetail, itoa64(u.LeadID)),
			Message: "Are you sure you want to delete this update?",
			Error:   err.Error(),
		}
		crumbs := []fragments.Crumb{{Label: "Leads", Href: routePath(app, nameLeadsList)}, {Label: "Delete update"}}
		renderPage(app, w, r, statusFor(err), d.page("Delete update", crumbs, d.crmSidebar("leads"), fragments.DeleteConfirm(v), false))
		return
	}
	http.Redirect(w, r, routePath(app, nameLeadDetail, itoa64(u.LeadID)), http.StatusSeeOther)
}

// Helpers

func leadSourceOptions(selected string) []fragments.SelectOption {
	opts := make([]fragments.SelectOption, 0, len(LeadSourceChoices)+1)
	opts = append(opts, fragments.SelectOption{Value: "", Label: "—", Selected: selected == ""})
	for _, c := range LeadSourceChoices {
		opts = append(opts, fragments.SelectOption{
			Value:    c.Value,
			Label:    c.Label,
			Selected: selected == c.Value,
		})
	}
	return opts
}

func parsePathID(r *http.Request, param string) (int64, error) {
	raw := strings.TrimSpace(r.PathValue(param))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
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

func parseIDSlice(raw []string) []int64 {
	var ids []int64
	for _, item := range raw {
		for part := range strings.SplitSeq(item, ",") {
			if n, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && n > 0 {
				ids = append(ids, n)
			}
		}
	}
	return ids
}

func totalPages(total int64, pageSize int) int {
	if total <= 0 || pageSize <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

func buildPageURL(baseHref string, extra url.Values, page int) string {
	u, err := url.Parse(baseHref)
	if err != nil {
		return baseHref
	}
	q := url.Values{}
	for k, vs := range extra {
		q[k] = append([]string(nil), vs...)
	}
	q.Set("page", strconv.Itoa(page))
	u.RawQuery = q.Encode()
	return u.String()
}

func buildSortURL(baseHref string, extra url.Values, col, currentSort string) string {
	u, err := url.Parse(baseHref)
	if err != nil {
		return baseHref
	}
	q := url.Values{}
	for k, vs := range extra {
		q[k] = append([]string(nil), vs...)
	}
	nextSort := col
	if strings.EqualFold(currentSort, col) {
		nextSort = "-" + col
	}
	q.Set("sort", nextSort)
	q.Del("page")
	u.RawQuery = q.Encode()
	return u.String()
}

func itoa64(v int64) string {
	return strconv.FormatInt(v, 10)
}

func itoa64IfPos(v int64) string {
	if v <= 0 {
		return ""
	}
	return strconv.FormatInt(v, 10)
}

func requestValues(r *http.Request) url.Values {
	vals := url.Values{}
	for k, vs := range r.URL.Query() {
		vals[k] = append([]string(nil), vs...)
	}
	if r.Method == http.MethodGet || r.Body == nil {
		return vals
	}
	ct := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(ct)
	if err == nil && strings.HasPrefix(mediaType, "multipart/") {
		if boundary := params["boundary"]; boundary != "" {
			mr := multipart.NewReader(io.LimitReader(r.Body, 4<<20), boundary)
			for {
				part, err := mr.NextPart()
				if err != nil {
					break
				}
				name := part.FormName()
				if name != "" {
					data, _ := io.ReadAll(io.LimitReader(part, 1<<20))
					vals.Add(name, string(data))
				}
				_ = part.Close()
			}
			return vals
		}
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return vals
	}
	if parsed, err := url.ParseQuery(string(body)); err == nil {
		for k, vs := range parsed {
			vals[k] = append(vals[k], vs...)
		}
	}
	return vals
}

var _ = pgdb.Model{}

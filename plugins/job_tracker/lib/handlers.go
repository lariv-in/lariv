package lib

import (
	"errors"
	"io"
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
	"github.com/lariv-in/lariv/plugins/job_tracker/lib/fragments"
)

func jobsListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	jobs, err := listJobs(r.Context(), pool, vals.Get("q"))
	if err != nil {
		serverError(w, err)
		return
	}
	rows := make([]fragments.JobRow, 0, len(jobs))
	for _, job := range jobs {
		rows = append(rows, fragments.JobRow{
			Name:      job.Name,
			Customer:  transactingPartyLabel(app, r, job.TransactingPartyID),
			CreatedAt: formatTime(job.CreatedAt),
			Href:      routePath(app, nameJobDetail, strconv.FormatInt(job.ID, 10)),
		})
	}
	view := fragments.JobTableView{
		Action:     routePath(app, nameJobsList),
		Query:      vals.Get("q"),
		CreateHref: routePath(app, nameJobCreate),
		Rows:       rows,
	}
	renderPage(app, w, r, http.StatusOK, shell(app, "Jobs", listCrumbs(app), "", fragments.JobTable(view), false))
}

func jobCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, http.StatusOK, shell(app, "New job", listCrumbs(app), "", fragments.JobForm(blankJobForm(app, "New job", routePath(app, nameJobCreate), "")), true))
}

func jobCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	input, formErr := jobWriteFrom(app, r, actor.UserID)
	if formErr != nil {
		var validation ValidationError
		if !errors.As(formErr, &validation) {
			serverError(w, formErr)
			return
		}
		view := jobFormFromRequest(app, r, "New job", routePath(app, nameJobCreate), validation.Message)
		renderPage(app, w, r, http.StatusUnprocessableEntity, shell(app, "New job", listCrumbs(app), "", fragments.JobForm(view), false))
		return
	}
	job, err := createJob(r.Context(), pool, input)
	if err != nil {
		writeFormError(app, w, r, "New job", routePath(app, nameJobCreate), err)
		return
	}
	http.Redirect(w, r, routePath(app, nameJobDetail, strconv.FormatInt(job.ID, 10)), http.StatusSeeOther)
}

func jobDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderJobDetail(app, w, r, "")
}

func jobEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, job, ok := loadJobOrMissing(app, w, r)
	if !ok {
		return
	}
	_ = pool
	view := jobFormView(app, r, job, "Edit job", routePath(app, nameJobEdit, strconv.FormatInt(job.ID, 10)), "")
	view.DeleteHref = routePath(app, nameJobDelete, strconv.FormatInt(job.ID, 10))
	page := shell(app, "Edit job", jobCrumbs(app, job), "overview", fragments.JobForm(view), true)
	page.Sidebar = jobSidebar(app, job, "overview")
	renderPage(app, w, r, http.StatusOK, page)
}

func jobEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, job, ok := loadJobOrMissing(app, w, r)
	if !ok {
		return
	}
	input, formErr := jobWriteFrom(app, r, job.CreatedByID)
	action := routePath(app, nameJobEdit, strconv.FormatInt(job.ID, 10))
	if formErr != nil {
		writeFormError(app, w, r, "Edit job", action, formErr)
		return
	}
	updated, err := updateJob(r.Context(), pool, job.ID, input)
	if err != nil {
		writeFormError(app, w, r, "Edit job", action, err)
		return
	}
	http.Redirect(w, r, routePath(app, nameJobDetail, strconv.FormatInt(updated.ID, 10)), http.StatusSeeOther)
}

func jobDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	_, job, ok := loadJobOrMissing(app, w, r)
	if !ok {
		return
	}
	id := strconv.FormatInt(job.ID, 10)
	view := fragments.DeleteView{
		Title:   "Delete job",
		Action:  routePath(app, nameJobDelete, id),
		Cancel:  routePath(app, nameJobDetail, id),
		Message: "Delete " + job.Name + "? Linked documents stay, with the job cleared.",
	}
	page := shell(app, "Delete job", jobCrumbs(app, job), "overview", fragments.ConfirmDelete(view), true)
	page.Sidebar = jobSidebar(app, job, "overview")
	renderPage(app, w, r, http.StatusOK, page)
}

func jobDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, job, ok := loadJobOrMissing(app, w, r)
	if !ok {
		return
	}
	if err := deleteJob(r.Context(), pool, job.ID); err != nil {
		status := statusFor(err)
		if status == http.StatusInternalServerError {
			serverError(w, err)
			return
		}
		id := strconv.FormatInt(job.ID, 10)
		view := fragments.DeleteView{
			Title:   "Delete job",
			Action:  routePath(app, nameJobDelete, id),
			Cancel:  routePath(app, nameJobDetail, id),
			Message: "Delete " + job.Name + "?",
			Error:   err.Error(),
		}
		renderPage(app, w, r, status, shell(app, "Delete job", jobCrumbs(app, job), "overview", fragments.ConfirmDelete(view), false))
		return
	}
	http.Redirect(w, r, routePath(app, nameJobsList), http.StatusSeeOther)
}

func jobLinkSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, job, ok := loadJobOrMissing(app, w, r)
	if !ok {
		return
	}
	vals := requestValues(r)
	kind, found := docKindByKey(vals.Get("kind"))
	if !found {
		renderJobDetail(app, w, r, "choose a document type")
		return
	}
	docID, err := strconv.ParseInt(strings.TrimSpace(vals.Get("document_id")), 10, 64)
	if err != nil || docID <= 0 {
		renderJobDetail(app, w, r, "document is required")
		return
	}
	if err := linkDocument(r.Context(), pool, job, kind, docID, actor.UserID); err != nil {
		if statusFor(err) == http.StatusInternalServerError {
			serverError(w, err)
			return
		}
		renderJobDetail(app, w, r, err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameJobDetail, strconv.FormatInt(job.ID, 10)), http.StatusSeeOther)
}

func jobUnlinkSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, job, ok := loadJobOrMissing(app, w, r)
	if !ok {
		return
	}
	vals := requestValues(r)
	kind, found := docKindByKey(vals.Get("kind"))
	if !found {
		renderJobDetail(app, w, r, "choose a document type")
		return
	}
	docID, err := strconv.ParseInt(strings.TrimSpace(vals.Get("document_id")), 10, 64)
	if err != nil || docID <= 0 {
		renderJobDetail(app, w, r, "document is required")
		return
	}
	if err := unlinkDocument(r.Context(), pool, job, kind, docID, actor.UserID); err != nil {
		if statusFor(err) == http.StatusInternalServerError {
			serverError(w, err)
			return
		}
		renderJobDetail(app, w, r, err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameJobDetail, strconv.FormatInt(job.ID, 10)), http.StatusSeeOther)
}

func renderJobDetail(app *core.App, w http.ResponseWriter, r *http.Request, linkError string) {
	pool, job, ok := loadJobOrMissing(app, w, r)
	if !ok {
		return
	}
	sections := make([]fragments.DocSection, 0, len(docKinds))
	for _, kind := range docKinds {
		docs, err := listLinked(r.Context(), pool, kind, job.ID)
		if err != nil {
			serverError(w, err)
			return
		}
		rows := make([]fragments.DocRow, 0, len(docs))
		for _, doc := range docs {
			id := strconv.FormatInt(doc.ID, 10)
			rows = append(rows, fragments.DocRow{
				Number:       doc.Number,
				When:         formatTime(doc.Datetime),
				Href:         ownerPath(app, kind.RouteOwner, kind.RouteName, id),
				UnlinkAction: routePath(app, nameJobUnlink, strconv.FormatInt(job.ID, 10)),
				Kind:         kind.Key,
				DocumentID:   id,
			})
		}
		sections = append(sections, fragments.DocSection{Title: kind.Label, Rows: rows})
	}
	id := strconv.FormatInt(job.ID, 10)
	name, href := customerDisplay(app, r, job.TransactingPartyID)
	remarks := ""
	if job.Remarks != nil {
		remarks = *job.Remarks
	}
	vals := requestValues(r)
	view := fragments.JobDetailView{
		Name:                 job.Name,
		Customer:             name,
		TransactingPartyHref: href,
		CreatedBy:            userName(r.Context(), pool, job.CreatedByID),
		CreatedAt:            formatTime(job.CreatedAt),
		Remarks:              remarks,
		EditHref:             routePath(app, nameJobEdit, id),
		DeleteHref:           routePath(app, nameJobDelete, id),
		LogsHref:             routePath(app, nameJobLogs, id),
		LinkAction:           routePath(app, nameJobLink, id),
		LinkError:            linkError,
		LinkKind:             vals.Get("kind"),
		LinkDocumentID:       vals.Get("document_id"),
		KindOptions:          kindOptions(vals.Get("kind")),
		Sections:             sections,
	}
	status := http.StatusOK
	if linkError != "" {
		status = http.StatusUnprocessableEntity
	}
	page := shell(app, job.Name, jobCrumbs(app, job), "overview", fragments.JobDetail(view), false)
	page.Sidebar = jobSidebar(app, job, "overview")
	renderPage(app, w, r, status, page)
}

func kindOptions(selected string) []fragments.SelectOption {
	if selected == "" {
		selected = docKinds[0].Key
	}
	out := make([]fragments.SelectOption, 0, len(docKinds))
	for _, kind := range docKinds {
		out = append(out, fragments.SelectOption{Value: kind.Key, Label: kind.Label, Selected: kind.Key == selected})
	}
	return out
}

func loadJobOrMissing(app *core.App, w http.ResponseWriter, r *http.Request) (*pgxpool.Pool, Job, bool) {
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return nil, Job{}, false
	}
	id, err := pathID(r, "id")
	if err != nil {
		renderMissing(app, w, r, err)
		return nil, Job{}, false
	}
	job, err := loadJob(r.Context(), pool, id)
	if err != nil {
		if statusFor(err) == http.StatusNotFound {
			renderMissing(app, w, r, err)
			return nil, Job{}, false
		}
		serverError(w, err)
		return nil, Job{}, false
	}
	return pool, job, true
}

func renderMissing(app *core.App, w http.ResponseWriter, r *http.Request, err error) {
	renderPage(app, w, r, http.StatusNotFound, shell(app, "Not found", listCrumbs(app), "", fragments.ErrorPage("Not found", err.Error()), false))
}

func writeFormError(app *core.App, w http.ResponseWriter, r *http.Request, title, action string, err error) {
	status := statusFor(err)
	if status == http.StatusInternalServerError {
		serverError(w, err)
		return
	}
	view := jobFormFromRequest(app, r, title, action, err.Error())
	renderPage(app, w, r, status, shell(app, title, listCrumbs(app), "", fragments.JobForm(view), false))
}

func jobWriteFrom(app *core.App, r *http.Request, createdBy int64) (JobWrite, error) {
	vals := requestValues(r)
	customerID, err := strconv.ParseInt(strings.TrimSpace(vals.Get("transacting_party_id")), 10, 64)
	if err != nil || customerID <= 0 {
		return JobWrite{}, ValidationError{Message: "transacting party is required"}
	}
	if err := requireExistingCustomerFromBus(app, r.Context(), customerID); err != nil {
		return JobWrite{}, err
	}
	name := strings.TrimSpace(vals.Get("name"))
	if name == "" {
		return JobWrite{}, ValidationError{Message: "name is required"}
	}
	return JobWrite{
		Name:               name,
		CreatedByID:        createdBy,
		Remarks:            strings.TrimSpace(vals.Get("remarks")),
		TransactingPartyID: customerID,
	}, nil
}

func blankJobForm(app *core.App, title, action, message string) fragments.JobFormView {
	return fragments.JobFormView{
		Title:                title,
		Action:               action,
		Submit:               "Save",
		Cancel:               routePath(app, nameJobsList),
		Error:                message,
		TransactingPartyHref: ownerPath(app, "transacting_party", "select") + "?for=transacting_party_id",
	}
}

func jobFormFromRequest(app *core.App, r *http.Request, title, action, message string) fragments.JobFormView {
	vals := requestValues(r)
	view := blankJobForm(app, title, action, message)
	view.Name = vals.Get("name")
	view.Remarks = vals.Get("remarks")
	view.TransactingPartyID = vals.Get("transacting_party_id")
	if id, err := strconv.ParseInt(view.TransactingPartyID, 10, 64); err == nil {
		view.TransactingPartyDisplay, _ = customerDisplay(app, r, id)
	}
	return view
}

func jobFormView(app *core.App, r *http.Request, job Job, title, action, message string) fragments.JobFormView {
	view := blankJobForm(app, title, action, message)
	view.Cancel = routePath(app, nameJobDetail, strconv.FormatInt(job.ID, 10))
	view.Name = job.Name
	view.TransactingPartyID = strconv.FormatInt(job.TransactingPartyID, 10)
	view.TransactingPartyDisplay, _ = customerDisplay(app, r, job.TransactingPartyID)
	if job.Remarks != nil {
		view.Remarks = *job.Remarks
	}
	return view
}

func customerDisplay(app *core.App, r *http.Request, customerID int64) (string, string) {
	rec, err := customerRecordFromBus(app, r.Context(), customerID)
	if err != nil {
		if customerID <= 0 {
			return "", ""
		}
		return strconv.FormatInt(customerID, 10), ""
	}
	return rec.Name, rec.Href
}

func transactingPartyLabel(app *core.App, r *http.Request, customerID int64) string {
	name, _ := customerDisplay(app, r, customerID)
	return name
}

func shell(app *core.App, title string, crumbs []fragments.Crumb, active string, main templ.Component, modal bool) fragments.Page {
	return fragments.Page{
		Title:   title,
		Crumbs:  crumbs,
		Sidebar: listSidebar(app, active),
		Main:    main,
		Modal:   modal,
	}
}

func listSidebar(app *core.App, active string) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{Sections: []fragments.SidebarSection{{
		Title: "Jobs",
		Items: []fragments.SidebarItem{{
			Title:  "All jobs",
			Href:   routePath(app, nameJobsList),
			Active: active == "",
		}},
	}}})
}

func jobSidebar(app *core.App, job Job, active string) templ.Component {
	id := strconv.FormatInt(job.ID, 10)
	return fragments.Sidebar(fragments.SidebarView{Sections: []fragments.SidebarSection{{
		Title: job.Name,
		Items: []fragments.SidebarItem{
			{Title: "Overview", Href: routePath(app, nameJobDetail, id), Active: active == "overview"},
			{Title: "Logs", Href: routePath(app, nameJobLogs, id), Active: active == "logs"},
		},
	}}})
}

func listCrumbs(app *core.App) []fragments.Crumb {
	return []fragments.Crumb{{Label: "Jobs", Href: routePath(app, nameJobsList)}}
}

func jobCrumbs(app *core.App, job Job) []fragments.Crumb {
	return []fragments.Crumb{
		{Label: "Jobs", Href: routePath(app, nameJobsList)},
		{Label: job.Name, Href: routePath(app, nameJobDetail, strconv.FormatInt(job.ID, 10))},
	}
}

func poolFrom(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("db.pg not available")
	}
	return pool, nil
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, NotFoundError{Message: "not found"}
	}
	return id, nil
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02 15:04 UTC")
}

func parseWhen(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, ValidationError{Message: "datetime is required"}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, ValidationError{Message: "datetime is invalid"}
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

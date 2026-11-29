package lib

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/job_tracker/lib/fragments"
)

func jobLogsPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderJobLogs(app, w, r, "")
}

func jobLogAddSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, job, ok := loadJobOrMissing(app, w, r)
	if !ok {
		return
	}
	vals := requestValues(r)
	when, err := parseWhen(vals.Get("datetime"))
	if err != nil {
		renderJobLogs(app, w, r, err.Error())
		return
	}
	if _, err := createJobNote(r.Context(), pool, job.ID, actor.UserID, when, vals.Get("description")); err != nil {
		if statusFor(err) == http.StatusInternalServerError {
			serverError(w, err)
			return
		}
		renderJobLogs(app, w, r, err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameJobLogs, strconv.FormatInt(job.ID, 10)), http.StatusSeeOther)
}

func jobLogDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, row, ok := loadLogOrMissing(app, w, r)
	if !ok {
		return
	}
	job, err := loadJob(r.Context(), pool, row.JobID)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	id := strconv.FormatInt(row.ID, 10)
	view := fragments.LogFormView{
		Title:       "Log",
		Action:      routePath(app, nameJobLogEdit, id),
		Submit:      "Save",
		Cancel:      routePath(app, nameJobLogs, strconv.FormatInt(job.ID, 10)),
		DeleteHref:  routePath(app, nameJobLogDelete, id),
		Description: row.Description,
		When:        row.Datetime.UTC().Format("2006-01-02T15:04"),
		Author:      userName(r.Context(), pool, row.CreatedByID),
	}
	page := shell(app, "Log", logCrumbs(app, job), "logs", fragments.LogForm(view), false)
	page.Sidebar = jobSidebar(app, job, "logs")
	renderPage(app, w, r, http.StatusOK, page)
}

func jobLogEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	jobLogDetailPage(app, w, r)
}

func jobLogEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, row, ok := loadLogOrMissing(app, w, r)
	if !ok {
		return
	}
	vals := requestValues(r)
	when, err := parseWhen(vals.Get("datetime"))
	if err != nil {
		renderLogFormError(app, w, r, row, err)
		return
	}
	updated, err := updateJobNote(r.Context(), pool, row.ID, when, vals.Get("description"))
	if err != nil {
		renderLogFormError(app, w, r, row, err)
		return
	}
	http.Redirect(w, r, routePath(app, nameJobLogs, strconv.FormatInt(updated.JobID, 10)), http.StatusSeeOther)
}

func jobLogDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, row, ok := loadLogOrMissing(app, w, r)
	if !ok {
		return
	}
	job, err := loadJob(r.Context(), pool, row.JobID)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	id := strconv.FormatInt(row.ID, 10)
	view := fragments.DeleteView{
		Title:   "Delete log",
		Action:  routePath(app, nameJobLogDelete, id),
		Cancel:  routePath(app, nameJobLogs, strconv.FormatInt(job.ID, 10)),
		Message: "Delete this log entry?",
	}
	page := shell(app, "Delete log", logCrumbs(app, job), "logs", fragments.ConfirmDelete(view), true)
	page.Sidebar = jobSidebar(app, job, "logs")
	renderPage(app, w, r, http.StatusOK, page)
}

func jobLogDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, row, ok := loadLogOrMissing(app, w, r)
	if !ok {
		return
	}
	jobID, err := deleteJobNote(r.Context(), pool, row.ID)
	if err != nil {
		if statusFor(err) == http.StatusInternalServerError {
			serverError(w, err)
			return
		}
		renderMissing(app, w, r, err)
		return
	}
	http.Redirect(w, r, routePath(app, nameJobLogs, strconv.FormatInt(jobID, 10)), http.StatusSeeOther)
}

func renderJobLogs(app *core.App, w http.ResponseWriter, r *http.Request, formError string) {
	pool, job, ok := loadJobOrMissing(app, w, r)
	if !ok {
		return
	}
	notes, err := listJobLogs(r.Context(), pool, job.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	noteIDs := make([]int64, 0, len(notes))
	rows := make([]fragments.NoteRow, 0, len(notes))
	for _, note := range notes {
		noteIDs = append(noteIDs, note.ID)
		id := strconv.FormatInt(note.ID, 10)
		rows = append(rows, fragments.NoteRow{
			When:        formatTime(note.Datetime),
			Author:      userName(r.Context(), pool, note.CreatedByID),
			Description: note.Description,
			EditHref:    routePath(app, nameJobLogEdit, id),
			DeleteHref:  routePath(app, nameJobLogDelete, id),
		})
	}
	audits, err := listAuditLogs(r.Context(), pool, job.ID, noteIDs)
	if err != nil {
		serverError(w, err)
		return
	}
	auditRows := make([]fragments.AuditRow, 0, len(audits))
	for _, row := range audits {
		id := strconv.FormatInt(row.ID, 10)
		auditRows = append(auditRows, fragments.AuditRow{
			Time:    formatTime(row.CreatedAt),
			Table:   row.TableName,
			Kind:    row.Kind,
			Summary: row.Summary,
			Href:    ownerPath(app, "logging", "detail", id),
		})
	}
	vals := requestValues(r)
	when := vals.Get("datetime")
	if when == "" {
		when = time.Now().UTC().Format("2006-01-02T15:04")
	}
	view := fragments.LogsView{
		Add: fragments.LogFormView{
			Title:       "Add log",
			Action:      routePath(app, nameJobLogs, strconv.FormatInt(job.ID, 10)),
			Submit:      "Add",
			Error:       formError,
			Description: vals.Get("description"),
			When:        when,
		},
		Notes:  rows,
		Audits: auditRows,
	}
	status := http.StatusOK
	if formError != "" {
		status = http.StatusUnprocessableEntity
	}
	page := shell(app, "Logs", logCrumbs(app, job), "logs", fragments.LogsPage(view), false)
	page.Sidebar = jobSidebar(app, job, "logs")
	renderPage(app, w, r, status, page)
}

func renderLogFormError(app *core.App, w http.ResponseWriter, r *http.Request, row JobLog, err error) {
	status := statusFor(err)
	if status == http.StatusInternalServerError {
		serverError(w, err)
		return
	}
	var missing NotFoundError
	if errors.As(err, &missing) {
		renderMissing(app, w, r, err)
		return
	}
	vals := requestValues(r)
	id := strconv.FormatInt(row.ID, 10)
	view := fragments.LogFormView{
		Title:       "Log",
		Action:      routePath(app, nameJobLogEdit, id),
		Submit:      "Save",
		Cancel:      routePath(app, nameJobLogs, strconv.FormatInt(row.JobID, 10)),
		Error:       err.Error(),
		Description: vals.Get("description"),
		When:        vals.Get("datetime"),
	}
	renderPage(app, w, r, status, shell(app, "Log", listCrumbs(app), "logs", fragments.LogForm(view), false))
}

func loadLogOrMissing(app *core.App, w http.ResponseWriter, r *http.Request) (*pgxpool.Pool, JobLog, bool) {
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return nil, JobLog{}, false
	}
	id, err := pathID(r, "id")
	if err != nil {
		renderMissing(app, w, r, err)
		return nil, JobLog{}, false
	}
	row, err := loadJobLog(r.Context(), pool, id)
	if err != nil {
		if statusFor(err) == http.StatusNotFound {
			renderMissing(app, w, r, err)
			return nil, JobLog{}, false
		}
		serverError(w, err)
		return nil, JobLog{}, false
	}
	return pool, row, true
}

func logCrumbs(app *core.App, job Job) []fragments.Crumb {
	crumbs := jobCrumbs(app, job)
	return append(crumbs, fragments.Crumb{Label: "Logs", Href: routePath(app, nameJobLogs, strconv.FormatInt(job.ID, 10))})
}

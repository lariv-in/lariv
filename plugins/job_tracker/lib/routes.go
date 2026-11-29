package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "job_tracker"

const (
	nameJobsList        = "jobs_list"
	nameJobsListQuery   = "jobs_list_query"
	nameJobCreate       = "job_create"
	nameJobCreateSub    = "job_create_submit"
	nameJobDetail       = "job_detail"
	nameJobEdit         = "job_edit"
	nameJobEditSub      = "job_edit_submit"
	nameJobDelete       = "job_delete"
	nameJobDeleteSub    = "job_delete_submit"
	nameJobLink         = "job_link"
	nameJobUnlink       = "job_unlink"
	nameJobLogs         = "job_logs"
	nameJobLogAdd       = "job_log_add"
	nameJobLogDetail    = "job_log_detail"
	nameJobLogEdit      = "job_log_edit"
	nameJobLogEditSub   = "job_log_edit_submit"
	nameJobLogDelete    = "job_log_delete"
	nameJobLogDeleteSub = "job_log_delete_submit"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

var routeTable = []routeSpec{
	{nameJobsList, http.MethodGet, "/dashboard/jobs", jobsListPage},
	{nameJobsListQuery, httplib.MethodQuery, "/dashboard/jobs", jobsListPage},
	{nameJobCreate, http.MethodGet, "/dashboard/jobs/create", jobCreateForm},
	{nameJobCreateSub, http.MethodPost, "/dashboard/jobs/create", jobCreateSubmit},
	{nameJobDetail, http.MethodGet, "/dashboard/jobs/{id}", jobDetailPage},
	{nameJobEdit, http.MethodGet, "/dashboard/jobs/{id}/edit", jobEditForm},
	{nameJobEditSub, http.MethodPost, "/dashboard/jobs/{id}/edit", jobEditSubmit},
	{nameJobDelete, http.MethodGet, "/dashboard/jobs/{id}/delete", jobDeleteForm},
	{nameJobDeleteSub, http.MethodPost, "/dashboard/jobs/{id}/delete", jobDeleteSubmit},
	{nameJobLink, http.MethodPost, "/dashboard/jobs/{id}/documents", jobLinkSubmit},
	{nameJobUnlink, http.MethodPost, "/dashboard/jobs/{id}/documents/unlink", jobUnlinkSubmit},
	{nameJobLogs, http.MethodGet, "/dashboard/jobs/{id}/logs", jobLogsPage},
	{nameJobLogAdd, http.MethodPost, "/dashboard/jobs/{id}/logs", jobLogAddSubmit},
	{nameJobLogDetail, http.MethodGet, "/dashboard/job-logs/{id}", jobLogDetailPage},
	{nameJobLogEdit, http.MethodGet, "/dashboard/job-logs/{id}/edit", jobLogEditForm},
	{nameJobLogEditSub, http.MethodPost, "/dashboard/job-logs/{id}/edit", jobLogEditSubmit},
	{nameJobLogDelete, http.MethodGet, "/dashboard/job-logs/{id}/delete", jobLogDeleteForm},
	{nameJobLogDeleteSub, http.MethodPost, "/dashboard/job-logs/{id}/delete", jobLogDeleteSubmit},
}

func installRoutes(app *core.App) error {
	for _, spec := range routeTable {
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guardedHandler(spec.handle)); err != nil {
			return err
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), guardedHandler(spec.handle)); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), guardedHandler(spec.handle)); err != nil {
				return err
			}
		}
	}
	return nil
}

func guardedHandler(handle handlerFunc) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		if !ok || guard == nil {
			return nil, fmt.Errorf("users guard \"auth\" not found in the app bus; is lariv.users installed?")
		}
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := actorFromBus(a, r.Context())
			if !ok {
				http.Error(w, "unauthenticated", http.StatusUnauthorized)
				return
			}
			if !roleAllowed(actor) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

func roleAllowed(actor usersLib.Actor) bool {
	return actor.Superuser
}

func routePath(app *core.App, name string, values ...string) string {
	return ownerPath(app, routeOwner, name, values...)
}

func ownerPath(app *core.App, owner, name string, values ...string) string {
	p, err := httplib.Path(app, owner, name, values...)
	if err != nil {
		return ""
	}
	return p
}

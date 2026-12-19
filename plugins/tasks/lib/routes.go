package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "tasks"

const (
	nameTaskList           = "list"
	nameTaskListQuery      = "list_query"
	nameTaskCreate         = "create"
	nameTaskCreateSubmit   = "create_submit"
	nameTaskSelect         = "select"
	nameTaskSelectQuery    = "select_query"
	nameTaskDetail         = "detail"
	nameTaskEdit           = "edit"
	nameTaskEditSubmit     = "edit_submit"
	nameTaskDelete         = "delete"
	nameTaskDeleteSubmit   = "delete_submit"
	nameTaskStatus         = "status"
	nameStatusList         = "statuses"
	nameStatusListQuery    = "statuses_query"
	nameStatusCreate       = "status_create"
	nameStatusCreateSubmit = "status_create_submit"
	nameStatusDetail       = "status_detail"
	nameStatusEdit         = "status_edit"
	nameStatusEditSubmit   = "status_edit_submit"
	nameStatusDelete       = "status_delete"
	nameStatusDeleteSubmit = "status_delete_submit"
	namePeriodicList               = "periodic"
	namePeriodicListQuery          = "periodic_query"
	namePeriodicCreate             = "periodic_create"
	namePeriodicCreatePost         = "periodic_create_submit"
	namePeriodicDetail             = "periodic_detail"
	namePeriodicDetailQuery        = "periodic_detail_query"
	namePeriodicEdit               = "periodic_edit"
	namePeriodicEditSubmit         = "periodic_edit_submit"
	namePeriodicDelete             = "periodic_delete"
	namePeriodicDeletePost         = "periodic_delete_submit"
	namePeriodicInstanceDetail     = "periodic_instance_detail"
	namePeriodicInstanceEdit       = "periodic_instance_edit"
	namePeriodicInstanceEditSubmit = "periodic_instance_edit_submit"
	namePeriodicInstanceDelete     = "periodic_instance_delete"
	namePeriodicInstanceDeletePost = "periodic_instance_delete_submit"
	namePeriodicInstanceStatus     = "periodic_instance_status"
	namePeriodicInstanceLogs       = "periodic_instance_logs"
	namePeriodicInstanceLogsQuery  = "periodic_instance_logs_query"
	namePeriodicInstanceLogAdd     = "periodic_instance_log_add"
	nameTaskLogs           = "logs"
	nameTaskLogsQuery      = "logs_query"
	nameTaskLogAdd         = "log_add"
	nameLogDetail          = "log_detail"
	nameLogEdit            = "log_edit"
	nameLogEditSubmit      = "log_edit_submit"
	nameLogDelete          = "log_delete"
	nameLogDeleteSubmit    = "log_delete_submit"
	nameTaskUpdateAdd          = "task_update_add"
	nameTaskUpdateDetail       = "task_update_detail"
	nameTaskUpdateEdit         = "task_update_edit"
	nameTaskUpdateEditSubmit   = "task_update_edit_submit"
	nameTaskUpdateDelete       = "task_update_delete"
	nameTaskUpdateDeleteSubmit = "task_update_delete_submit"
	namePushVAPID              = "push_vapid"
	namePushSubscribe      = "push_subscribe"
	namePushUnsubscribe    = "push_unsubscribe"
)

type handlerFunc func(*core.App, http.ResponseWriter, *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	allow  string
	handle handlerFunc
	raw    bool
}

func routeTable() []routeSpec {
	return []routeSpec{
		{nameTaskList, http.MethodGet, "/dashboard/tasks", allowView, taskListPage, false},
		{nameTaskListQuery, httplib.MethodQuery, "/dashboard/tasks", allowView, taskListPage, false},
		{nameTaskCreate, http.MethodGet, "/dashboard/tasks/create", allowMutate, taskCreateForm, false},
		{nameTaskCreateSubmit, http.MethodPost, "/dashboard/tasks/create", allowMutate, taskCreateSubmit, false},
		{nameTaskSelect, http.MethodGet, "/dashboard/tasks/select", allowView, taskSelectPage, false},
		{nameTaskSelectQuery, httplib.MethodQuery, "/dashboard/tasks/select", allowView, taskSelectPage, false},
		{nameStatusList, http.MethodGet, "/dashboard/tasks/statuses", allowView, statusListPage, false},
		{nameStatusListQuery, httplib.MethodQuery, "/dashboard/tasks/statuses", allowView, statusListPage, false},
		{nameStatusCreate, http.MethodGet, "/dashboard/tasks/statuses/create", allowMutate, statusCreateForm, false},
		{nameStatusCreateSubmit, http.MethodPost, "/dashboard/tasks/statuses/create", allowMutate, statusCreateSubmit, false},
		{nameStatusDetail, http.MethodGet, "/dashboard/tasks/statuses/{id}", allowView, statusDetailPage, false},
		{nameStatusEdit, http.MethodGet, "/dashboard/tasks/statuses/{id}/edit", allowMutate, statusEditForm, false},
		{nameStatusEditSubmit, http.MethodPost, "/dashboard/tasks/statuses/{id}/edit", allowMutate, statusEditSubmit, false},
		{nameStatusDelete, http.MethodGet, "/dashboard/tasks/statuses/{id}/delete", allowMutate, statusDeleteForm, false},
		{nameStatusDeleteSubmit, http.MethodPost, "/dashboard/tasks/statuses/{id}/delete", allowMutate, statusDeleteSubmit, false},
		{namePeriodicList, http.MethodGet, "/dashboard/tasks/periodic", allowView, periodicListPage, false},
		{namePeriodicListQuery, httplib.MethodQuery, "/dashboard/tasks/periodic", allowView, periodicListPage, false},
		{namePeriodicCreate, http.MethodGet, "/dashboard/tasks/periodic/create", allowMutate, periodicCreateForm, false},
		{namePeriodicCreatePost, http.MethodPost, "/dashboard/tasks/periodic/create", allowMutate, periodicCreateSubmit, false},
		{namePeriodicInstanceLogs, http.MethodGet, "/dashboard/tasks/periodic-instances/{id}/logs", allowView, periodicInstanceLogListPage, false},
		{namePeriodicInstanceLogsQuery, httplib.MethodQuery, "/dashboard/tasks/periodic-instances/{id}/logs", allowView, periodicInstanceLogListPage, false},
		{namePeriodicInstanceLogAdd, http.MethodPost, "/dashboard/tasks/periodic-instances/{id}/logs", allowMutate, periodicInstanceLogAddSubmit, false},
		{namePeriodicInstanceDetail, http.MethodGet, "/dashboard/tasks/periodic-instances/{id}", allowView, periodicInstanceDetailPage, false},
		{namePeriodicInstanceEdit, http.MethodGet, "/dashboard/tasks/periodic-instances/{id}/edit", allowMutate, periodicInstanceEditForm, false},
		{namePeriodicInstanceEditSubmit, http.MethodPost, "/dashboard/tasks/periodic-instances/{id}/edit", allowMutate, periodicInstanceEditSubmit, false},
		{namePeriodicInstanceDelete, http.MethodGet, "/dashboard/tasks/periodic-instances/{id}/delete", allowMutate, periodicInstanceDeleteForm, false},
		{namePeriodicInstanceDeletePost, http.MethodPost, "/dashboard/tasks/periodic-instances/{id}/delete", allowMutate, periodicInstanceDeleteSubmit, false},
		{namePeriodicInstanceStatus, http.MethodPost, "/dashboard/tasks/periodic-instances/{id}/status/{slug}", allowView, periodicInstanceStatusSubmit, false},
		{namePeriodicDetail, http.MethodGet, "/dashboard/tasks/periodic/{id}", allowView, periodicDetailPage, false},
		{namePeriodicDetailQuery, httplib.MethodQuery, "/dashboard/tasks/periodic/{id}", allowView, periodicDetailPage, false},
		{namePeriodicEdit, http.MethodGet, "/dashboard/tasks/periodic/{id}/edit", allowMutate, periodicEditForm, false},
		{namePeriodicEditSubmit, http.MethodPost, "/dashboard/tasks/periodic/{id}/edit", allowMutate, periodicEditSubmit, false},
		{namePeriodicDelete, http.MethodGet, "/dashboard/tasks/periodic/{id}/delete", allowMutate, periodicDeleteForm, false},
		{namePeriodicDeletePost, http.MethodPost, "/dashboard/tasks/periodic/{id}/delete", allowMutate, periodicDeleteSubmit, false},
		{nameTaskLogs, http.MethodGet, "/dashboard/tasks/i/{id}/logs", allowView, logListPage, false},
		{nameTaskLogsQuery, httplib.MethodQuery, "/dashboard/tasks/i/{id}/logs", allowView, logListPage, false},
		{nameTaskLogAdd, http.MethodPost, "/dashboard/tasks/i/{id}/logs", allowMutate, logAddSubmit, false},
		{nameLogDetail, http.MethodGet, "/dashboard/tasks/logs/{id}", allowView, logDetailPage, false},
		{nameLogEdit, http.MethodGet, "/dashboard/tasks/logs/{id}/edit", allowMutate, logEditForm, false},
		{nameLogEditSubmit, http.MethodPost, "/dashboard/tasks/logs/{id}/edit", allowMutate, logEditSubmit, false},
		{nameLogDelete, http.MethodGet, "/dashboard/tasks/logs/{id}/delete", allowMutate, logDeleteForm, false},
		{nameLogDeleteSubmit, http.MethodPost, "/dashboard/tasks/logs/{id}/delete", allowMutate, logDeleteSubmit, false},
		{nameTaskDetail, http.MethodGet, "/dashboard/tasks/i/{id}", allowView, taskDetailPage, false},
		{nameTaskEdit, http.MethodGet, "/dashboard/tasks/i/{id}/edit", allowMutate, taskEditForm, false},
		{nameTaskEditSubmit, http.MethodPost, "/dashboard/tasks/i/{id}/edit", allowMutate, taskEditSubmit, false},
		{nameTaskDelete, http.MethodGet, "/dashboard/tasks/i/{id}/delete", allowMutate, taskDeleteForm, false},
		{nameTaskDeleteSubmit, http.MethodPost, "/dashboard/tasks/i/{id}/delete", allowMutate, taskDeleteSubmit, false},
		{nameTaskStatus, http.MethodPost, "/dashboard/tasks/i/{id}/status/{slug}", allowView, taskStatusSubmit, false},
		{nameTaskUpdateAdd, http.MethodPost, "/dashboard/tasks/i/{id}/updates", allowView, taskUpdateAddSubmit, false},
		{nameTaskUpdateDetail, http.MethodGet, "/dashboard/tasks/updates/{id}", allowView, taskUpdateDetailPage, false},
		{nameTaskUpdateEdit, http.MethodGet, "/dashboard/tasks/updates/{id}/edit", allowView, taskUpdateEditForm, false},
		{nameTaskUpdateEditSubmit, http.MethodPost, "/dashboard/tasks/updates/{id}/edit", allowView, taskUpdateEditSubmit, false},
		{nameTaskUpdateDelete, http.MethodGet, "/dashboard/tasks/updates/{id}/delete", allowView, taskUpdateDeleteForm, false},
		{nameTaskUpdateDeleteSubmit, http.MethodPost, "/dashboard/tasks/updates/{id}/delete", allowView, taskUpdateDeleteSubmit, false},
		{namePushVAPID, http.MethodGet, "/dashboard/tasks/push/vapid", allowView, pushVAPID, true},
		{namePushSubscribe, http.MethodPost, "/dashboard/tasks/push/subscribe", allowView, pushSubscribe, true},
		{namePushUnsubscribe, http.MethodPost, "/dashboard/tasks/push/unsubscribe", allowView, pushUnsubscribe, true},
	}
}

// installRoutes mounts every routeSpec wrapped with users.guards.auth and the
// spec's allowlist check, adds /partials for non-raw GET/QUERY and /nav for
// non-raw GET, and seeds the default tasks.view (admin) and tasks.mutate
// (empty/superuser-only) allowlists.
func installRoutes(app *core.App) error {
	for _, spec := range routeTable() {
		spec := spec
		factory := func(a *core.App) (http.Handler, error) {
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
				if !actorAllowed(a, spec.allow, actor) {
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
				spec.handle(a, w, r)
			})
			return guard(a, inner), nil
		}
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, factory); err != nil {
			return err
		}
		if spec.raw {
			continue
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), factory); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), factory); err != nil {
				return err
			}
		}
	}
	_ = usersLib.SetAllowlist(app, allowView, []string{usersLib.RoleAdmin})
	_ = usersLib.SetAllowlist(app, allowMutate, []string{})
	return nil
}

func routePath(app *core.App, name string, values ...string) string {
	p, err := httplib.Path(app, routeOwner, name, values...)
	if err != nil {
		return ""
	}
	return p
}

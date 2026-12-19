package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// routeOwner is the bus namespace under which crm mounts its routes.
const routeOwner = "crm"

// AllowAccess is the CRM allowlist. Empty until a deployment grants a role.
const AllowAccess = "crm.access"

const (
	nameLeadsList               = "leads_list"
	nameLeadsListQuery          = "leads_list_query"
	nameActiveLeadsList         = "active_leads_list"
	nameActiveLeadsListQuery    = "active_leads_list_query"
	nameConvertedLeadsList      = "converted_leads_list"
	nameConvertedLeadsListQuery = "converted_leads_list_query"
	nameFailedLeadsList         = "failed_leads_list"
	nameFailedLeadsListQuery    = "failed_leads_list_query"
	nameLeadCreate              = "lead_create"
	nameLeadCreateSubmit        = "lead_create_submit"
	nameLeadDetail              = "lead_detail"
	nameLeadEdit                = "lead_edit"
	nameLeadEditSubmit          = "lead_edit_submit"
	nameLeadDelete              = "lead_delete"
	nameLeadDeleteSubmit        = "lead_delete_submit"
	nameLeadConvert             = "lead_convert"
	nameLeadConvertSubmit       = "lead_convert_submit"
	nameLeadFail                = "lead_fail"
	nameLeadFailSubmit          = "lead_fail_submit"
	nameConvertedLeadDetail     = "converted_lead_detail"
	nameConvertedLeadReactivate = "converted_lead_reactivate"
	nameFailedLeadDetail        = "failed_lead_detail"
	nameFailedLeadReactivate    = "failed_lead_reactivate"

	nameLeadTagsList        = "lead_tags_list"
	nameLeadTagsListQuery   = "lead_tags_list_query"
	nameLeadTagsSelect      = "lead_tags_select"
	nameLeadTagsSelectQuery = "lead_tags_select_query"
	nameLeadTagsSelected    = "lead_tags_selected"
	nameLeadTagsSelectedQry = "lead_tags_selected_query"
	nameLeadTagCreate       = "lead_tag_create"
	nameLeadTagCreateSubmit = "lead_tag_create_submit"
	nameLeadTagDetail       = "lead_tag_detail"
	nameLeadTagDetailQuery  = "lead_tag_detail_query"
	nameLeadTagEdit         = "lead_tag_edit"
	nameLeadTagEditSubmit   = "lead_tag_edit_submit"
	nameLeadTagDelete       = "lead_tag_delete"
	nameLeadTagDeleteSubmit = "lead_tag_delete_submit"

	nameLeadUpdateAdd          = "lead_update_add"
	nameLeadUpdateDetail       = "lead_update_detail"
	nameLeadUpdateEdit         = "lead_update_edit"
	nameLeadUpdateEditSubmit   = "lead_update_edit_submit"
	nameLeadUpdateDelete       = "lead_update_delete"
	nameLeadUpdateDeleteSubmit = "lead_update_delete_submit"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

// routeTable is the single source of truth for all CRM URL paths.
var routeTable = []routeSpec{
	{nameLeadsList, http.MethodGet, "/dashboard/crm/leads", activeLeadsListPage},
	{nameLeadsListQuery, httplib.MethodQuery, "/dashboard/crm/leads", activeLeadsListPage},
	{nameActiveLeadsList, http.MethodGet, "/dashboard/crm/leads/active", activeLeadsListPage},
	{nameActiveLeadsListQuery, httplib.MethodQuery, "/dashboard/crm/leads/active", activeLeadsListPage},
	{nameConvertedLeadsList, http.MethodGet, "/dashboard/crm/leads/converted", convertedLeadsListPage},
	{nameConvertedLeadsListQuery, httplib.MethodQuery, "/dashboard/crm/leads/converted", convertedLeadsListPage},
	{nameFailedLeadsList, http.MethodGet, "/dashboard/crm/leads/failed", failedLeadsListPage},
	{nameFailedLeadsListQuery, httplib.MethodQuery, "/dashboard/crm/leads/failed", failedLeadsListPage},
	{nameLeadCreate, http.MethodGet, "/dashboard/crm/leads/create", leadCreateForm},
	{nameLeadCreateSubmit, http.MethodPost, "/dashboard/crm/leads/create", leadCreateSubmit},
	{nameLeadDetail, http.MethodGet, "/dashboard/crm/leads/{id}", leadDetailPage},
	{nameLeadEdit, http.MethodGet, "/dashboard/crm/leads/{id}/edit", leadEditForm},
	{nameLeadEditSubmit, http.MethodPost, "/dashboard/crm/leads/{id}/edit", leadEditSubmit},
	{nameLeadDelete, http.MethodGet, "/dashboard/crm/leads/{id}/delete", leadDeleteForm},
	{nameLeadDeleteSubmit, http.MethodPost, "/dashboard/crm/leads/{id}/delete", leadDeleteSubmit},
	{nameLeadConvert, http.MethodGet, "/dashboard/crm/leads/{id}/convert", leadConvertForm},
	{nameLeadConvertSubmit, http.MethodPost, "/dashboard/crm/leads/{id}/convert", leadConvertSubmit},
	{nameLeadFail, http.MethodGet, "/dashboard/crm/leads/{id}/fail", leadFailForm},
	{nameLeadFailSubmit, http.MethodPost, "/dashboard/crm/leads/{id}/fail", leadFailSubmit},
	{nameConvertedLeadDetail, http.MethodGet, "/dashboard/crm/converted-leads/{id}", convertedLeadDetailPage},
	{nameConvertedLeadReactivate, http.MethodPost, "/dashboard/crm/converted-leads/{id}/reactivate", convertedLeadReactivateSubmit},
	{nameFailedLeadDetail, http.MethodGet, "/dashboard/crm/failed-leads/{id}", failedLeadDetailPage},
	{nameFailedLeadReactivate, http.MethodPost, "/dashboard/crm/failed-leads/{id}/reactivate", failedLeadReactivateSubmit},

	{nameLeadTagsList, http.MethodGet, "/dashboard/crm/lead-tags", leadTagsListPage},
	{nameLeadTagsListQuery, httplib.MethodQuery, "/dashboard/crm/lead-tags", leadTagsListPage},
	{nameLeadTagsSelect, http.MethodGet, "/dashboard/crm/lead-tags/pick", leadTagsSelectPage},
	{nameLeadTagsSelectQuery, httplib.MethodQuery, "/dashboard/crm/lead-tags/pick", leadTagsSelectPage},
	{nameLeadTagsSelected, http.MethodGet, "/dashboard/crm/lead-tags/selected", leadTagsSelectedPage},
	{nameLeadTagsSelectedQry, httplib.MethodQuery, "/dashboard/crm/lead-tags/selected", leadTagsSelectedPage},
	{nameLeadTagCreate, http.MethodGet, "/dashboard/crm/lead-tags/create", leadTagCreateForm},
	{nameLeadTagCreateSubmit, http.MethodPost, "/dashboard/crm/lead-tags/create", leadTagCreateSubmit},
	{nameLeadTagDetail, http.MethodGet, "/dashboard/crm/lead-tags/{id}", leadTagDetailPage},
	{nameLeadTagDetailQuery, httplib.MethodQuery, "/dashboard/crm/lead-tags/{id}", leadTagDetailPage},
	{nameLeadTagEdit, http.MethodGet, "/dashboard/crm/lead-tags/{id}/edit", leadTagEditForm},
	{nameLeadTagEditSubmit, http.MethodPost, "/dashboard/crm/lead-tags/{id}/edit", leadTagEditSubmit},
	{nameLeadTagDelete, http.MethodGet, "/dashboard/crm/lead-tags/{id}/delete", leadTagDeleteForm},
	{nameLeadTagDeleteSubmit, http.MethodPost, "/dashboard/crm/lead-tags/{id}/delete", leadTagDeleteSubmit},

	{nameLeadUpdateAdd, http.MethodPost, "/dashboard/crm/leads/{lead_id}/updates", leadUpdateAddSubmit},
	{nameLeadUpdateDetail, http.MethodGet, "/dashboard/crm/lead-updates/{id}", leadUpdateDetailPage},
	{nameLeadUpdateEdit, http.MethodGet, "/dashboard/crm/lead-updates/{id}/edit", leadUpdateEditForm},
	{nameLeadUpdateEditSubmit, http.MethodPost, "/dashboard/crm/lead-updates/{id}/edit", leadUpdateEditSubmit},
	{nameLeadUpdateDelete, http.MethodGet, "/dashboard/crm/lead-updates/{id}/delete", leadUpdateDeleteForm},
	{nameLeadUpdateDeleteSubmit, http.MethodPost, "/dashboard/crm/lead-updates/{id}/delete", leadUpdateDeleteSubmit},
}

func installRoutes(app *core.App) error {
	if err := usersLib.SetAllowlist(app, AllowAccess, nil); err != nil {
		return err
	}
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

func roleAllowed(app *core.App, actor usersLib.Actor) bool {
	if actor.Superuser {
		return true
	}
	return usersLib.Allowed(app, AllowAccess, actor.Role)
}

// guardedHandler fetches users.guards.auth from the bus at route resolution time
// and enforces AllowAccess role checks (superuser-only while the allowlist is empty).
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
			if !roleAllowed(a, actor) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

func routePath(app *core.App, name string, values ...string) string {
	p, err := httplib.Path(app, routeOwner, name, values...)
	if err != nil {
		return ""
	}
	return p
}

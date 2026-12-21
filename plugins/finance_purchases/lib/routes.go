package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "finance_purchases"

// AllowAccess is the purchases allowlist. Empty until a deployment grants a role.
const AllowAccess = "finance_purchases.access"

const (
	nameHub                        = "hub"
	nameHubQuery                   = "hub_query"
	nameDraftsList                 = "drafts_list"
	nameDraftsListQ                = "drafts_list_query"
	namePostedList                 = "posted_list"
	namePostedListQ                = "posted_list_query"
	nameTransactingPartyPurchases  = "transacting_party_purchases"
	nameTransactingPartyPurchasesQ = "transacting_party_purchases_query"
	nameCancelledList              = "cancelled_list"
	nameCancelledListQ             = "cancelled_list_query"
	nameDraftCreate                = "draft_create"
	nameDraftCreateSub             = "draft_create_submit"
	nameDraftDetail                = "draft_detail"
	nameDraftEdit                  = "draft_edit"
	nameDraftEditSub               = "draft_edit_submit"
	nameDraftDelete                = "draft_delete"
	nameDraftDeleteSub             = "draft_delete_submit"
	nameDraftPost                  = "draft_post"
	nameDraftPostSub               = "draft_post_submit"
	nameDraftPDFModal              = "draft_pdf_modal"
	namePostedDetail               = "posted_detail"
	namePostedCancel               = "posted_cancel"
	namePostedCancelSub            = "posted_cancel_submit"
	namePostedPDFModal             = "posted_pdf_modal"
	nameCancelledDetail            = "cancelled_detail"
	nameCancelledPDFMod            = "cancelled_pdf_modal"
	nameBulkPDFs                   = "bulk_pdfs"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

var routeTable = []routeSpec{
	{nameHub, http.MethodGet, "/dashboard/finance-purchases", draftsListPage},
	{nameHubQuery, httplib.MethodQuery, "/dashboard/finance-purchases", draftsListPage},
	{nameDraftsList, http.MethodGet, "/dashboard/finance-purchases/drafts", draftsListPage},
	{nameDraftsListQ, httplib.MethodQuery, "/dashboard/finance-purchases/drafts", draftsListPage},
	{namePostedList, http.MethodGet, "/dashboard/finance-purchases/posted", postedListPage},
	{namePostedListQ, httplib.MethodQuery, "/dashboard/finance-purchases/posted", postedListPage},
	{nameTransactingPartyPurchases, http.MethodGet, "/dashboard/finance/transacting-parties/{id}/journal/purchases", transactingPartyPurchasesPage},
	{nameTransactingPartyPurchasesQ, httplib.MethodQuery, "/dashboard/finance/transacting-parties/{id}/journal/purchases", transactingPartyPurchasesPage},
	{nameCancelledList, http.MethodGet, "/dashboard/finance-purchases/cancelled", cancelledListPage},
	{nameCancelledListQ, httplib.MethodQuery, "/dashboard/finance-purchases/cancelled", cancelledListPage},
	{nameDraftCreate, http.MethodGet, "/dashboard/finance-purchases/create", draftCreateForm},
	{nameDraftCreateSub, http.MethodPost, "/dashboard/finance-purchases/create", draftCreateSubmit},
	{nameDraftDetail, http.MethodGet, "/dashboard/finance-purchases/i/{id}", draftDetailPage},
	{nameDraftEdit, http.MethodGet, "/dashboard/finance-purchases/i/{id}/edit", draftEditForm},
	{nameDraftEditSub, http.MethodPost, "/dashboard/finance-purchases/i/{id}/edit", draftEditSubmit},
	{nameDraftDelete, http.MethodGet, "/dashboard/finance-purchases/i/{id}/delete", draftDeleteForm},
	{nameDraftDeleteSub, http.MethodPost, "/dashboard/finance-purchases/i/{id}/delete", draftDeleteSubmit},
	{nameDraftPost, http.MethodGet, "/dashboard/finance-purchases/i/{id}/post", draftPostForm},
	{nameDraftPostSub, http.MethodPost, "/dashboard/finance-purchases/i/{id}/post", draftPostSubmit},
	{nameDraftPDFModal, http.MethodGet, "/dashboard/finance-purchases/i/{id}/pdf", draftPDFModal},
	{namePostedDetail, http.MethodGet, "/dashboard/finance-purchases/posted/{id}", postedDetailPage},
	{namePostedCancel, http.MethodGet, "/dashboard/finance-purchases/posted/{id}/cancel", postedCancelForm},
	{namePostedCancelSub, http.MethodPost, "/dashboard/finance-purchases/posted/{id}/cancel", postedCancelSubmit},
	{namePostedPDFModal, http.MethodGet, "/dashboard/finance-purchases/posted/{id}/pdf", postedPDFModal},
	{nameCancelledDetail, http.MethodGet, "/dashboard/finance-purchases/cancelled/{id}", cancelledDetailPage},
	{nameCancelledPDFMod, http.MethodGet, "/dashboard/finance-purchases/cancelled/{id}/pdf", cancelledPDFModal},
	{nameBulkPDFs, http.MethodGet, "/dashboard/finance-purchases/bulk-pdfs", bulkPDFs},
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

// guardedHandler wraps handle with users.guards.auth and enforces AllowAccess
// (superusers always bypass the allowlist check).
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
			if !actor.Superuser && !usersLib.Allowed(a, AllowAccess, actor.Role) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

func routePath(app *core.App, name string, values ...string) string {
	return financecommon.RoutePath(app, routeOwner, name, values...)
}

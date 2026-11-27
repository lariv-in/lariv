package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const routeOwner = "finance_purchases"

const (
	nameHub             = "hub"
	nameHubQuery        = "hub_query"
	nameDraftCreate     = "draft_create"
	nameDraftCreateSub  = "draft_create_submit"
	nameDraftDetail     = "draft_detail"
	nameDraftEdit       = "draft_edit"
	nameDraftEditSub    = "draft_edit_submit"
	nameDraftDelete     = "draft_delete"
	nameDraftDeleteSub  = "draft_delete_submit"
	nameDraftPost       = "draft_post"
	nameDraftPostSub    = "draft_post_submit"
	nameDraftPDF        = "draft_pdf"
	namePostedDetail    = "posted_detail"
	namePostedCancel    = "posted_cancel"
	namePostedCancelSub = "posted_cancel_submit"
	namePostedPDF       = "posted_pdf"
	nameCancelledDetail = "cancelled_detail"
	nameCancelledPDF    = "cancelled_pdf"
	nameBulkPDFs        = "bulk_pdfs"
	nameVendorSelect    = "vendor_select"
	nameVendorSelectQ   = "vendor_select_query"
	nameVendorCreate    = "vendor_create"
	nameVendorCreateSub = "vendor_create_submit"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

var routeTable = []routeSpec{
	{nameHub, http.MethodGet, "/dashboard/finance-purchases", hubPage},
	{nameHubQuery, httplib.MethodQuery, "/dashboard/finance-purchases", hubPage},
	{nameDraftCreate, http.MethodGet, "/dashboard/finance-purchases/create", draftCreateForm},
	{nameDraftCreateSub, http.MethodPost, "/dashboard/finance-purchases/create", draftCreateSubmit},
	{nameDraftDetail, http.MethodGet, "/dashboard/finance-purchases/i/{id}", draftDetailPage},
	{nameDraftEdit, http.MethodGet, "/dashboard/finance-purchases/i/{id}/edit", draftEditForm},
	{nameDraftEditSub, http.MethodPost, "/dashboard/finance-purchases/i/{id}/edit", draftEditSubmit},
	{nameDraftDelete, http.MethodGet, "/dashboard/finance-purchases/i/{id}/delete", draftDeleteForm},
	{nameDraftDeleteSub, http.MethodPost, "/dashboard/finance-purchases/i/{id}/delete", draftDeleteSubmit},
	{nameDraftPost, http.MethodGet, "/dashboard/finance-purchases/i/{id}/post", draftPostForm},
	{nameDraftPostSub, http.MethodPost, "/dashboard/finance-purchases/i/{id}/post", draftPostSubmit},
	{nameDraftPDF, http.MethodGet, "/dashboard/finance-purchases/i/{id}/pdf/file", draftPDF},
	{namePostedDetail, http.MethodGet, "/dashboard/finance-purchases/posted/{id}", postedDetailPage},
	{namePostedCancel, http.MethodGet, "/dashboard/finance-purchases/posted/{id}/cancel", postedCancelForm},
	{namePostedCancelSub, http.MethodPost, "/dashboard/finance-purchases/posted/{id}/cancel", postedCancelSubmit},
	{namePostedPDF, http.MethodGet, "/dashboard/finance-purchases/posted/{id}/pdf/file", postedPDF},
	{nameCancelledDetail, http.MethodGet, "/dashboard/finance-purchases/cancelled/{id}", cancelledDetailPage},
	{nameCancelledPDF, http.MethodGet, "/dashboard/finance-purchases/cancelled/{id}/pdf/file", cancelledPDF},
	{nameBulkPDFs, http.MethodGet, "/dashboard/finance-purchases/bulk-pdfs", bulkPDFs},
	{nameVendorSelect, http.MethodGet, "/dashboard/finance-purchases/vendors/pick", vendorSelectPage},
	{nameVendorSelectQ, httplib.MethodQuery, "/dashboard/finance-purchases/vendors/pick", vendorSelectPage},
	{nameVendorCreate, http.MethodGet, "/dashboard/finance-purchases/vendors/create", vendorCreateForm},
	{nameVendorCreateSub, http.MethodPost, "/dashboard/finance-purchases/vendors/create", vendorCreateSubmit},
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
			if !actor.Superuser {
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

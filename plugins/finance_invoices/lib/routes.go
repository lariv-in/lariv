package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const routeOwner = "finance_invoices"

const (
	nameHub                = "hub"
	nameHubQuery           = "hub_query"
	nameDraftCreate        = "draft_create"
	nameDraftCreateSub     = "draft_create_submit"
	nameDraftDetail        = "draft_detail"
	nameDraftEdit          = "draft_edit"
	nameDraftEditSub       = "draft_edit_submit"
	nameDraftDelete        = "draft_delete"
	nameDraftDeleteSub     = "draft_delete_submit"
	nameDraftPost          = "draft_post"
	nameDraftPostSub       = "draft_post_submit"
	nameDraftPDF           = "draft_pdf"
	nameQuotationCreate    = "quotation_create"
	nameQuotationCreateSub = "quotation_create_submit"
	nameQuotationDetail    = "quotation_detail"
	nameQuotationPDF       = "quotation_pdf"
	namePostedDetail       = "posted_detail"
	namePostedCancel       = "posted_cancel"
	namePostedCancelSub    = "posted_cancel_submit"
	namePostedPay          = "posted_pay"
	namePostedPaySub       = "posted_pay_submit"
	namePostedPDF          = "posted_pdf"
	nameCancelledDetail    = "cancelled_detail"
	nameCancelledPDF       = "cancelled_pdf"
	nameBulkPDFs           = "bulk_pdfs"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

var routeTable = []routeSpec{
	{nameHub, http.MethodGet, "/dashboard/finance-invoices", hubPage},
	{nameHubQuery, httplib.MethodQuery, "/dashboard/finance-invoices", hubPage},
	{nameDraftCreate, http.MethodGet, "/dashboard/finance-invoices/create", draftCreateForm},
	{nameDraftCreateSub, http.MethodPost, "/dashboard/finance-invoices/create", draftCreateSubmit},
	{nameDraftDetail, http.MethodGet, "/dashboard/finance-invoices/i/{id}", draftDetailPage},
	{nameDraftEdit, http.MethodGet, "/dashboard/finance-invoices/i/{id}/edit", draftEditForm},
	{nameDraftEditSub, http.MethodPost, "/dashboard/finance-invoices/i/{id}/edit", draftEditSubmit},
	{nameDraftDelete, http.MethodGet, "/dashboard/finance-invoices/i/{id}/delete", draftDeleteForm},
	{nameDraftDeleteSub, http.MethodPost, "/dashboard/finance-invoices/i/{id}/delete", draftDeleteSubmit},
	{nameDraftPost, http.MethodGet, "/dashboard/finance-invoices/i/{id}/post", draftPostForm},
	{nameDraftPostSub, http.MethodPost, "/dashboard/finance-invoices/i/{id}/post", draftPostSubmit},
	{nameDraftPDF, http.MethodGet, "/dashboard/finance-invoices/i/{id}/pdf/file", draftPDF},
	{nameQuotationCreate, http.MethodGet, "/dashboard/finance-invoices/quotations/create", quotationCreateForm},
	{nameQuotationCreateSub, http.MethodPost, "/dashboard/finance-invoices/quotations/create", quotationCreateSubmit},
	{nameQuotationDetail, http.MethodGet, "/dashboard/finance-invoices/quotations/{id}", quotationDetailPage},
	{nameQuotationPDF, http.MethodGet, "/dashboard/finance-invoices/quotations/{id}/pdf/file", quotationPDF},
	{namePostedDetail, http.MethodGet, "/dashboard/finance-invoices/posted/{id}", postedDetailPage},
	{namePostedCancel, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/cancel", postedCancelForm},
	{namePostedCancelSub, http.MethodPost, "/dashboard/finance-invoices/posted/{id}/cancel", postedCancelSubmit},
	{namePostedPay, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/pay", postedPayForm},
	{namePostedPaySub, http.MethodPost, "/dashboard/finance-invoices/posted/{id}/pay", postedPaySubmit},
	{namePostedPDF, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/pdf/file", postedPDF},
	{nameCancelledDetail, http.MethodGet, "/dashboard/finance-invoices/cancelled/{id}", cancelledDetailPage},
	{nameCancelledPDF, http.MethodGet, "/dashboard/finance-invoices/cancelled/{id}/pdf/file", cancelledPDF},
	{nameBulkPDFs, http.MethodGet, "/dashboard/finance-invoices/bulk-pdfs", bulkPDFs},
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

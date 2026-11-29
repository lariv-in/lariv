package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const routeOwner = "finance_invoices"

const (
	nameHub                 = "hub"
	nameHubQuery            = "hub_query"
	nameQuotationsList      = "quotations_list"
	nameQuotationsListQ     = "quotations_list_query"
	nameDraftsList          = "drafts_list"
	nameDraftsListQ         = "drafts_list_query"
	namePostedList          = "posted_list"
	namePostedListQ         = "posted_list_query"
	namePostedExport        = "posted_export"
	nameCancelledList       = "cancelled_list"
	nameCancelledListQ      = "cancelled_list_query"
	nameDraftCreate         = "draft_create"
	nameDraftCreateSub      = "draft_create_submit"
	nameDraftDetail         = "draft_detail"
	nameDraftEdit           = "draft_edit"
	nameDraftEditSub        = "draft_edit_submit"
	nameDraftDelete         = "draft_delete"
	nameDraftDeleteSub      = "draft_delete_submit"
	nameDraftPost           = "draft_post"
	nameDraftPostSub        = "draft_post_submit"
	nameDraftPDF            = "draft_pdf"
	nameDraftPDFModal       = "draft_pdf_modal"
	nameQuotationCreate     = "quotation_create"
	nameQuotationCreateSub  = "quotation_create_submit"
	nameQuotationDetail     = "quotation_detail"
	nameQuotationEdit       = "quotation_edit"
	nameQuotationEditSub    = "quotation_edit_submit"
	nameQuotationDelete     = "quotation_delete"
	nameQuotationDeleteSub  = "quotation_delete_submit"
	nameQuotationToDraft    = "quotation_to_draft"
	nameQuotationToDraftSub = "quotation_to_draft_submit"
	nameQuotationPDF        = "quotation_pdf"
	nameQuotationPDFModal   = "quotation_pdf_modal"
	namePostedDetail        = "posted_detail"
	namePostedResetDraft    = "posted_reset_draft"
	namePostedResetDraftSub = "posted_reset_draft_submit"
	namePostedCancel        = "posted_cancel"
	namePostedCancelSub     = "posted_cancel_submit"
	namePostedPay           = "posted_pay"
	namePostedPaySub        = "posted_pay_submit"
	namePostedPDF           = "posted_pdf"
	namePostedPDFModal      = "posted_pdf_modal"
	nameCancelledDetail     = "cancelled_detail"
	nameCancelledPDF        = "cancelled_pdf"
	nameCancelledPDFModal   = "cancelled_pdf_modal"
	nameBulkPDFs            = "bulk_pdfs"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

var routeTable = []routeSpec{
	{nameHub, http.MethodGet, "/dashboard/finance-invoices", draftsListPage},
	{nameHubQuery, httplib.MethodQuery, "/dashboard/finance-invoices", draftsListPage},
	{nameQuotationsList, http.MethodGet, "/dashboard/finance-invoices/quotations", quotationsListPage},
	{nameQuotationsListQ, httplib.MethodQuery, "/dashboard/finance-invoices/quotations", quotationsListPage},
	{nameDraftsList, http.MethodGet, "/dashboard/finance-invoices/drafts", draftsListPage},
	{nameDraftsListQ, httplib.MethodQuery, "/dashboard/finance-invoices/drafts", draftsListPage},
	{namePostedList, http.MethodGet, "/dashboard/finance-invoices/posted", postedListPage},
	{namePostedListQ, httplib.MethodQuery, "/dashboard/finance-invoices/posted", postedListPage},
	{namePostedExport, http.MethodGet, "/dashboard/finance-invoices/posted/export.xlsx", postedExportXLSX},
	{nameCancelledList, http.MethodGet, "/dashboard/finance-invoices/cancelled", cancelledListPage},
	{nameCancelledListQ, httplib.MethodQuery, "/dashboard/finance-invoices/cancelled", cancelledListPage},
	{nameDraftCreate, http.MethodGet, "/dashboard/finance-invoices/create", draftCreateForm},
	{nameDraftCreateSub, http.MethodPost, "/dashboard/finance-invoices/create", draftCreateSubmit},
	{nameDraftDetail, http.MethodGet, "/dashboard/finance-invoices/i/{id}", draftDetailPage},
	{nameDraftEdit, http.MethodGet, "/dashboard/finance-invoices/i/{id}/edit", draftEditForm},
	{nameDraftEditSub, http.MethodPost, "/dashboard/finance-invoices/i/{id}/edit", draftEditSubmit},
	{nameDraftDelete, http.MethodGet, "/dashboard/finance-invoices/i/{id}/delete", draftDeleteForm},
	{nameDraftDeleteSub, http.MethodPost, "/dashboard/finance-invoices/i/{id}/delete", draftDeleteSubmit},
	{nameDraftPost, http.MethodGet, "/dashboard/finance-invoices/i/{id}/post", draftPostForm},
	{nameDraftPostSub, http.MethodPost, "/dashboard/finance-invoices/i/{id}/post", draftPostSubmit},
	{nameDraftPDFModal, http.MethodGet, "/dashboard/finance-invoices/i/{id}/pdf", draftPDFModal},
	{nameDraftPDF, http.MethodGet, "/dashboard/finance-invoices/i/{id}/pdf/file", draftPDF},
	{nameQuotationCreate, http.MethodGet, "/dashboard/finance-invoices/quotations/create", quotationCreateForm},
	{nameQuotationCreateSub, http.MethodPost, "/dashboard/finance-invoices/quotations/create", quotationCreateSubmit},
	{nameQuotationDetail, http.MethodGet, "/dashboard/finance-invoices/quotations/{id}", quotationDetailPage},
	{nameQuotationEdit, http.MethodGet, "/dashboard/finance-invoices/quotations/{id}/edit", quotationEditForm},
	{nameQuotationEditSub, http.MethodPost, "/dashboard/finance-invoices/quotations/{id}/edit", quotationEditSubmit},
	{nameQuotationDelete, http.MethodGet, "/dashboard/finance-invoices/quotations/{id}/delete", quotationDeleteForm},
	{nameQuotationDeleteSub, http.MethodPost, "/dashboard/finance-invoices/quotations/{id}/delete", quotationDeleteSubmit},
	{nameQuotationToDraft, http.MethodGet, "/dashboard/finance-invoices/quotations/{id}/create-draft", quotationToDraftForm},
	{nameQuotationToDraftSub, http.MethodPost, "/dashboard/finance-invoices/quotations/{id}/create-draft", quotationToDraftSubmit},
	{nameQuotationPDFModal, http.MethodGet, "/dashboard/finance-invoices/quotations/{id}/pdf", quotationPDFModal},
	{nameQuotationPDF, http.MethodGet, "/dashboard/finance-invoices/quotations/{id}/pdf/file", quotationPDF},
	{namePostedDetail, http.MethodGet, "/dashboard/finance-invoices/posted/{id}", postedDetailPage},
	{namePostedResetDraft, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/reset-draft", postedResetDraftForm},
	{namePostedResetDraftSub, http.MethodPost, "/dashboard/finance-invoices/posted/{id}/reset-draft", postedResetDraftSubmit},
	{namePostedCancel, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/cancel", postedCancelForm},
	{namePostedCancelSub, http.MethodPost, "/dashboard/finance-invoices/posted/{id}/cancel", postedCancelSubmit},
	{namePostedPay, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/pay", postedPayForm},
	{namePostedPaySub, http.MethodPost, "/dashboard/finance-invoices/posted/{id}/pay", postedPaySubmit},
	{namePostedPDFModal, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/pdf", postedPDFModal},
	{namePostedPDF, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/pdf/file", postedPDF},
	{nameCancelledDetail, http.MethodGet, "/dashboard/finance-invoices/cancelled/{id}", cancelledDetailPage},
	{nameCancelledPDFModal, http.MethodGet, "/dashboard/finance-invoices/cancelled/{id}/pdf", cancelledPDFModal},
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
	return financecommon.RoutePath(app, routeOwner, name, values...)
}

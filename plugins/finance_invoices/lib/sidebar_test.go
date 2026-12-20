package lib

import (
	"bytes"
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestInvoiceLogChromeSidebar(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	SeedExtensions(app)
	app.SetItem(DetailMenuItem{
		Key:   "logs",
		Title: "Logs",
		Order: 20,
		Href: func(_ *core.App, _ DetailKind, id int64) string {
			return "/dashboard/finance-invoices/posted/" + strconv.FormatInt(id, 10) + "/logs"
		},
	}, "finance_invoices", "detail_menu_items", "logs")
	if err := installRoutes(app); err != nil {
		t.Fatalf("installRoutes: %v", err)
	}
	app.SetItem(financeaccounts.SidebarItem{
		Key:   "invoices",
		Label: "Invoices",
		Order: 100,
		Children: []financeaccounts.SidebarItem{
			{Key: "invoices-posted", Label: "Posted Invoices", Order: 30, RouteKey: routeKey(app, namePostedList)},
		},
	}, "finance_accounts", "sidebar_items", "invoices")

	chrome := InvoiceLogChrome(app, KindPosted, 9, "INV-9")
	var buf bytes.Buffer
	if err := chrome.Sidebar.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-sidebar-menu title="Posted invoice: INV-9">`,
		`href="/dashboard/finance-invoices/posted/9"`,
		`Posted Invoice Detail`,
		`href="/dashboard/finance-invoices/posted/9/payments"`,
		`Payments`,
		`href="/dashboard/finance-invoices/posted/9/logs" active`,
		`Logs`,
		`<lariv-sidebar-menu title="Accounting">`,
		`href="/dashboard/finance-invoices/posted" active`,
		`Posted Invoices`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("sidebar missing %q\n%s", want, html)
		}
	}
	var payBuf bytes.Buffer
	if err := invoiceSidebarPayments(app, 9, "INV-9").Render(context.Background(), &payBuf); err != nil {
		t.Fatalf("render payments sidebar: %v", err)
	}
	if !strings.Contains(payBuf.String(), `href="/dashboard/finance-invoices/posted/9/payments" active`) {
		t.Fatalf("expected Payments link to be active:\n%s", payBuf.String())
	}
	if chrome.CrumbLabel != "INV-9" {
		t.Fatalf("crumb = %q", chrome.CrumbLabel)
	}
	if chrome.DetailHref != "/dashboard/finance-invoices/posted/9" {
		t.Fatalf("detail href = %q", chrome.DetailHref)
	}
	if chrome.ListHref != "/dashboard/finance-invoices/posted" {
		t.Fatalf("list href = %q", chrome.ListHref)
	}
}

func TestQuotationDetailSidebar(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	SeedExtensions(app)
	app.SetItem(DetailMenuItem{
		Key:   "logs",
		Title: "Logs",
		Order: 20,
		Href: func(_ *core.App, _ DetailKind, id int64) string {
			return "/dashboard/finance-invoices/quotations/" + strconv.FormatInt(id, 10) + "/logs"
		},
	}, "finance_invoices", "detail_menu_items", "logs")
	if err := installRoutes(app); err != nil {
		t.Fatalf("installRoutes: %v", err)
	}

	var buf bytes.Buffer
	if err := invoiceSidebarNumbered(app, KindQuotation, 4, "QT/4").Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-sidebar-menu title="Quotation: Quotation QT/4">`,
		`href="/dashboard/finance-invoices/quotations/4" active`,
		`Quotation Detail`,
		`href="/dashboard/finance-invoices/quotations/4/logs"`,
		`Logs`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("sidebar missing %q\n%s", want, html)
		}
	}
	if strings.Contains(html, `href="/dashboard/finance-invoices/quotations/4/logs" active`) {
		t.Fatalf("logs link should be inactive\n%s", html)
	}
}

func TestInvoiceSectionCrumbs(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	if err := installRoutes(app); err != nil {
		t.Fatalf("installRoutes: %v", err)
	}

	detail := invoiceSectionCrumbs(app, KindQuotation, 4, "QT/4", "")
	if len(detail) != 2 || detail[0].Label != "Invoices" || detail[0].Href != "/dashboard/finance-invoices/quotations" || detail[1].Label != "Quotation QT/4" || detail[1].Href != "" {
		t.Fatalf("quotation crumbs = %+v", detail)
	}
	draft := invoiceSectionCrumbs(app, KindDraft, 3, "", "")
	if len(draft) != 2 || draft[1].Label != "Draft invoice #3" {
		t.Fatalf("draft crumbs = %+v", draft)
	}
	cancel := invoiceSectionCrumbs(app, KindPosted, 9, "INV-9", "Cancel")
	if len(cancel) != 3 || cancel[1].Label != "INV-9" || cancel[1].Href != "/dashboard/finance-invoices/posted/9" || cancel[2].Label != "Cancel" {
		t.Fatalf("cancel crumbs = %+v", cancel)
	}
}

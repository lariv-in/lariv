package lib

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_invoices/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	customer "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type testActorKey struct{}

func testGuard(_ *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(r.Header.Get("X-Test-User"), ":")
		var actor usersLib.Actor
		if len(parts) > 0 {
			actor.UserID, _ = strconv.ParseInt(parts[0], 10, 64)
		}
		if len(parts) > 1 {
			actor.Role = parts[1]
		}
		if len(parts) > 2 {
			actor.Superuser = parts[2] == "1"
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), testActorKey{}, actor)))
	})
}

func testCurrentUser(ctx context.Context) (int64, string, bool, bool) {
	actor, ok := ctx.Value(testActorKey{}).(usersLib.Actor)
	if !ok || actor.UserID == 0 {
		return 0, "", false, false
	}
	return actor.UserID, actor.Role, actor.Superuser, true
}

func TestInvoiceRoutesAndValidation422(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
	app.SetItem(&map[string]any{}, "finance_accounts", "source_docs")
	app.SetItem(&map[string]any{}, "finance_transacting_parties", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_transacting_parties", "journal_sections")
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)
	_ = webcomponents.RegisterEmbedded(app)
	_ = webcomponents.RegisterRoutes(app)
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	_ = codemirror.RegisterComponents(app)
	_ = codemirror.SeedDefaultLanguages(app)
	_ = httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	}))
	SeedExtensions(app)
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	key, _ := httplib.Key(app, routeOwner, nameDraftCreateSub)
	r, _ := routes[key](app)

	exportKey, _ := httplib.Key(app, routeOwner, namePostedExport)
	exportRoute, exportErr := routes[exportKey](app)
	if exportErr != nil || exportRoute.Path != "/dashboard/finance-invoices/posted/export.xlsx" {
		t.Fatalf("posted export route not registered: key=%q err=%v", exportKey, exportErr)
	}

	req := httptest.NewRequest(http.MethodPost, routePath(app, nameDraftCreateSub), strings.NewReader("transacting_party_id=0&datetime=bad&lines=[]"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:admin:1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec := httptest.NewRecorder()
	r.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || strings.Contains(rec.Body.String(), "<lariv-modal>") {
		t.Fatalf("POST invalid status=%d body=%s", rec.Code, rec.Body.String())
	}

	app.SetItem(customer.TransactingPartyDisplayNameFunc(func(_ context.Context, id int64) string {
		if id == 42 {
			return "Acme Corp"
		}
		return ""
	}), "transacting_party", "services", "display_name")

	req2 := httptest.NewRequest(http.MethodPost, routePath(app, nameDraftCreateSub), strings.NewReader("transacting_party_id=42&datetime=bad&lines=[]"))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.Header.Set("X-Test-User", "1:admin:1")
	req2.Header.Set("Sec-Fetch-Dest", "empty")
	rec2 := httptest.NewRecorder()
	r.Handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST invalid with party status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	if !strings.Contains(rec2.Body.String(), `display="Acme Corp"`) {
		t.Fatalf("expected transacting_party display attribute on re-render, got:\n%s", rec2.Body.String())
	}

	draftKey, _ := httplib.Key(app, routeOwner, nameDraftCreate)
	draftRoute, _ := routes[draftKey](app)
	draftReq := httptest.NewRequest(http.MethodGet, routePath(app, nameDraftCreate), nil)
	draftReq.Header.Set("X-Test-User", "1:admin:1")
	draftRec := httptest.NewRecorder()
	draftRoute.Handler.ServeHTTP(draftRec, draftReq)
	if draftRec.Code != http.StatusOK {
		t.Fatalf("GET draft create status=%d body=%s", draftRec.Code, draftRec.Body.String())
	}
	if !strings.Contains(draftRec.Body.String(), `<lariv-input-key-value name="references" label="References" value="[]"`) {
		t.Fatalf("expected default empty references on draft create form, got:\n%s", draftRec.Body.String())
	}

	quotKey, _ := httplib.Key(app, routeOwner, nameQuotationCreate)
	quotRoute, _ := routes[quotKey](app)
	quotReq := httptest.NewRequest(http.MethodGet, routePath(app, nameQuotationCreate), nil)
	quotReq.Header.Set("X-Test-User", "1:admin:1")
	quotRec := httptest.NewRecorder()
	quotRoute.Handler.ServeHTTP(quotRec, quotReq)
	if quotRec.Code != http.StatusOK {
		t.Fatalf("GET quotation create status=%d body=%s", quotRec.Code, quotRec.Body.String())
	}
	if !strings.Contains(quotRec.Body.String(), `<lariv-input-key-value name="references" label="References" value="[]"`) {
		t.Fatalf("expected default empty references on quotation create form, got:\n%s", quotRec.Body.String())
	}
}

func TestDuplicateButtonAndRoutes(t *testing.T) {
	var buf bytes.Buffer
	err := fragments.DetailPage(fragments.DetailView{
		Title:           "Draft invoice #7",
		PDFHref:         "/dashboard/finance-invoices/i/7/pdf",
		DuplicateAction: "/dashboard/finance-invoices/i/7/duplicate",
		EditHref:        "/dashboard/finance-invoices/i/7/edit",
		CreateDraftHref: "/dashboard/finance-invoices/quotations/7/create-draft",
		PostHref:        "/dashboard/finance-invoices/i/7/post",
		NewDraftHref:    "/dashboard/finance-invoices/posted/7/new-draft",
		ResetDraftHref:  "/dashboard/finance-invoices/posted/7/reset-draft",
		CancelHref:      "/dashboard/finance-invoices/posted/7/cancel",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("DetailPage.Render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/i/7/pdf" icon="file-type-pdf" aria-label="PDF" title="PDF" shape="square" variant="plain"></lariv-button-modal>`,
		`<lariv-button-post slot="actions" action="/dashboard/finance-invoices/i/7/duplicate" icon="copy" aria-label="Duplicate" title="Duplicate" shape="square" variant="plain"></lariv-button-post>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/i/7/edit" icon="pencil" aria-label="Edit" title="Edit" shape="square" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/quotations/7/create-draft" icon="file-plus" aria-label="Create Draft" title="Create Draft" shape="square" variant="primary"></lariv-button-modal>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/i/7/post" icon="send" aria-label="Post" title="Post" shape="square" variant="primary"></lariv-button-modal>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/posted/7/new-draft" icon="file-plus" aria-label="New Draft" title="New Draft" shape="square" variant="primary"></lariv-button-modal>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/posted/7/reset-draft" icon="arrow-back-up" aria-label="Reset to Draft" title="Reset to Draft" shape="square" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/posted/7/cancel" icon="ban" aria-label="Cancel" title="Cancel" shape="square" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("DetailPage missing icon button %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "Record Payment") {
		t.Fatalf("DetailPage must not render removed Record Payment button:\n%s", html)
	}

	var emptyBuf bytes.Buffer
	if err := fragments.DetailPage(fragments.DetailView{Title: "Draft invoice #7"}).Render(context.Background(), &emptyBuf); err != nil {
		t.Fatalf("DetailPage.Render empty: %v", err)
	}
	if strings.Contains(emptyBuf.String(), `icon="copy"`) {
		t.Fatalf("DetailPage rendered duplicate button when DuplicateAction is empty:\n%s", emptyBuf.String())
	}

	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
	app.SetItem(&map[string]any{}, "finance_accounts", "source_docs")
	app.SetItem(&map[string]any{}, "finance_transacting_parties", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_transacting_parties", "journal_sections")
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)
	_ = webcomponents.RegisterEmbedded(app)
	_ = webcomponents.RegisterRoutes(app)
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	_ = codemirror.RegisterComponents(app)
	_ = codemirror.SeedDefaultLanguages(app)
	_ = httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	}))
	SeedExtensions(app)
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	key, err := httplib.Key(app, routeOwner, nameDraftDuplicate)
	if err != nil {
		t.Fatalf("httplib.Key(%q): %v", nameDraftDuplicate, err)
	}
	rt, err := routes[key](app)
	if err != nil {
		t.Fatalf("route %q: %v", nameDraftDuplicate, err)
	}
	if rt.Method != http.MethodPost || rt.Path != "/dashboard/finance-invoices/i/{id}/duplicate" {
		t.Fatalf("route %q = (%s %s), want (POST /dashboard/finance-invoices/i/{id}/duplicate)", nameDraftDuplicate, rt.Method, rt.Path)
	}

	for _, removed := range []string{"quotation_duplicate", "posted_duplicate", "cancelled_duplicate"} {
		if _, err := httplib.Key(app, routeOwner, removed); err == nil {
			t.Fatalf("expected route %q to be removed", removed)
		}
	}
}

func TestInvoiceStatusUIAndRoutes(t *testing.T) {
	if s, ok := invoiceStatusFromSlug("not-sent"); !ok || s != StatusNotSent {
		t.Fatalf("invoiceStatusFromSlug(not-sent) = (%q, %v)", s, ok)
	}
	if s, ok := invoiceStatusFromSlug("sent"); !ok || s != StatusSent {
		t.Fatalf("invoiceStatusFromSlug(sent) = (%q, %v)", s, ok)
	}
	if s, ok := invoiceStatusFromSlug("partially-paid"); !ok || s != StatusPartiallyPaid {
		t.Fatalf("invoiceStatusFromSlug(partially-paid) = (%q, %v)", s, ok)
	}
	if s, ok := invoiceStatusFromSlug("paid"); !ok || s != StatusPaid {
		t.Fatalf("invoiceStatusFromSlug(paid) = (%q, %v)", s, ok)
	}
	if invoiceStatusAllowedForKind(KindDraft, StatusPartiallyPaid) || invoiceStatusAllowedForKind(KindQuotation, StatusPartiallyPaid) || invoiceStatusAllowedForKind(KindCancelled, StatusPartiallyPaid) {
		t.Fatal("expected Partially Paid to be disallowed on non-posted invoices")
	}
	if !invoiceStatusAllowedForKind(KindPosted, StatusPartiallyPaid) {
		t.Fatal("expected Partially Paid to be allowed on posted invoices")
	}
	if _, ok := invoiceStatusFromSlug("unknown"); ok {
		t.Fatal("expected unknown status slug to fail")
	}

	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
	app.SetItem(&map[string]any{}, "finance_accounts", "source_docs")
	app.SetItem(&map[string]any{}, "finance_transacting_parties", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_transacting_parties", "journal_sections")
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)
	_ = webcomponents.RegisterEmbedded(app)
	_ = webcomponents.RegisterRoutes(app)
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	_ = codemirror.RegisterComponents(app)
	_ = codemirror.SeedDefaultLanguages(app)
	_ = httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	}))
	SeedExtensions(app)
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	statusCases := []struct {
		name   string
		method string
		path   string
	}{
		{nameDraftStatus, http.MethodPost, "/dashboard/finance-invoices/i/{id}/status/{slug}"},
		{nameQuotationStatus, http.MethodPost, "/dashboard/finance-invoices/quotations/{id}/status/{slug}"},
		{namePostedStatus, http.MethodPost, "/dashboard/finance-invoices/posted/{id}/status/{slug}"},
		{nameCancelledStatus, http.MethodPost, "/dashboard/finance-invoices/cancelled/{id}/status/{slug}"},
		{namePostedPartialPaid, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/partially-paid"},
		{namePostedPartialPaidSub, http.MethodPost, "/dashboard/finance-invoices/posted/{id}/partially-paid"},
		{namePostedPayments, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/payments"},
		{namePostedPaymentCreate, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/payments/create"},
		{namePostedPaymentCreateSub, http.MethodPost, "/dashboard/finance-invoices/posted/{id}/payments/create"},
		{namePostedPaymentEdit, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/payments/{paymentRowID}/edit"},
		{namePostedPaymentEditSub, http.MethodPost, "/dashboard/finance-invoices/posted/{id}/payments/{paymentRowID}/edit"},
		{namePostedPaymentDelete, http.MethodGet, "/dashboard/finance-invoices/posted/{id}/payments/{paymentRowID}/delete"},
		{namePostedPaymentDeleteSub, http.MethodPost, "/dashboard/finance-invoices/posted/{id}/payments/{paymentRowID}/delete"},
	}
	for _, tc := range statusCases {
		key, err := httplib.Key(app, routeOwner, tc.name)
		if err != nil {
			t.Fatalf("httplib.Key(%q): %v", tc.name, err)
		}
		rt, err := routes[key](app)
		if err != nil {
			t.Fatalf("route %q: %v", tc.name, err)
		}
		if rt.Method != tc.method || rt.Path != tc.path {
			t.Fatalf("route %q = (%s %s), want (%s %s)", tc.name, rt.Method, rt.Path, tc.method, tc.path)
		}
	}
	for _, removed := range []string{"posted_pay", "posted_pay_submit", "posted_status_confirm"} {
		if _, err := httplib.Key(app, routeOwner, removed); err == nil {
			t.Fatalf("expected removed route %q not to be registered", removed)
		}
	}

	actions := invoiceStatusActions(app, KindPosted, "7", StatusNotSent)
	if len(actions) != 3 || actions[0].Label != StatusSent || actions[1].Label != StatusPartiallyPaid || actions[2].Label != StatusPaid {
		t.Fatalf("unexpected status actions for posted Not Sent: %+v", actions)
	}
	if actions[0].Modal || actions[0].Action != "/dashboard/finance-invoices/posted/7/status/sent" {
		t.Fatalf("unexpected Sent action: %+v", actions[0])
	}
	if !actions[1].Modal || actions[1].Action != "/dashboard/finance-invoices/posted/7/partially-paid" {
		t.Fatalf("unexpected Partially Paid action: %+v", actions[1])
	}
	if actions[2].Modal || actions[2].Action != "/dashboard/finance-invoices/posted/7/status/paid" {
		t.Fatalf("unexpected Paid action: %+v", actions[2])
	}

	awayActions := invoiceStatusActions(app, KindPosted, "7", StatusPartiallyPaid)
	if len(awayActions) != 3 {
		t.Fatalf("expected 3 away actions from Partially Paid, got %+v", awayActions)
	}
	for _, a := range awayActions {
		if a.Modal || !strings.Contains(a.Action, "/posted/7/status/") {
			t.Fatalf("expected direct POST action when leaving Partially Paid, got %+v", a)
		}
	}

	for _, k := range []DetailKind{KindDraft, KindQuotation, KindCancelled} {
		for _, a := range invoiceStatusActions(app, k, "7", StatusNotSent) {
			if a.Label == StatusPartiallyPaid {
				t.Fatalf("unexpected Partially Paid button on %s invoice", k)
			}
		}
	}

	var buf bytes.Buffer
	err := fragments.DetailPage(fragments.DetailView{
		Title:            "Posted invoice INV-7",
		Number:           "INV-7",
		Status:           StatusNotSent,
		StatusColor:      invoiceStatusColor(StatusNotSent),
		StatusActions:    actions,
		IsOverdue:        true,
		OverdueText:      "Overdue by 2d 3h",
		PaidAmount:       "40.00",
		RemainingBalance: "60.00",
		PaidAmounts: []fragments.DetailPaidAmountRow{
			{Amount: "40.00", PaymentNumber: "PAY/1", PaymentHref: "/dashboard/finance-payments/payments/9", CreatedAt: "2026-12-20 10:00"},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("DetailPage.Render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-field-text label="Status">`,
		`Not Sent`,
		`<lariv-field-text label="Overdue">`,
		`Overdue by 2d 3h`,
		`<lariv-button-post slot="actions" action="/dashboard/finance-invoices/posted/7/status/sent" label="Sent" variant="outline"`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/posted/7/partially-paid" label="Partially Paid" variant="outline"`,
		`<lariv-button-post slot="actions" action="/dashboard/finance-invoices/posted/7/status/paid" label="Paid" variant="outline"`,
		`<lariv-field-text label="Paid Amount">40.00</lariv-field-text>`,
		`<lariv-field-text label="Remaining Balance">60.00</lariv-field-text>`,
		`<lariv-table title="Paid Amounts"`,
		`PAY/1`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("DetailPage missing %q:\n%s", want, html)
		}
	}

	var ppBuf bytes.Buffer
	if err := fragments.PartiallyPaidForm(fragments.PartiallyPaidFormView{
		Title:         "Mark Partially Paid",
		Action:        "/dashboard/finance-invoices/posted/7/partially-paid",
		InvoiceNumber: "INV-7",
		InvoiceTotal:  "100.00",
		PaymentPicker: "/dashboard/finance-payments/payments/select?for=partial_payment&transacting_party_id=5",
		Amount:        "40.00",
	}).Render(context.Background(), &ppBuf); err != nil {
		t.Fatalf("PartiallyPaidForm.Render: %v", err)
	}
	ppHTML := ppBuf.String()
	for _, want := range []string{
		`name="payment_id"`,
		`label="Payment"`,
		`name="amount"`,
		`label="Paid Amount"`,
		`required`,
		`/dashboard/finance-payments/payments/select?for=partial_payment&amp;transacting_party_id=5`,
	} {
		if !strings.Contains(ppHTML, want) {
			t.Fatalf("PartiallyPaidForm missing %q:\n%s", want, ppHTML)
		}
	}
	if strings.Contains(ppHTML, "(optional)") {
		t.Fatalf("PartiallyPaidForm payment field must be required, got:\n%s", ppHTML)
	}

	var payPageBuf bytes.Buffer
	if err := fragments.PostedPaymentsPage(fragments.PostedPaymentsView{
		Title:            "Payments for INV-7",
		InvoiceNumber:    "INV-7",
		Status:           StatusPartiallyPaid,
		StatusColor:      invoiceStatusColor(StatusPartiallyPaid),
		Total:            "100.00",
		PaidAmount:       "40.00",
		RemainingBalance: "60.00",
		CreateHref:       "/dashboard/finance-invoices/posted/7/payments/create",
		Rows: []fragments.PostedPaymentRow{{
			ID:            "1",
			Amount:        "40.00",
			PaymentNumber: "PAY/1",
			PaymentHref:   "/dashboard/finance-payments/payments/9",
			CreatedAt:     "2026-12-20 10:00",
			EditHref:      "/dashboard/finance-invoices/posted/7/payments/1/edit",
			DeleteHref:    "/dashboard/finance-invoices/posted/7/payments/1/delete",
		}},
	}).Render(context.Background(), &payPageBuf); err != nil {
		t.Fatalf("PostedPaymentsPage.Render: %v", err)
	}
	payPageHTML := payPageBuf.String()
	for _, want := range []string{
		`Payments for INV-7`,
		`/dashboard/finance-invoices/posted/7/payments/create`,
		`/dashboard/finance-invoices/posted/7/payments/1/edit`,
		`/dashboard/finance-invoices/posted/7/payments/1/delete`,
		`/dashboard/finance-payments/payments/9`,
		`PAY/1`,
		`40.00`,
		`60.00`,
	} {
		if !strings.Contains(payPageHTML, want) {
			t.Fatalf("PostedPaymentsPage missing %q:\n%s", want, payPageHTML)
		}
	}

	var formBuf bytes.Buffer
	if err := fragments.InvoiceForm(fragments.InvoiceFormView{
		Title:     "New Draft Invoice",
		Action:    "/dashboard/finance-invoices/create",
		Submit:    "Create Draft",
		Status:    StatusSent,
		Statuses:  invoiceStatusOptions(StatusSent),
		LinesJSON: "[]",
	}).Render(context.Background(), &formBuf); err != nil {
		t.Fatalf("InvoiceForm.Render: %v", err)
	}
	if !strings.Contains(formBuf.String(), `<lariv-input-select name="status" label="Status" value="Sent">`) {
		t.Fatalf("InvoiceForm missing status select:\n%s", formBuf.String())
	}

	var hubBuf bytes.Buffer
	if err := fragments.HubPage(fragments.HubView{
		Title:       "Posted Invoices",
		ShowOverdue: true,
		Rows: []fragments.HubRow{{
			Number:      "INV-7",
			Status:      StatusSent,
			StatusColor: invoiceStatusColor(StatusSent),
			IsOverdue:   true,
			OverdueText: "Overdue by 2d 3h",
		}},
	}).Render(context.Background(), &hubBuf); err != nil {
		t.Fatalf("HubPage.Render: %v", err)
	}
	if !strings.Contains(hubBuf.String(), "Overdue by 2d 3h") {
		t.Fatalf("HubPage missing overdue badge:\n%s", hubBuf.String())
	}
}

func TestComputeOverdue(t *testing.T) {
	due := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

	if ok, txt := computeOverdue(nil, StatusNotSent, time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), time.UTC); ok || txt != "" {
		t.Fatalf("nil due date = (%v, %q), want (false, \"\")", ok, txt)
	}
	if ok, txt := computeOverdue(&due, StatusPaid, time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), time.UTC); ok || txt != "" {
		t.Fatalf("paid invoice = (%v, %q), want (false, \"\")", ok, txt)
	}
	if ok, txt := computeOverdue(&due, StatusSent, time.Date(2026, 12, 9, 23, 59, 0, 0, time.UTC), time.UTC); ok || txt != "" {
		t.Fatalf("before midnight = (%v, %q), want (false, \"\")", ok, txt)
	}
	if ok, txt := computeOverdue(&due, StatusSent, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), time.UTC); ok || txt != "" {
		t.Fatalf("exact midnight = (%v, %q), want (false, \"\")", ok, txt)
	}
	if ok, txt := computeOverdue(&due, StatusSent, time.Date(2026, 12, 12, 3, 15, 0, 0, time.UTC), time.UTC); !ok || txt != "Overdue by 2d 3h" {
		t.Fatalf("after midnight = (%v, %q), want (true, %q)", ok, txt, "Overdue by 2d 3h")
	}
	if ok, txt := computeOverdue(&due, StatusNotSent, time.Date(2026, 12, 10, 0, 25, 0, 0, time.UTC), time.UTC); !ok || txt != "Overdue by 25m" {
		t.Fatalf("25m after midnight = (%v, %q), want (true, %q)", ok, txt, "Overdue by 25m")
	}
}

func TestPaymentTermFormDetailAndParser(t *testing.T) {
	lines, err := parsePaymentTermJSON(`[{"date_kind":"relative","due_days":"30","amount_kind":"percentage","amount_percentage":"50"},{"date_kind":"absolute","due_date":"2026-12-31","amount_kind":"absolute","amount":"250.50"}]`)
	if err != nil {
		t.Fatalf("parsePaymentTermJSON valid: %v", err)
	}
	if len(lines) != 2 || lines[0].DueDays != "30" || lines[0].AmountPercentage != "50" || lines[1].DueDate != "2026-12-31" || lines[1].Amount != "250.50" {
		t.Fatalf("unexpected parsed lines: %+v", lines)
	}
	if empty, err := parsePaymentTermJSON("[]"); err != nil || len(empty) != 0 {
		t.Fatalf("parsePaymentTermJSON empty = (%+v, %v)", empty, err)
	}
	if _, err := parsePaymentTermJSON(`[{"date_kind":"absolute","due_date":"bad","amount_kind":"percentage","amount_percentage":"50"}]`); err == nil {
		t.Fatal("expected error for invalid due_date")
	}

	var formBuf bytes.Buffer
	if err := fragments.InvoiceForm(fragments.InvoiceFormView{
		Title:           "New Draft Invoice",
		Action:          "/dashboard/finance-invoices/create",
		Submit:          "Create Draft",
		Status:          StatusNotSent,
		Statuses:        invoiceStatusOptions(StatusNotSent),
		PaymentTermJSON: `[{"date_kind":"relative","due_days":"15","amount_kind":"percentage","amount_percentage":"100"}]`,
		LinesJSON:       "[]",
	}).Render(context.Background(), &formBuf); err != nil {
		t.Fatalf("InvoiceForm.Render: %v", err)
	}
	if !strings.Contains(formBuf.String(), `<lariv-input-payment-term id="payment_term" name="payment_term" label="Payment Term"`) {
		t.Fatalf("InvoiceForm missing payment term component:\n%s", formBuf.String())
	}

	var detailBuf bytes.Buffer
	if err := fragments.DetailPage(fragments.DetailView{
		Title:  "Posted invoice INV-9",
		Number: "INV-9",
		PaymentTermLines: []fragments.DetailPaymentTermLine{
			{DueDate: "31 Dec 2026", Amount: "500.00"},
		},
	}).Render(context.Background(), &detailBuf); err != nil {
		t.Fatalf("DetailPage.Render: %v", err)
	}
	detailHTML := detailBuf.String()
	for _, want := range []string{`<lariv-table title="Payment Term"`, `<span>Due Date</span>`, `<span>Amount</span>`, `<span>31 Dec 2026</span>`, `<span>500.00</span>`} {
		if !strings.Contains(detailHTML, want) {
			t.Fatalf("DetailPage missing %q:\n%s", want, detailHTML)
		}
	}

	if !strings.Contains(defaultPaymentTermJSON, `"due_days":"15"`) || !strings.Contains(defaultPaymentTermJSON, `"amount_percentage":"100"`) {
		t.Fatalf("unexpected defaultPaymentTermJSON: %s", defaultPaymentTermJSON)
	}
}

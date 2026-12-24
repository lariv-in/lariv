package lib

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func routeHandler(t *testing.T, app *core.App, name string) http.Handler {
	t.Helper()
	key, err := httplib.Key(app, routeOwner, name)
	if err != nil {
		t.Fatalf("httplib.Key(%q): %v", name, err)
	}
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok || routes == nil {
		t.Fatal("routes not found")
	}
	getter, ok := (*routes)[key]
	if !ok || getter == nil {
		t.Fatalf("route %q not mounted", key)
	}
	route, err := getter(app)
	if err != nil {
		t.Fatalf("route %q getter: %v", key, err)
	}
	return route.Handler
}

func TestRoutesAndGuards(t *testing.T) {
	app := newTestApp(t)

	// Unauthenticated -> 401
	req := httptest.NewRequest(http.MethodGet, routePath(app, nameAccountsList), nil)
	rec := httptest.NewRecorder()
	routeHandler(t, app, nameAccountsList).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", rec.Code)
	}

	// Non-superuser -> 403
	req = httptest.NewRequest(http.MethodGet, routePath(app, nameAccountsList), nil)
	req.Header.Set("X-Test-User", "2:user:0")
	rec = httptest.NewRecorder()
	routeHandler(t, app, nameAccountsList).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-superuser status = %d, want 403", rec.Code)
	}

	// Superuser GET create on full-page route even with Sec-Fetch-Dest: empty -> full document shell (not partial)
	req = httptest.NewRequest(http.MethodGet, routePath(app, nameAccountCreate), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec = httptest.NewRecorder()
	routeHandler(t, app, nameAccountCreate).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<lariv-layout-topbar>") {
		t.Fatalf("GET full-page route with Sec-Fetch-Dest=empty status=%d, expected full shell", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	// Superuser GET create modal (partial) -> wraps in <lariv-modal>
	req = httptest.NewRequest(http.MethodGet, routePath(app, nameAccountCreate+"_partial"), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	rec = httptest.NewRecorder()
	routeHandler(t, app, nameAccountCreate+"_partial").ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET create modal status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "<lariv-modal>") {
		t.Fatalf("expected <lariv-modal> in GET modal response")
	}

	// Superuser POST create with validation error -> 422 and NO double <lariv-modal>
	req = httptest.NewRequest(http.MethodPost, routePath(app, nameAccountCreateSubmit), strings.NewReader("name=&code=abc"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:admin:1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec = httptest.NewRecorder()
	routeHandler(t, app, nameAccountCreateSubmit).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST invalid status = %d, want 422; body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "<lariv-modal>") {
		t.Fatalf("422 error response must not wrap in <lariv-modal>")
	}
}

func TestSidebarOrdering(t *testing.T) {
	app := newTestApp(t)
	app.SetItem(SidebarItem{Key: "ext", Label: "Taxes", Order: 70, External: true}, busNamespace, "sidebar_items", "ext")
	items := collectSidebarItems(app)
	if len(items) == 0 || items[len(items)-1].Key != "ext" {
		t.Fatalf("expected external item sorted after internal items, got %+v", items)
	}
}

func TestPaginationHrefsCarryNonDefaultPageSize(t *testing.T) {
	prev, next := buildPaginationHrefs("/a", 2, 3, 25, "", "", nil)
	if !strings.Contains(prev, "page_size=25") || !strings.Contains(next, "page_size=25") {
		t.Fatalf("hrefs %q %q should carry page_size=25", prev, next)
	}
	prev, _ = buildPaginationHrefs("/a", 2, 3, 12, "", "", nil)
	if strings.Contains(prev, "page_size") {
		t.Fatalf("default size should be omitted: %q", prev)
	}
}

func TestBuildSourceDocDeleteFields(t *testing.T) {
	app := newTestApp(t)
	app.SetItem(SourceDocHandler{
		Type:        "p_finance_payments.Payment",
		DisplayName: "Payment",
		DetailHref:  func(_ *core.App, id int64) string { return "/dashboard/finance/payments/7" },
		LoadLabel:   func(context.Context, int64) (string, error) { return "PAY/26-27/1", nil },
		DependentDocs: func(context.Context, int64) ([]DependentDoc, error) {
			return []DependentDoc{{
				Label: "Paid Invoice Link (will be removed)",
				Value: "INV/26-27/1 (#3)",
				Href:  "/dashboard/finance-invoices/posted/3",
			}}, nil
		},
	}, busNamespace, "source_docs", "p_finance_payments.Payment")

	fields := buildSourceDocDeleteFields(context.Background(), app, "p_finance_payments.Payment", 7)
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d: %+v", len(fields), fields)
	}
	if fields[0].Label != "Source Doc to Delete (Payment)" || fields[0].Value != "PAY/26-27/1 (#7)" || fields[0].Href != "/dashboard/finance/payments/7" {
		t.Fatalf("unexpected primary field: %+v", fields[0])
	}
	if fields[1].Label != "Paid Invoice Link (will be removed)" || fields[1].Value != "INV/26-27/1 (#3)" || fields[1].Href != "/dashboard/finance-invoices/posted/3" {
		t.Fatalf("unexpected dependent field: %+v", fields[1])
	}

	fields = buildSourceDocDeleteFields(context.Background(), app, "p_finance_accounts.ManualEntry", 42)
	if len(fields) != 1 || fields[0].Label != "Source Doc to Delete" || fields[0].Value != "p_finance_accounts.ManualEntry #42" || fields[0].Href != "" {
		t.Fatalf("unexpected fallback fields: %+v", fields)
	}
}

func TestPopulateSourceDocDeletePreview(t *testing.T) {
	app := newTestApp(t)
	app.SetItem(SourceDocHandler{
		Type:        "p_finance_invoices.PostedInvoice",
		DisplayName: "Posted Invoice",
		DetailHref:  func(_ *core.App, id int64) string { return "/dashboard/finance-invoices/posted/3" },
		LoadLabel:   func(context.Context, int64) (string, error) { return "INV/26-27/1", nil },
		DeleteSourceDoc: func(context.Context, pgx.Tx, int64) error {
			return nil
		},
		DependentDocs: func(context.Context, int64) ([]DependentDoc, error) {
			return []DependentDoc{
				{Label: "Cancelled Invoice (will be deleted)", Value: "INV/26-27/1 (#4)", Href: "/dashboard/finance-invoices/cancelled/4"},
			}, nil
		},
	}, busNamespace, "source_docs", "p_finance_invoices.PostedInvoice")

	preview := JournalEntryDeletePreview{
		ID:            11,
		SourceDocType: "p_finance_invoices.PostedInvoice",
		SourceDocID:   3,
	}
	if err := populateSourceDocDeletePreview(context.Background(), app, &preview); err != nil {
		t.Fatalf("populateSourceDocDeletePreview: %v", err)
	}
	if preview.SourceDisplayName != "Posted Invoice" || preview.SourceLabel != "INV/26-27/1" || preview.SourceHref != "/dashboard/finance-invoices/posted/3" || !preview.HasDeleteHandler {
		t.Fatalf("unexpected preview source metadata: %+v", preview)
	}
	if len(preview.DependentDocs) != 1 || preview.DependentDocs[0].Label != "Cancelled Invoice (will be deleted)" {
		t.Fatalf("unexpected dependent docs: %+v", preview.DependentDocs)
	}

	app.SetItem(SourceDocHandler{
		Type:        "p_broken.Doc",
		DisplayName: "Broken Doc",
		DependentDocs: func(context.Context, int64) ([]DependentDoc, error) {
			return nil, errors.New("boom")
		},
	}, busNamespace, "source_docs", "p_broken.Doc")
	broken := JournalEntryDeletePreview{SourceDocType: "p_broken.Doc", SourceDocID: 5}
	if err := populateSourceDocDeletePreview(context.Background(), app, &broken); err == nil {
		t.Fatal("expected error from failing DependentDocs hook")
	}

	unregistered := JournalEntryDeletePreview{SourceDocType: "p_finance_accounts.ManualEntry", SourceDocID: 42}
	if err := populateSourceDocDeletePreview(context.Background(), app, &unregistered); err != nil {
		t.Fatalf("unexpected error for unregistered handler: %v", err)
	}
	if unregistered.HasDeleteHandler || unregistered.SourceDisplayName != "" || len(unregistered.DependentDocs) != 0 {
		t.Fatalf("unexpected unregistered preview: %+v", unregistered)
	}
}

func TestTemplateVariableRowsAndAttachmentField(t *testing.T) {
	rows := templateVariableRows(`{"weight":{"type":"weight","accepted_unit":"kg"},"count":"decimal"}`)
	if len(rows) != 2 {
		t.Fatalf("expected 2 variable rows, got %d: %+v", len(rows), rows)
	}
	if rows[0].Name != "weight" || rows[0].Type != "Weight" || rows[0].Unit != "kg" {
		t.Fatalf("unexpected first variable row: %+v", rows[0])
	}
	if rows[1].Name != "count" || rows[1].Type != "Decimal" || rows[1].Unit != "None" {
		t.Fatalf("unexpected second variable row: %+v", rows[1])
	}
	if empty := templateVariableRows("{}"); len(empty) != 0 {
		t.Fatalf("expected empty rows for {}, got %+v", empty)
	}

	nilField := attachmentDetailField(context.Background(), nil, nil)
	if nilField.Label != "Attachment" || nilField.Value != "—" || nilField.Href != "" {
		t.Fatalf("unexpected nil attachment field: %+v", nilField)
	}
	id := int64(42)
	setField := attachmentDetailField(context.Background(), nil, &id)
	if setField.Label != "Attachment" || setField.Value != "#42" || setField.Href != "/dashboard/filesystem/42" {
		t.Fatalf("unexpected set attachment field: %+v", setField)
	}
}

func TestBuildAndParseTemplateVarInputs(t *testing.T) {
	varsJSON := `{"weight":{"type":"weight","accepted_unit":"kg"},"rate":{"type":"decimal"}}`
	schema, err := formula.ParseSchema(varsJSON)
	if err != nil {
		t.Fatalf("ParseSchema: %v", err)
	}
	inputs := buildTemplateVarInputs(varsJSON, schema, nil)
	if len(inputs) != 2 {
		t.Fatalf("expected 2 inputs, got %d: %+v", len(inputs), inputs)
	}
	if inputs[0].Name != "weight" || inputs[0].AcceptedUnit != "kg" || len(inputs[0].UnitOptions) == 0 {
		t.Fatalf("unexpected first input: %+v", inputs[0])
	}
	vals := mapVals{"var_weight": "500", "var_unit_weight": "g", "var_rate": "100"}
	parsed, err := parseTemplateVariableValues(schema, vals)
	if err != nil {
		t.Fatalf("parseTemplateVariableValues: %v", err)
	}
	if parsed["weight"].Unit != "g" || parsed["weight"].Value.String() != "500" {
		t.Fatalf("unexpected parsed weight: %+v", parsed["weight"])
	}
}

type mapVals map[string]string

func (m mapVals) Get(k string) string { return m[k] }

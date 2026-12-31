package fragments_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_accounts/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestShellAndListMarkup(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	_ = httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	}))
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	if err := codemirror.RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}

	page := fragments.Page{
		Title: "Accounts",
		Main: fragments.ListPage(fragments.ListView{
			Title:      "Chart of Accounts",
			StorageKey: "finance-accounts-list",
			Action:     "/dashboard/finance",
			Schema:     "{}",
		}),
	}
	var buf bytes.Buffer
	if err := fragments.Shell(app, context.Background(), page).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	html := buf.String()
	if strings.Contains(html, "<svg") {
		t.Fatalf("rendered HTML must not contain inline <svg>")
	}
	if !strings.Contains(html, `storage-key="finance-accounts-list"`) {
		t.Fatalf("expected storage-key in rendered HTML")
	}

	picker := fragments.PickerPage(fragments.PickerView{
		Title:      "Select account",
		StorageKey: "finance-accounts-picker",
		Action:     "/accounts/select",
		ForID:      "parent_id",
		OnlyGroup:  true,
		Schema:     "{}",
		ColHeaders: []fragments.Column{{Key: "code", Label: "Code"}, {Key: "name", Label: "Name"}},
		Enabled:    map[string]bool{"code": true, "name": true},
		Rows: []fragments.TableRow{
			{Href: "/accounts/select?for=parent_id&group=1", Title: "..", Cells: []string{"", ".."}},
			{IDText: "10", DrillHref: "/accounts/select?for=parent_id&group=1&parent_id=10", Title: "1000 — Assets", Cells: []string{"1000", "Assets"}},
		},
	})
	var pbuf bytes.Buffer
	if err := picker.Render(context.Background(), &pbuf); err != nil {
		t.Fatalf("PickerPage Render: %v", err)
	}
	phtml := pbuf.String()
	if !strings.Contains(phtml, `<lariv-table-row href="/accounts/select?for=parent_id&amp;group=1">`) {
		t.Fatalf("expected parent-up row in picker HTML: %s", phtml)
	}
	if !strings.Contains(phtml, `value="10"`) || !strings.Contains(phtml, `data-lariv-reload>Assets</a>`) || strings.Contains(phtml, `>Open<`) {
		t.Fatalf("expected selectable group row with name drill link in picker HTML: %s", phtml)
	}
}

func TestListPageCarriesPageSize(t *testing.T) {
	var buf bytes.Buffer
	if err := fragments.ListPage(fragments.ListView{Title: "T", Action: "/x", Schema: "{}", PageSize: 25}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	html := buf.String()
	if !strings.Contains(html, `page-size="25"`) || !strings.Contains(html, `name="page_size" value="25"`) {
		t.Fatalf("expected page-size attr and hidden page_size input: %s", html)
	}
}

// Every picker built on PickerPage has the minimum: search, column enabler, create and a pager that keeps for.
func TestPickerPageMinimumMarkup(t *testing.T) {
	cols, enabled, _ := webcomponents.ParseColumns("", []webcomponents.ColumnSpec{{Key: "id", Label: "ID"}, {Key: "type", Label: "Type"}})
	var buf bytes.Buffer
	err := fragments.PickerPage(fragments.PickerView{
		Title: "Select Source Document", StorageKey: "finance-source-docs-picker", Action: "/dashboard/finance/source-docs/select",
		ForID: "source_doc", Schema: "{}", CreateHref: "/dashboard/create?for=source_doc",
		Columns: cols, Enabled: enabled,
		ColHeaders: []fragments.Column{{Key: "id", Label: "ID"}, {Key: "type", Label: "Type"}},
		Rows:       []fragments.TableRow{{IDText: "1", Title: "A #1", Cells: []string{"1", "A"}}},
		Page:       1, Pages: 3, PageSize: 12,
		NextHref: "/dashboard/finance/source-docs/select?for=source_doc&page=2",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		"<lariv-table-enabled-columns",
		`language="lucene"`,
		`aria-label="Create"`,
		"<lariv-table-pagination",
		`for=source_doc&amp;page=2`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %s in %s", want, html)
		}
	}
}

func TestListPageContextMenuAndPickerOmission(t *testing.T) {
	headers := []fragments.Column{{Key: "code", Label: "Code"}, {Key: "name", Label: "Name"}}
	enabled := map[string]bool{"code": true, "name": true}

	var listBuf bytes.Buffer
	err := fragments.ListPage(fragments.ListView{
		Title:      "Accounts",
		StorageKey: "finance-accounts-list",
		Action:     "/dashboard/finance",
		Schema:     "{}",
		ColHeaders: headers,
		Enabled:    enabled,
		Rows: []fragments.TableRow{
			{Href: "/dashboard/finance", Title: "..", Cells: []string{"", ".."}},
			{
				IDText:     "1",
				Href:       "/dashboard/finance/accounts/1",
				EditHref:   "/dashboard/finance/accounts/1/edit",
				DeleteHref: "/dashboard/finance/accounts/1/delete",
				Title:      "1000 — Assets",
				Cells:      []string{"1000", "Assets"},
			},
			{
				IDText:   "2",
				Href:     "/dashboard/finance/journal-entries/2",
				EditHref: "/dashboard/finance/journal-entries/2/edit",
				Cells:    []string{"2", "Immutable entry"},
			},
		},
	}).Render(context.Background(), &listBuf)
	if err != nil {
		t.Fatalf("ListPage Render: %v", err)
	}
	listHTML := listBuf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/finance/accounts/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/finance/accounts/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/finance/journal-entries/2/edit" label="Edit" variant="plain"></lariv-button-modal>`,
	} {
		if !strings.Contains(listHTML, want) {
			t.Fatalf("ListPage missing %q in:\n%s", want, listHTML)
		}
	}
	if got := strings.Count(listHTML, `slot="context-menu"`); got != 2 {
		t.Fatalf("expected 2 context-menu slots (skipping '..' row), got %d in:\n%s", got, listHTML)
	}
	if strings.Contains(listHTML, `/journal-entries/2/delete`) {
		t.Fatalf("unexpected delete link for immutable entry row:\n%s", listHTML)
	}

	var pickerBuf bytes.Buffer
	err = fragments.PickerPage(fragments.PickerView{
		Title:      "Select account",
		StorageKey: "finance-accounts-picker",
		Action:     "/dashboard/finance/accounts/select",
		ForID:      "account_id",
		Schema:     "{}",
		ColHeaders: headers,
		Enabled:    enabled,
		Rows: []fragments.TableRow{
			{
				IDText:     "1",
				Href:       "/dashboard/finance/accounts/1",
				EditHref:   "/dashboard/finance/accounts/1/edit",
				DeleteHref: "/dashboard/finance/accounts/1/delete",
				Title:      "1000 — Assets",
				Cells:      []string{"1000", "Assets"},
			},
		},
	}).Render(context.Background(), &pickerBuf)
	if err != nil {
		t.Fatalf("PickerPage Render: %v", err)
	}
	if strings.Contains(pickerBuf.String(), `slot="context-menu"`) {
		t.Fatalf("PickerPage must not render context-menu:\n%s", pickerBuf.String())
	}

	var delBuf bytes.Buffer
	err = fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
		Title:   "Delete Journal Entry",
		Message: "Delete this mutable journal entry?",
		Action:  "/dashboard/finance/journal-entries/1/delete",
		Fields: []fragments.DetailField{
			{Label: "Source Doc to Delete (Payment)", Value: "PAY/26-27/1 (#7)", Href: "/dashboard/finance/payments/7"},
			{Label: "Source Doc to Delete", Value: "p_finance_accounts.ManualEntry #1"},
		},
	}).Render(context.Background(), &delBuf)
	if err != nil {
		t.Fatalf("DeleteConfirmForm Render: %v", err)
	}
	delHTML := delBuf.String()
	for _, want := range []string{
		`<lariv-field-text label="Confirm">Delete this mutable journal entry?</lariv-field-text>`,
		`<lariv-field-link label="Source Doc to Delete (Payment)" href="/dashboard/finance/payments/7">PAY/26-27/1 (#7)</lariv-field-link>`,
		`<lariv-field-text label="Source Doc to Delete">p_finance_accounts.ManualEntry #1</lariv-field-text>`,
	} {
		if !strings.Contains(delHTML, want) {
			t.Fatalf("DeleteConfirmForm missing %q in:\n%s", want, delHTML)
		}
	}

	var tplBuf bytes.Buffer
	err = fragments.DetailPage(fragments.DetailView{
		Title: "Opening Balance",
		Fields: []fragments.DetailField{
			{Label: "Name", Value: "Opening Balance"},
			{Label: "Attachment", Value: "receipt.pdf", Href: "/dashboard/filesystem/15"},
		},
		Extra: fragments.TemplateDetailExtras(
			[]fragments.VariableRow{{Name: "amount", Type: "Currency", Unit: "None"}},
			[]fragments.TemplateLineRow{{Account: "1001 — Cash", Href: "/dashboard/finance/accounts/3", Formula: "amount"}},
		),
	}).Render(context.Background(), &tplBuf)
	if err != nil {
		t.Fatalf("TemplateDetailExtras Render: %v", err)
	}
	tplHTML := tplBuf.String()
	for _, want := range []string{
		`<lariv-field-link label="Attachment" href="/dashboard/filesystem/15">receipt.pdf</lariv-field-link>`,
		`<lariv-table title="Variables" views="list" view="list" storage-key="finance-template-variables">`,
		`<span>amount</span>`,
		`<span>Currency</span>`,
		`<lariv-table title="Account Template Lines" views="list" view="list" storage-key="finance-template-lines">`,
		`<a href="/dashboard/finance/accounts/3" data-lariv-reload>1001 — Cash</a>`,
	} {
		if !strings.Contains(tplHTML, want) {
			t.Fatalf("TemplateDetailExtras missing %q in:\n%s", want, tplHTML)
		}
	}

	var fromTplBuf bytes.Buffer
	err = fragments.CustomDocFromTemplateForm(fragments.CustomDocFromTemplateFormView{
		Title:         "New Transaction from Template",
		Action:        "/dashboard/finance/transaction-templates/1/create-transaction",
		Submit:        "Create",
		TemplateName:  "Purchase",
		DocTitle:      "Purchase",
		JournalPicker: "/dashboard/finance/journals/select?for=journal",
		VNodePicker:   "/dashboard/filesystem/pick?for=vnode",
		Vars: []fragments.TemplateVarInput{
			{Name: "weight", Type: "Weight", AcceptedUnit: "kg", Unit: "kg", UnitOptions: []string{"g", "kg"}},
		},
	}).Render(context.Background(), &fromTplBuf)
	if err != nil {
		t.Fatalf("CustomDocFromTemplateForm Render: %v", err)
	}
	fromTplHTML := fromTplBuf.String()
	for _, want := range []string{
		`name="var_weight"`,
		`name="var_unit_weight"`,
		`accepted unit`,
	} {
		if !strings.Contains(fromTplHTML, want) {
			t.Fatalf("CustomDocFromTemplateForm missing %q in:\n%s", want, fromTplHTML)
		}
	}
}

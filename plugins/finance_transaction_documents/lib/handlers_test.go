package lib

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	documents "github.com/lariv-in/lariv/plugins/documents/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	"github.com/lariv-in/lariv/plugins/finance_transaction_documents/lib/fragments"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func TestBuildLuaVarPrefix(t *testing.T) {
	got := buildLuaVarPrefix(`{"weight":{"type":"weight","accepted_unit":"kg"},"qty":"decimal"}`)
	want := "local qty = 0\nlocal weight = 0 -- weight (kg)\n"
	if got != want {
		t.Fatalf("buildLuaVarPrefix = %q, want %q", got, want)
	}
	if empty := buildLuaVarPrefix(`{}`); empty != "" {
		t.Fatalf("expected empty prefix for {}, got %q", empty)
	}
	if bad := buildLuaVarPrefix(`not-json`); bad != "" {
		t.Fatalf("expected empty prefix for invalid JSON, got %q", bad)
	}

	schema := formula.VariableSchema{
		"weight": {Type: formula.TypeWeight, AcceptedUnit: "kg"},
		"qty":    {Type: formula.TypeDecimal, AcceptedUnit: "None"},
	}
	wDec, err := formula.ParseDecimal("500")
	if err != nil {
		t.Fatalf("ParseDecimal: %v", err)
	}
	qDec, err := formula.ParseDecimal("3")
	if err != nil {
		t.Fatalf("ParseDecimal: %v", err)
	}
	vals := formula.VariableValues{
		"weight": {Kind: formula.TypeWeight, Value: wDec, Unit: "g"},
		"qty":    {Kind: formula.TypeDecimal, Value: qDec, Unit: "None"},
	}
	fromVals := buildLuaVarPrefixFromValues(schema, vals)
	wantVals := "local qty = 3\nlocal weight = 0.5 -- weight (kg)\n"
	if fromVals != wantVals {
		t.Fatalf("buildLuaVarPrefixFromValues = %q, want %q", fromVals, wantVals)
	}
}

func TestParsePositiveIDListAndEncode(t *testing.T) {
	ids := parsePositiveIDList("3, 0, -1, 5, 3, abc, 8")
	if len(ids) != 3 || ids[0] != 3 || ids[1] != 5 || ids[2] != 8 {
		t.Fatalf("unexpected parsed IDs: %v", ids)
	}
	encoded := encodeManyToManyItems([]LinkedRecord{
		{ID: 3, Label: "DOC-001"},
		{ID: 5, Label: "DOC-002"},
	})
	want := `[{"Key":"3","Value":"DOC-001"},{"Key":"5","Value":"DOC-002"}]`
	if encoded != want {
		t.Fatalf("encoded = %s, want %s", encoded, want)
	}
}

func TestInstallRegistersAddonsAndModels(t *testing.T) {
	app := &core.App{}
	app.SetItem(&migration.Registry{}, "migrations")
	financeaccounts.SeedExtensions(app)
	if err := (documents.ProvidePhase{}).Begin(app); err != nil {
		t.Fatalf("documents ProvidePhase: %v", err)
	}

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	if m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "transaction_document"); !ok || m == nil {
		t.Fatal("expected transaction_document model on bus")
	}
	if m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "transaction_template_document_template"); !ok || m == nil {
		t.Fatal("expected transaction_template_document_template model on bus")
	}

	for _, key := range []string{"custom_doc_detail_addons", "template_detail_addons", "custom_doc_form_addons", "template_form_addons", "custom_doc_from_template_hooks"} {
		m, ok := app.GetItem[*map[string]any]("finance_accounts", key)
		if !ok || m == nil || (*m)[pluginKey] == nil {
			t.Fatalf("expected %s[%s] registered on bus", key, pluginKey)
		}
	}
	if tip := documents.BuildLuaTooltip(context.Background(), app); !strings.Contains(tip, "accepted_unit") || !strings.Contains(tip, "EvaluateTemplateLines") {
		t.Fatalf("expected Lua tooltip to document accepted_unit and EvaluateTemplateLines, got %q", tip)
	}
	for _, key := range []string{"detail_addons", "template_detail_addons", "template_defaults_patches"} {
		m, ok := app.GetItem[*map[string]any]("documents", key)
		if !ok || m == nil || (*m)[pluginKey] == nil {
			t.Fatalf("expected documents.%s[%s] registered on bus", key, pluginKey)
		}
	}
}

func TestFragmentsRender(t *testing.T) {
	var tblBuf bytes.Buffer
	err := fragments.LinkedTable(fragments.LinkedTableView{
		Title:      "Documents",
		StorageKey: "finance-tx-documents",
		ColLabel:   "Document",
		Rows: []fragments.LinkedRow{
			{Label: "DOC-001 — Invoice", Href: "/dashboard/documents/7"},
		},
	}).Render(context.Background(), &tblBuf)
	if err != nil {
		t.Fatalf("LinkedTable Render: %v", err)
	}
	tblHTML := tblBuf.String()
	for _, want := range []string{
		`<lariv-table title="Documents"`,
		`<a href="/dashboard/documents/7" data-lariv-reload>DOC-001 — Invoice</a>`,
	} {
		if !strings.Contains(tblHTML, want) {
			t.Fatalf("LinkedTable missing %q in:\n%s", want, tblHTML)
		}
	}

	var emptyBuf bytes.Buffer
	if err := fragments.LinkedTable(fragments.LinkedTableView{Title: "Documents"}).Render(context.Background(), &emptyBuf); err != nil {
		t.Fatalf("empty LinkedTable Render: %v", err)
	}
	if !strings.Contains(emptyBuf.String(), `<lariv-field-text label="Documents">—</lariv-field-text>`) {
		t.Fatalf("unexpected empty LinkedTable markup:\n%s", emptyBuf.String())
	}

	var docPickerBuf bytes.Buffer
	if err := fragments.DocumentPickerInput(`[{"Key":"7","Value":"DOC-001"}]`).Render(context.Background(), &docPickerBuf); err != nil {
		t.Fatalf("DocumentPickerInput Render: %v", err)
	}
	if !strings.Contains(docPickerBuf.String(), `name="document_ids"`) || !strings.Contains(docPickerBuf.String(), `href="/dashboard/documents/select"`) {
		t.Fatalf("unexpected DocumentPickerInput markup:\n%s", docPickerBuf.String())
	}

	var tplPickerBuf bytes.Buffer
	if err := fragments.DocumentTemplatePickerInput("9", "Receipt Template").Render(context.Background(), &tplPickerBuf); err != nil {
		t.Fatalf("DocumentTemplatePickerInput Render: %v", err)
	}
	if !strings.Contains(tplPickerBuf.String(), `name="document_template_id"`) || !strings.Contains(tplPickerBuf.String(), `href="/dashboard/document-templates/select"`) {
		t.Fatalf("unexpected DocumentTemplatePickerInput markup:\n%s", tplPickerBuf.String())
	}
}

package lib_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	documents "github.com/lariv-in/lariv/plugins/documents/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	txdocslib "github.com/lariv-in/lariv/plugins/finance_transaction_documents/lib"
	"github.com/lariv-in/lariv/plugins/finance_transaction_documents/lib/fragments"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func ExampleGetPlugin() {
	p := txdocslib.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("register:", p.Register[0].Name)
	fmt.Println("register deps:", len(p.Register[0].Dependencies))
	// Output:
	// name: lariv.finance_transaction_documents
	// version: v0.0.1
	// fingerprint: 9b2d4e61-7c38-4f1a-b5e2-8d4c6f0a3e19
	// dependencies: 8
	// register: lariv.finance_transaction_documents.register
	// register deps: 12
}

func ExampleInstall() {
	app := &core.App{}
	app.SetItem(&migration.Registry{}, "migrations")
	financeaccounts.SeedExtensions(app)
	_ = (documents.ProvidePhase{}).Begin(app)

	err := (txdocslib.RegisterPhase{}).Begin(app)
	txDocModel, hasTxDoc := app.GetItem[*pgdb.Model]("models", "finance_transaction_documents", "transaction_document")
	tplModel, hasTpl := app.GetItem[*pgdb.Model]("models", "finance_transaction_documents", "transaction_template_document_template")
	tip := documents.BuildLuaTooltip(context.Background(), app)

	fmt.Println("err:", err)
	fmt.Println("tx doc model:", hasTxDoc, txDocModel.Table)
	fmt.Println("tpl model:", hasTpl, tplModel.Table)
	fmt.Println("tooltip mentions accepted_unit:", strings.Contains(tip, "accepted_unit"))
	// Output:
	// err: <nil>
	// tx doc model: true transaction_documents
	// tpl model: true transaction_template_document_templates
	// tooltip mentions accepted_unit: true
}

func ExampleLinkedRecord() {
	rec := txdocslib.LinkedRecord{
		ID:    7,
		Label: "DOC-001 — Agreement",
		Sub:   "Agreement",
		Href:  "/dashboard/documents/7",
	}
	var buf bytes.Buffer
	_ = fragments.LinkedTable(fragments.LinkedTableView{
		Title:      "Documents",
		StorageKey: "finance-tx-documents",
		ColLabel:   "Document",
		Rows:       []fragments.LinkedRow{{Label: rec.Label, Sub: rec.Sub, Href: rec.Href}},
	}).Render(context.Background(), &buf)

	fmt.Println("has table:", strings.Contains(buf.String(), `title="Documents"`))
	fmt.Println("has link:", strings.Contains(buf.String(), `href="/dashboard/documents/7"`))
	// Output:
	// has table: true
	// has link: true
}

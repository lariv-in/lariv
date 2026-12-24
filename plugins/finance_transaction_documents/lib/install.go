package lib

import (
	"bytes"
	"context"
	"errors"
	"net/http"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	documents "github.com/lariv-in/lariv/plugins/documents/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financefragments "github.com/lariv-in/lariv/plugins/finance_accounts/lib/fragments"
	"github.com/lariv-in/lariv/plugins/finance_transaction_documents/lib/fragments"
)

const (
	pluginKey = "lariv.finance_transaction_documents"

	txDocsTooltipDoc = "Transaction Template Variables (finance_transaction_documents):\n" +
		"• When a Document is created from a Transaction Template (or its linked Document Template), " +
		"the template's variables are prepended as `local <var_name> = <var_value>`.\n" +
		"• Numeric values are converted to each variable's `accepted_unit` (matching `EvaluateTemplateLines`)."
)

// Install registers migrations, models, detail/form addons, and Lua defaults patches.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if err := registerMigrations(app); err != nil {
		return err
	}
	registerModels(app)

	app.SetItem(financeaccounts.PreviewDeleteCustomDocHook(func(ctx context.Context, txID int64) ([]financeaccounts.DependentDoc, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		docs, err := listDocumentsForTransaction(ctx, pool, txID)
		if err != nil {
			return nil, err
		}
		out := make([]financeaccounts.DependentDoc, 0, len(docs))
		for _, d := range docs {
			out = append(out, financeaccounts.DependentDoc{
				Label: "Linked Document (link will be removed)",
				Value: d.Label,
				Href:  d.Href,
			})
		}
		return out, nil
	}), "finance_accounts", "custom_doc_preview_delete_hooks", pluginKey)

	// 1. Transaction detail addon: show linked Documents table.
	app.SetItem(financeaccounts.DetailAddon{
		ID:    pluginKey + ".documents",
		Order: 10,
		Render: func(ctx context.Context, a *core.App, txID int64) (financeaccounts.DetailAddonResult, error) {
			pool, err := poolFromBus(a)
			if err != nil {
				return financeaccounts.DetailAddonResult{}, err
			}
			docs, err := listDocumentsForTransaction(ctx, pool, txID)
			if err != nil {
				return financeaccounts.DetailAddonResult{}, err
			}
			if len(docs) == 0 {
				return financeaccounts.DetailAddonResult{
					Fields: []financefragments.DetailField{{Label: "Documents", Value: "—"}},
				}, nil
			}
			return financeaccounts.DetailAddonResult{
				Extra: fragments.LinkedTable(fragments.LinkedTableView{
					Title:      "Documents",
					StorageKey: "finance-tx-documents",
					ColLabel:   "Document",
					Rows:       toLinkedRows(docs),
				}),
			}, nil
		},
	}, "finance_accounts", "custom_doc_detail_addons", pluginKey)

	// 2. Transaction form addon: many-to-many Document picker.
	app.SetItem(financeaccounts.FormAddon{
		ID:    pluginKey + ".documents",
		Order: 10,
		Render: func(ctx context.Context, a *core.App, txID int64, r *http.Request) (string, error) {
			var itemsJSON string
			if r != nil && r.Method == http.MethodPost {
				ids := parsePositiveIDList(r.FormValue("document_ids"))
				if len(ids) > 0 {
					var recs []LinkedRecord
					for _, id := range ids {
						recs = append(recs, LinkedRecord{ID: id, Label: "#" + formatID(id)})
					}
					itemsJSON = encodeManyToManyItems(recs)
				}
			} else if txID > 0 {
				pool, err := poolFromBus(a)
				if err != nil {
					return "", err
				}
				docs, err := listDocumentsForTransaction(ctx, pool, txID)
				if err != nil {
					return "", err
				}
				itemsJSON = encodeManyToManyItems(docs)
			}
			if itemsJSON == "" {
				itemsJSON = "[]"
			}
			var buf bytes.Buffer
			if err := fragments.DocumentPickerInput(itemsJSON).Render(ctx, &buf); err != nil {
				return "", err
			}
			return buf.String(), nil
		},
		Save: func(ctx context.Context, tx pgx.Tx, txID int64, r *http.Request) error {
			docIDs := parsePositiveIDList(r.FormValue("document_ids"))
			return replaceTransactionDocumentsTx(ctx, tx, txID, docIDs)
		},
	}, "finance_accounts", "custom_doc_form_addons", pluginKey)

	// 3. Transaction Template detail addon: show linked Document Template field.
	app.SetItem(financeaccounts.DetailAddon{
		ID:    pluginKey + ".document_template",
		Order: 10,
		Render: func(ctx context.Context, a *core.App, txTplID int64) (financeaccounts.DetailAddonResult, error) {
			pool, err := poolFromBus(a)
			if err != nil {
				return financeaccounts.DetailAddonResult{}, err
			}
			docTpl, err := getDocumentTemplateForTxTemplate(ctx, pool, txTplID)
			if err != nil {
				return financeaccounts.DetailAddonResult{}, err
			}
			if docTpl == nil {
				return financeaccounts.DetailAddonResult{
					Fields: []financefragments.DetailField{{Label: "Document Template", Value: "—"}},
				}, nil
			}
			return financeaccounts.DetailAddonResult{
				Fields: []financefragments.DetailField{{
					Label: "Document Template",
					Value: docTpl.Label,
					Href:  docTpl.Href,
				}},
			}, nil
		},
	}, "finance_accounts", "template_detail_addons", pluginKey)

	// 4. Transaction Template form addon: single Document Template picker.
	app.SetItem(financeaccounts.FormAddon{
		ID:    pluginKey + ".document_template",
		Order: 10,
		Render: func(ctx context.Context, a *core.App, txTplID int64, r *http.Request) (string, error) {
			var val, display string
			if r != nil && r.Method == http.MethodPost {
				if id := parsePositiveInt64(r.FormValue("document_template_id")); id > 0 {
					val = formatID(id)
					display = "#" + val
				}
			} else if txTplID > 0 {
				pool, err := poolFromBus(a)
				if err != nil {
					return "", err
				}
				docTpl, err := getDocumentTemplateForTxTemplate(ctx, pool, txTplID)
				if err != nil {
					return "", err
				}
				if docTpl != nil {
					val = formatID(docTpl.ID)
					display = docTpl.Label
				}
			}
			var buf bytes.Buffer
			if err := fragments.DocumentTemplatePickerInput(val, display).Render(ctx, &buf); err != nil {
				return "", err
			}
			return buf.String(), nil
		},
		Save: func(ctx context.Context, tx pgx.Tx, txTplID int64, r *http.Request) error {
			docTplID := parsePositiveInt64(r.FormValue("document_template_id"))
			return setTransactionTemplateDocumentTemplateTx(ctx, tx, txTplID, docTplID)
		},
	}, "finance_accounts", "template_form_addons", pluginKey)

	// 5. Document detail addon: show linked Transactions table.
	if err := documents.RegisterDetailAddon(app, pluginKey, 10, func(ctx context.Context, a *core.App, docID int64) (templ.Component, error) {
		pool, err := poolFromBus(a)
		if err != nil {
			return nil, err
		}
		txs, err := listTransactionsForDocument(ctx, pool, docID)
		if err != nil {
			return nil, err
		}
		return fragments.LinkedTable(fragments.LinkedTableView{
			Title:      "Transactions",
			StorageKey: "documents-linked-transactions",
			ColLabel:   "Transaction",
			Rows:       toLinkedRows(txs),
		}), nil
	}); err != nil {
		return err
	}

	// 6. Document Template detail addon: show linked Transaction Templates table.
	if err := documents.RegisterTemplateDetailAddon(app, pluginKey, 10, func(ctx context.Context, a *core.App, docTplID int64) (templ.Component, error) {
		pool, err := poolFromBus(a)
		if err != nil {
			return nil, err
		}
		txTpls, err := listTxTemplatesForDocumentTemplate(ctx, pool, docTplID)
		if err != nil {
			return nil, err
		}
		return fragments.LinkedTable(fragments.LinkedTableView{
			Title:      "Transaction Templates",
			StorageKey: "documents-linked-tx-templates",
			ColLabel:   "Transaction Template",
			SubLabel:   "Remarks",
			Rows:       toLinkedRows(txTpls),
		}), nil
	}); err != nil {
		return err
	}

	// 7. Template defaults Lua variable injection.
	if err := documents.RegisterTemplateDefaultsPatch(app, pluginKey, func(ctx context.Context, a *core.App, docTemplateID *int64, luaScript string) (string, error) {
		pool, err := poolFromBus(a)
		if err != nil {
			return luaScript, err
		}
		return prependLuaVarsForDocumentTemplate(ctx, pool, docTemplateID, luaScript)
	}); err != nil {
		return err
	}

	// 8. Auto-create and link a Document when a Transaction is created from a Transaction Template.
	app.SetItem(financeaccounts.CustomDocFromTemplateHook{
		ID:    pluginKey,
		Order: 10,
		AfterCommit: func(ctx context.Context, a *core.App, ev financeaccounts.CustomDocFromTemplateEvent) error {
			pool, err := poolFromBus(a)
			if err != nil {
				return err
			}
			linkedTpl, err := getDocumentTemplateForTxTemplate(ctx, pool, ev.TemplateID)
			if err != nil || linkedTpl == nil {
				return err
			}
			getTpl, ok := a.GetItem[documents.GetDocumentTemplateFunc]("documents", "services", "get_document_template")
			if !ok || getTpl == nil {
				return nil
			}
			createDoc, ok := a.GetItem[documents.CreateDocumentFunc]("documents", "services", "create_document")
			if !ok || createDoc == nil {
				return nil
			}
			docTpl, err := getTpl(ctx, linkedTpl.ID)
			if err != nil {
				return err
			}
			prefix := buildLuaVarPrefixFromValues(ev.VariableSchema, ev.VariableValues)
			luaScript := prependLuaPrefix(prefix, docTpl.DefaultLuaScript)
			issued := ev.Datetime
			created, err := createDoc(ctx, documents.DocumentWrite{
				Name:       ev.Title,
				IssuedDate: &issued,
				Content:    docTpl.DefaultContent,
				LuaScript:  luaScript,
				TemplateID: &docTpl.ID,
				TagIDs:     docTpl.TagIDs,
			})
			if err != nil {
				return err
			}
			return linkTransactionDocument(ctx, pool, ev.CustomSourceDocID, created.ID)
		},
	}, "finance_accounts", "custom_doc_from_template_hooks", pluginKey)

	// 9. Document the Lua variable injection in the Documents Lua tooltip.
	return documents.RegisterLuaTooltipPatch(app, pluginKey, func(_ context.Context, _ *core.App, current string) string {
		if current == "" {
			return txDocsTooltipDoc
		}
		return current + "\n\n" + txDocsTooltipDoc
	})
}

func toLinkedRows(in []LinkedRecord) []fragments.LinkedRow {
	out := make([]fragments.LinkedRow, 0, len(in))
	for _, r := range in {
		out = append(out, fragments.LinkedRow{
			Label: r.Label,
			Sub:   r.Sub,
			Href:  r.Href,
		})
	}
	return out
}

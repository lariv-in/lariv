package lib

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/finance_purchases/lib/fragments"
	financeparties "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func routeKey(app *core.App, name string) string {
	k, _ := httplib.Key(app, routeOwner, name)
	return k
}

// Install registers purchase models, pdf_extensions, migrations, bus services,
// HTML fragments, guarded HTTP routes, finance_accounts sidebar/preferences/source-doc
// integrations, and the dashboard addon tile.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installModels(app)
	app.SetItem(&map[string]any{}, busNamespace, "pdf_extensions")
	if err := installMigration(app); err != nil {
		return err
	}
	installServices(app)
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}

	app.SetItem(financeaccounts.SidebarItem{
		Key:      "purchases",
		Label:    "Purchases",
		Order:    110,
		Icon:     "shopping-cart",
		External: true,
		Children: []financeaccounts.SidebarItem{
			{Key: "purchases-drafts", Label: "Draft Purchases", Order: 10, RouteKey: routeKey(app, nameDraftsList)},
			{Key: "purchases-posted", Label: "Posted Purchases", Order: 20, RouteKey: routeKey(app, namePostedList)},
			{Key: "purchases-cancelled", Label: "Cancelled Purchases", Order: 30, RouteKey: routeKey(app, nameCancelledList)},
		},
	}, "finance_accounts", "sidebar_items", "purchases")

	app.SetItem(financeaccounts.PreferencesAddon{
		ID:     "finance-purchases",
		Title:  "Purchases",
		Order:  110,
		Render: renderPreferencesAddon,
		Save:   savePreferencesAddon,
		Read:   readPreferencesAddon,
		Apply:  applyPreferencesAddon,
	}, "finance_accounts", "preferences_addons", "finance-purchases")

	app.SetItem(financeaccounts.SourceDocHandler{
		Type:        PostedPurchaseSourceDocType,
		DisplayName: "Posted Purchase",
		DetailHref: func(a *core.App, id int64) string {
			return routePath(a, namePostedDetail, "id", strconv.FormatInt(id, 10))
		},
		LoadLabel: func(ctx context.Context, id int64) (string, error) {
			pool, err := poolFromBus(app)
			if err != nil {
				return "", err
			}
			var num string
			err = pool.QueryRow(ctx, `SELECT internal_number FROM finance_purchases.posted_purchases WHERE id = $1`, id).Scan(&num)
			return num, err
		},
		GenerateJournalEntryItems: func(ctx context.Context, tx pgx.Tx, id int64) (financeaccounts.GeneratedJournalEntry, error) {
			return generatePostedPurchaseJournalEntryItems(ctx, app, tx, id)
		},
		DeleteSourceDoc: func(ctx context.Context, tx pgx.Tx, id int64) error {
			var revJEID, revSDID int64
			err := tx.QueryRow(ctx, `
				SELECT cp.reversed_journal_entry_id, je.source_doc_id
				FROM finance_purchases.cancelled_purchases cp
				JOIN finance_accounts.journal_entries je ON je.id = cp.reversed_journal_entry_id
				WHERE cp.posted_purchase_id = $1`, id).Scan(&revJEID, &revSDID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM finance_purchases.cancelled_purchases WHERE posted_purchase_id = $1`, id); err != nil {
				return err
			}
			if err == nil && revJEID > 0 {
				if _, err := tx.Exec(ctx, `DELETE FROM finance_accounts.journal_entry_items WHERE journal_entry_id = $1`, revJEID); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `DELETE FROM finance_accounts.journal_entries WHERE id = $1`, revJEID); err != nil {
					return err
				}
				if revSDID > 0 {
					if _, err := tx.Exec(ctx, `DELETE FROM finance_accounts.source_docs WHERE id = $1`, revSDID); err != nil {
						return err
					}
				}
			}
			_, err = tx.Exec(ctx, `DELETE FROM finance_purchases.posted_purchases WHERE id = $1`, id)
			return err
		},
		DependentDocs: func(ctx context.Context, id int64) ([]financeaccounts.DependentDoc, error) {
			pool, err := poolFromBus(app)
			if err != nil {
				return nil, err
			}
			var cid, revJEID int64
			var cnum string
			err = pool.QueryRow(ctx, `SELECT id, internal_number, reversed_journal_entry_id FROM finance_purchases.cancelled_purchases WHERE posted_purchase_id = $1`, id).Scan(&cid, &cnum, &revJEID)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			return []financeaccounts.DependentDoc{
				{
					Label: "Cancelled Purchase (will be deleted)",
					Value: fmt.Sprintf("%s (#%d)", cnum, cid),
					Href:  routePath(app, nameCancelledDetail, "id", strconv.FormatInt(cid, 10)),
				},
				{
					Label: "Purchase Reversal Journal Entry (will be deleted)",
					Value: fmt.Sprintf("Journal Entry #%d", revJEID),
					Href:  fmt.Sprintf("/dashboard/finance/journal-entries/%d", revJEID),
				},
			}, nil
		},
	}, "finance_accounts", "source_docs", PostedPurchaseSourceDocType)

	app.SetItem(financeaccounts.SourceDocHandler{
		Type:        PurchaseReversalSourceDocType,
		DisplayName: "Purchase Reversal",
		DetailHref: func(a *core.App, id int64) string {
			return routePath(a, nameCancelledDetail, "id", strconv.FormatInt(id, 10))
		},
		LoadLabel: func(ctx context.Context, id int64) (string, error) {
			pool, err := poolFromBus(app)
			if err != nil {
				return "", err
			}
			var num string
			err = pool.QueryRow(ctx, `SELECT internal_number FROM finance_purchases.cancelled_purchases WHERE id = $1`, id).Scan(&num)
			return num, err
		},
		GenerateJournalEntryItems: generatePurchaseReversalJournalEntryItems,
		DeleteSourceDoc: func(ctx context.Context, tx pgx.Tx, id int64) error {
			_, err := tx.Exec(ctx, `DELETE FROM finance_purchases.cancelled_purchases WHERE id = $1`, id)
			return err
		},
	}, "finance_accounts", "source_docs", PurchaseReversalSourceDocType)

	app.SetItem(financeparties.TransactingPartySidebarLink{
		Key:   "purchases",
		Title: "Purchases",
		Order: 60,
		Href: func(a *core.App, partyID int64) string {
			return routePath(a, nameTransactingPartyPurchases, "id", strconv.FormatInt(partyID, 10))
		},
	}, "finance_transacting_parties", "sidebar_items", "purchases")

	app.SetItem(financeparties.JournalSection{
		Key:   "purchases",
		Title: "Purchases",
		Order: 60,
		Render: func(ctx context.Context, a *core.App, partyID int64) (string, error) {
			// The same table as the party's purchases page, so search, sorting, column choice and
			// paging all work in place. Its controls reload from that page's routes.
			view, err := purchaseHubView(ctx, a, url.Values{}, "posted", partyID, "finance-purchases-journal")
			if err != nil {
				return "", err
			}
			var buf bytes.Buffer
			if err := fragments.HubPage(view).Render(ctx, &buf); err != nil {
				return "", err
			}
			return buf.String(), nil
		},
	}, "finance_transacting_parties", "journal_sections", "purchases")

	app.SetItem(dashboard.AppTile{
		Key:         "lariv.finance_purchases",
		VerboseName: "Finance purchases",
		Route:       routeKey(app, nameHub),
		Icon:        "shopping-cart",
		Type:        dashboard.PluginTypeAddon,
	}, "dashboard", "apps", "lariv.finance_purchases")
	return nil
}

func renderPreferencesAddon(ctx context.Context, app *core.App) (string, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return "", err
	}
	var fmtStr, tmplStr string
	var defaultBankAcctID, signatureVNodeID *int64
	var defaultRefs [][2]string
	err = pool.QueryRow(ctx, `
		SELECT COALESCE(purchase_number_format, ''), COALESCE(purchase_pdf_template, ''), default_bank_account_id, signature_vnode_id, COALESCE(default_references, '[]'::jsonb)
		FROM finance_purchases.purchase_preferences WHERE id = 1`).Scan(&fmtStr, &tmplStr, &defaultBankAcctID, &signatureVNodeID, &defaultRefs)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if fmtStr == "" {
		fmtStr = defaultPurchaseNumFmt
	}
	if tmplStr == "" {
		tmplStr = defaultPurchaseTypstTemplate
	}
	var bankVal, bankDisp string
	if defaultBankAcctID != nil && *defaultBankAcctID > 0 {
		bankVal = strconv.FormatInt(*defaultBankAcctID, 10)
		bankDisp = financecommon.BankAccountLabel(ctx, pool, *defaultBankAcctID)
	}
	var sigVal, sigDisp, sigHref string
	if signatureVNodeID != nil && *signatureVNodeID > 0 {
		sigVal = strconv.FormatInt(*signatureVNodeID, 10)
		_ = pool.QueryRow(ctx, `SELECT filesystem.decode_label(path) FROM filesystem.filesystem_nodes WHERE id = $1`, *signatureVNodeID).Scan(&sigDisp)
		sigDisp = strings.TrimSpace(sigDisp)
	}
	if href, pathErr := httplib.Path(app, "filesystem", "file_select"); pathErr == nil && href != "" {
		sigHref = href + "?for=purchase_signature"
	}
	return fmt.Sprintf(
		`<lariv-input-text name="purchase_number_format" label="Internal Purchase Number Format" value="%s"></lariv-input-text>`+
			`<lariv-input-foreign-key id="purchase_default_bank_account" name="default_bank_account_id" label="Default Bank Account" value="%s" display="%s" href="/dashboard/bank-accounts/pick?for=purchase_default_bank_account" placeholder="Select bank account…"></lariv-input-foreign-key>`+
			`<lariv-input-foreign-key id="purchase_signature" name="signature_vnode_id" label="Signature" value="%s" display="%s" href="%s" placeholder="Select a signature…"></lariv-input-foreign-key>`+
			`<lariv-input-key-value name="default_references" label="Default Purchase Reference Field" value="%s"></lariv-input-key-value>`+
			`<lariv-input-code-textarea name="purchase_pdf_template" label="Purchase Typst Template" language="typst" value="%s"></lariv-input-code-textarea>`,
		html.EscapeString(fmtStr), html.EscapeString(bankVal), html.EscapeString(bankDisp), html.EscapeString(sigVal), html.EscapeString(sigDisp), html.EscapeString(sigHref), html.EscapeString(financecommon.MarshalReferencesJSON(defaultRefs)), html.EscapeString(tmplStr),
	), nil
}

type purchasePreferencesData struct {
	fmtStr            string
	tmplStr           string
	defaultBankAcctID *int64
	signatureVNodeID  *int64
	defaultRefs       [][2]string
}

func loadPurchasePreferences(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) (purchasePreferencesData, error) {
	var p purchasePreferencesData
	err := q.QueryRow(ctx, `
		SELECT COALESCE(purchase_number_format, ''), COALESCE(purchase_pdf_template, ''), default_bank_account_id, signature_vnode_id, COALESCE(default_references, '[]'::jsonb)
		FROM finance_purchases.purchase_preferences WHERE id = 1`).
		Scan(&p.fmtStr, &p.tmplStr, &p.defaultBankAcctID, &p.signatureVNodeID, &p.defaultRefs)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return purchasePreferencesData{}, err
	}
	if p.fmtStr == "" {
		p.fmtStr = defaultPurchaseNumFmt
	}
	if p.tmplStr == "" {
		p.tmplStr = defaultPurchaseTypstTemplate
	}
	return p, nil
}

func savePurchasePreferences(ctx context.Context, tx pgx.Tx, p purchasePreferencesData) error {
	p.fmtStr = strings.TrimSpace(p.fmtStr)
	if p.fmtStr == "" {
		p.fmtStr = defaultPurchaseNumFmt
	}
	if err := financecommon.ValidateNumberTemplate(p.fmtStr); err != nil {
		return fmt.Errorf("purchase_number_format: %w", err)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO finance_purchases.purchase_preferences (id, created_at, updated_at, purchase_number_format, default_bank_account_id, signature_vnode_id, purchase_pdf_template, default_references)
		VALUES (1, now(), now(), $1, $2, $3, NULLIF($4, ''), $5)
		ON CONFLICT (id) DO UPDATE SET updated_at = now(), purchase_number_format = EXCLUDED.purchase_number_format, default_bank_account_id = EXCLUDED.default_bank_account_id, signature_vnode_id = EXCLUDED.signature_vnode_id, purchase_pdf_template = EXCLUDED.purchase_pdf_template, default_references = EXCLUDED.default_references`,
		p.fmtStr, p.defaultBankAcctID, p.signatureVNodeID, p.tmplStr, financecommon.NormalizeReferences(p.defaultRefs))
	return err
}

func readPreferencesAddon(ctx context.Context, app *core.App) (map[string]any, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return nil, err
	}
	p, err := loadPurchasePreferences(ctx, pool)
	if err != nil {
		return nil, err
	}
	var bankID, sigID any
	if p.defaultBankAcctID != nil {
		bankID = *p.defaultBankAcctID
	}
	if p.signatureVNodeID != nil {
		sigID = *p.signatureVNodeID
	}
	return map[string]any{
		"purchase_number_format":  p.fmtStr,
		"default_bank_account_id": bankID,
		"signature_vnode_id":      sigID,
		"default_references":      financecommon.PrefReferencesToAny(p.defaultRefs),
		"purchase_pdf_template":   p.tmplStr,
	}, nil
}

func applyPreferencesAddon(ctx context.Context, tx pgx.Tx, values map[string]any) error {
	p, err := loadPurchasePreferences(ctx, tx)
	if err != nil {
		return err
	}
	if ok, s, err := financecommon.PrefOptString(values, "purchase_number_format"); err != nil {
		return err
	} else if ok {
		p.fmtStr = s
	}
	if ok, id, err := financecommon.PrefOptPositiveInt64(values, "default_bank_account_id"); err != nil {
		return err
	} else if ok {
		p.defaultBankAcctID = id
	}
	if ok, id, err := financecommon.PrefOptPositiveInt64(values, "signature_vnode_id"); err != nil {
		return err
	} else if ok {
		p.signatureVNodeID = id
	}
	if rawRefs, ok := values["default_references"]; ok {
		refs, err := financecommon.PrefParseReferences(rawRefs)
		if err != nil {
			return fmt.Errorf("default_references: %w", err)
		}
		p.defaultRefs = refs
	}
	if ok, s, err := financecommon.PrefOptString(values, "purchase_pdf_template"); err != nil {
		return err
	} else if ok {
		p.tmplStr = s
	}
	return savePurchasePreferences(ctx, tx, p)
}

func savePreferencesAddon(ctx context.Context, tx pgx.Tx, r *http.Request) error {
	_ = financecommon.ParseRequestForm(r)
	var defaultBankAcctID *int64
	if bid := parsePositiveInt64(r.FormValue("default_bank_account_id")); bid > 0 {
		defaultBankAcctID = &bid
	}
	var signatureVNodeID *int64
	if id := parsePositiveInt64(r.FormValue("signature_vnode_id")); id > 0 {
		signatureVNodeID = &id
	}
	defaultRefs, err := financecommon.ParseReferencesJSON(r.FormValue("default_references"))
	if err != nil {
		return fmt.Errorf("default_references: %w", err)
	}
	return savePurchasePreferences(ctx, tx, purchasePreferencesData{
		fmtStr:            r.FormValue("purchase_number_format"),
		defaultBankAcctID: defaultBankAcctID,
		signatureVNodeID:  signatureVNodeID,
		defaultRefs:       defaultRefs,
		tmplStr:           r.FormValue("purchase_pdf_template"),
	})
}

// collectAccountingSidebar gathers finance_accounts sidebar items, placing internal
// items before external ones and sorting each group by Order, Label, and Key.
func collectAccountingSidebar(app *core.App) []financeaccounts.SidebarItem {
	m, ok := app.GetItem[*map[string]any]("finance_accounts", "sidebar_items")
	if !ok || m == nil {
		return nil
	}
	items := make([]financeaccounts.SidebarItem, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(financeaccounts.SidebarItem); ok {
			items = append(items, item)
		}
	}
	slices.SortFunc(items, func(a, b financeaccounts.SidebarItem) int {
		if a.External != b.External {
			if !a.External {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Label, b.Label), cmp.Compare(a.Key, b.Key))
	})
	return items
}

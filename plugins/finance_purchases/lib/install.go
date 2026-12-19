package lib

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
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
			if _, err := tx.Exec(ctx, `DELETE FROM finance_purchases.cancelled_purchases WHERE posted_purchase_id = $1`, id); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `DELETE FROM finance_purchases.posted_purchases WHERE id = $1`, id)
			return err
		},
		DependentDocs: func(ctx context.Context, id int64) ([]financeaccounts.DependentDoc, error) {
			pool, err := poolFromBus(app)
			if err != nil {
				return nil, err
			}
			var cid int64
			var cnum string
			err = pool.QueryRow(ctx, `SELECT id, internal_number FROM finance_purchases.cancelled_purchases WHERE posted_purchase_id = $1`, id).Scan(&cid, &cnum)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			return []financeaccounts.DependentDoc{{
				Label: "Cancelled Purchase (will be deleted)",
				Value: fmt.Sprintf("%s (#%d)", cnum, cid),
				Href:  routePath(app, nameCancelledDetail, "id", strconv.FormatInt(cid, 10)),
			}}, nil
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

func savePreferencesAddon(ctx context.Context, tx pgx.Tx, r *http.Request) error {
	_ = financecommon.ParseRequestForm(r)
	fmtStr := strings.TrimSpace(r.FormValue("purchase_number_format"))
	if fmtStr == "" {
		fmtStr = defaultPurchaseNumFmt
	}
	if err := financecommon.ValidateNumberTemplate(fmtStr); err != nil {
		return fmt.Errorf("purchase_number_format: %w", err)
	}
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
	tmplStr := r.FormValue("purchase_pdf_template")
	_, err = tx.Exec(ctx, `
		INSERT INTO finance_purchases.purchase_preferences (id, created_at, updated_at, purchase_number_format, default_bank_account_id, signature_vnode_id, purchase_pdf_template, default_references)
		VALUES (1, now(), now(), $1, $2, $3, NULLIF($4, ''), $5)
		ON CONFLICT (id) DO UPDATE SET updated_at = now(), purchase_number_format = EXCLUDED.purchase_number_format, default_bank_account_id = EXCLUDED.default_bank_account_id, signature_vnode_id = EXCLUDED.signature_vnode_id, purchase_pdf_template = EXCLUDED.purchase_pdf_template, default_references = EXCLUDED.default_references`,
		fmtStr, defaultBankAcctID, signatureVNodeID, tmplStr, defaultRefs)
	return err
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

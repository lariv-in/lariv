package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func routeKey(app *core.App, name string) string {
	k, _ := httplib.Key(app, routeOwner, name)
	return k
}

// Install registers finance_accounts models, migrations, services, sidebar items,
// dashboard tile, fragments, and routes.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installModels(app)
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
	installBaseExtensions(app)
	app.SetItem(dashboard.AppTile{
		Key:         "lariv.finance_accounts",
		VerboseName: "Accounting",
		Route:       routeKey(app, nameAccountsList),
		Icon:        "building-bank",
		Type:        dashboard.PluginTypeApp,
	}, "dashboard", "apps", "lariv.finance_accounts")
	return nil
}

func installBaseExtensions(app *core.App) {
	items := []SidebarItem{
		{Key: "accounts", Label: "Accounts", Order: 10, Icon: "list-tree", RouteKey: routeKey(app, nameAccountsList), MatchPrefix: []string{"/dashboard/finance", "/dashboard/finance/accounts"}},
		{Key: "currencies", Label: "Currencies", Order: 20, Icon: "currency-dollar", RouteKey: routeKey(app, nameCurrenciesList), MatchPrefix: []string{"/dashboard/finance/currencies"}},
		{Key: "journals", Label: "Journals", Order: 30, Icon: "book", RouteKey: routeKey(app, nameJournalsList), MatchPrefix: []string{"/dashboard/finance/journals", "/dashboard/finance/journal-entries"}},
		{Key: "custom-source-docs", Label: "Transactions", Order: 35, Icon: "file-text", RouteKey: routeKey(app, nameCustomDocsList), MatchPrefix: []string{"/dashboard/finance/custom-source-docs"}},
		{Key: "transaction-templates", Label: "Transaction Templates", Order: 36, Icon: "template", RouteKey: routeKey(app, nameTemplatesList), MatchPrefix: []string{"/dashboard/finance/transaction-templates"}},
		{Key: "preferences", Label: "Accounting preferences", Order: 1000, Icon: "settings", RouteKey: routeKey(app, namePreferences), MatchPrefix: []string{"/dashboard/finance/preferences"}, Allow: AllowPreferences},
	}
	for _, it := range items {
		app.SetItem(it, busNamespace, "sidebar_items", it.Key)
	}
	app.SetItem(SourceDocHandler{
		Type:        CustomSourceDocType,
		DisplayName: "Transaction",
		DetailHref: func(a *core.App, id int64) string {
			return routePath(a, nameCustomDocDetail, "id", formatID(id))
		},
		LoadLabel: func(ctx context.Context, id int64) (string, error) {
			pool, err := poolFromBus(app)
			if err != nil {
				return "", err
			}
			var title string
			err = pool.QueryRow(ctx, `SELECT title FROM finance_accounts.custom_source_docs WHERE id = $1`, id).Scan(&title)
			return title, err
		},
		DeleteSourceDoc: func(ctx context.Context, tx pgx.Tx, id int64) error {
			_, err := tx.Exec(ctx, `DELETE FROM finance_accounts.custom_source_docs WHERE id = $1`, id)
			return err
		},
		DependentDocs: func(ctx context.Context, id int64) ([]DependentDoc, error) {
			var out []DependentDoc
			for _, hook := range collectPreviewDeleteCustomDocHooks(app) {
				deps, err := hook(ctx, id)
				if err != nil {
					return nil, err
				}
				out = append(out, deps...)
			}
			return out, nil
		},
	}, busNamespace, "source_docs", CustomSourceDocType)
}

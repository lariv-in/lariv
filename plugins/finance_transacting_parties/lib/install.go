package lib

import (
	"cmp"
	"errors"
	"slices"

	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func routeKey(app *core.App, name string) string {
	k, _ := httplib.Key(app, routeOwner, name)
	return k
}

// Install registers HTML fragments, guarded routes, the party_chrome service,
// and the Accounting sidebar entry for transacting parties.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	app.SetItem(partyChromeService(app), busNamespace, "services", "party_chrome")
	app.SetItem(financeaccounts.SidebarItem{
		Key:         "transacting_parties",
		Label:       "Transacting parties",
		Order:       40,
		Icon:        "user-circle",
		RouteKey:    routeKey(app, nameList),
		MatchPrefix: []string{"/dashboard/finance/transacting-parties"},
		External:    true,
	}, "finance_accounts", "sidebar_items", "transacting_parties")
	return nil
}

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

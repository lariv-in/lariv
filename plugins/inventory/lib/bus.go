package lib

import (
	"context"

	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const busNamespace = "inventory"

const (
	// AllowView is the inventory read allowlist. Baseline is admin. Unassigned is excluded.
	AllowView = "inventory.view"
	// AllowMutate is the inventory write allowlist. Baseline is admin.
	AllowMutate = "inventory.mutate"

	allowView   = AllowView
	allowMutate = AllowMutate
)

// Consumed bus keys:
//
//	users.guards.auth                         func(*core.App, http.Handler) http.Handler
//	users.current_user                        func(context.Context) (int64, string, bool, bool)
//	users.allowlists                          users.SetAllowlist / users.Allowed (inventory.view, inventory.mutate)
//	transacting_party.services.get_transacting_party            customer.GetTransactingPartyFunc
//	transacting_party.services.require_existing        customer.RequireExistingTransactingPartyFunc
//	transacting_party.services.display_name            customer.TransactingPartyDisplayNameFunc
//	transacting_party.services.detail_href             customer.TransactingPartyDetailHrefFunc
//	contacts.services.get_contact             contacts.GetContactFunc
//	companies.services.get_company            companies.GetCompanyFunc
//	companies.services.formatted_address_for_typst companies.FormattedAddressForTypstFunc
//	filesystem.services.get_node              filesystem.GetNodeFunc
//	filesystem.services.open_node             filesystem.OpenNodeFunc
//	dashboard.apps                            dashboard.AppTile at p_inventory
//	routes, html_frags, migrations, web_components, models
//
// Published bus keys: none. The dashboard tile is written under dashboard.apps.

type currentUserFunc = func(context.Context) (int64, string, bool, bool)

func actorFromBus(app *core.App, ctx context.Context) (usersLib.Actor, bool) {
	fn, ok := app.GetItem[currentUserFunc]("users", "current_user")
	if !ok || fn == nil {
		return usersLib.Actor{}, false
	}
	id, role, superuser, ok := fn(ctx)
	if !ok {
		return usersLib.Actor{}, false
	}
	return usersLib.Actor{UserID: id, Role: role, Superuser: superuser}, true
}

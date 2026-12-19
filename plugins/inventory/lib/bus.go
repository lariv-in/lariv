// Package lib implements the lariv.inventory plugin, providing stock tracking,
// movement workflows (in, out, and process), unit-aware on-hand calculations,
// Typst PDF generation for delivery challans and receipts, HTTP routes, HTML
// fragments, and the embedded movement line editor web component.
package lib

import (
	"context"

	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const busNamespace = "inventory"

const (
	// AllowView is the inventory read allowlist key. Install seeds it with
	// users.RoleAdmin so unassigned roles are excluded (superusers always pass).
	AllowView = "inventory.view"
	// AllowMutate is the inventory write allowlist key. Install seeds it with
	// users.RoleAdmin (superusers always pass).
	AllowMutate = "inventory.mutate"

	allowView   = AllowView
	allowMutate = AllowMutate
)

// Consumed bus keys:
//
//	db.pg                                          *pgxpool.Pool
//	users.guards.auth                              func(*core.App, http.Handler) http.Handler
//	users.current_user                             func(context.Context) (int64, string, bool, bool)
//	users.allowlists                               users.SetAllowlist / users.Allowed (inventory.view, inventory.mutate)
//	transacting_party.services.get_transacting_party customer.GetTransactingPartyFunc
//	transacting_party.services.require_existing    customer.RequireExistingTransactingPartyFunc
//	transacting_party.services.display_name        customer.TransactingPartyDisplayNameFunc
//	transacting_party.services.detail_href         customer.TransactingPartyDetailHrefFunc
//	contacts.services.get_contact                  contacts.GetContactFunc
//	companies.services.get_company                 companies.GetCompanyFunc
//	companies.services.formatted_address_for_typst companies.FormattedAddressForTypstFunc
//	filesystem.services.get_node                   filesystem.GetNodeFunc
//	route_keys.{transacting_party,contacts,filesystem,users}.* (via httplib.Path)
//	routes, html_frags, migrations, web_components
//
// Published / mutated bus keys:
//
//	models.inventory.{stock,movement_in,movement_out,movement_process} *pgdb.Model
//	dashboard.apps.p_inventory                                         dashboard.AppTile
//	route_keys.inventory.* (via httplib.Mount)
//	routes, html_frags, migrations, web_components (registered during Provide/Register)
//
// No inventory service functions are published on the bus.

type currentUserFunc = func(context.Context) (int64, string, bool, bool)

// actorFromBus reads the effective request actor through the users.current_user
// bus hook so handlers remain decoupled from users session internals.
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

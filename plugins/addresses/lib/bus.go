// Package lib implements the lariv.addresses plugin, which manages address records
// verified against a pin-code reference table populated by CSV upload in preferences.
//
// The addresses plugin reads and publishes these keys on core.App. Other plugins
// never import its functions; they use the keys, route names, and fragment names below.
//
// Consumed:
//
//	db.pg                      *pgxpool.Pool, set by lariv.pgdb.
//	routes                     map of route name to getter, set by lariv.http_server.
//	html_frags                 fragment registry, set by lariv.http_server.
//	migrations                 *migration.Registry, set by lariv.migration.
//	dashboard.apps             the launchpad tile collection.
//	users.allowlists           updated via users.SetAllowlist for AllowAccess.
//	users.guards.auth          RequireAuth. Unauthenticated requests are redirected.
//	users.current_user         effective user ID, role, and superuser flag.
//	users.RoleAdmin            role constant from plugins/users/lib.
//
// Published:
//
//	routes                                "GET /dashboard/addresses" and all routes in routes.go
//	                                      (plus auto-mounted /partials/... and /nav/... variants).
//	html_frags                            "lariv.addresses.document", "lariv.addresses.nav", "lariv.addresses.body".
//	dashboard.apps.lariv.addresses        the Addresses launchpad tile.
//	migrations["addresses"]               schema migrations v1–v2 (via the migration registry).
//	models.lariv.address                  *pgdb.Model for addresses.addresses.
//	models.lariv.pin_code                 *pgdb.Model for addresses.pin_codes.
//	addresses.services.create_address     CreateAddressFunc
//	addresses.services.update_address     UpdateAddressFunc
//	addresses.services.delete_address     DeleteAddressFunc
//	addresses.services.get_address        GetAddressFunc
//	addresses.services.list_addresses     ListAddressesFunc
//	addresses.services.get_pin_code       GetPinCodeFunc
//	addresses.services.list_pin_codes     ListPinCodesFunc
//	addresses.services.import_pin_codes   ImportPinCodesFunc
package lib

import (
	"context"

	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const busNamespace = "addresses"

// currentUserFunc is the unnamed type users publishes as users.current_user.
type currentUserFunc = func(context.Context) (int64, string, bool, bool)

// actorFromBus resolves the effective principal for ctx. ok is false without a session.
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

// Package lib implements the lariv.bank_accounts plugin, which manages bank account
// records backed by a daily-synced Razorpay IFSC branch directory, publishes CRUD and
// listing services on the app bus, and serves role-gated HTML UI routes and pickers.
//
// The bank_accounts plugin reads and publishes these keys on core.App. Other plugins
// never import its functions; they use the keys, route names, and fragment names below.
//
// Consumed:
//
//	db.pg                                   *pgxpool.Pool, set by lariv.pgdb.
//	routes                                  map of route name to getter, set by lariv.http_server.
//	html_frags                              fragment registry, set by lariv.http_server.
//	http_server serve startup hooks         starts the daily IFSC directory sync.
//	migrations                              *migration.Registry, set by lariv.migration.
//	dashboard.apps                          the launchpad tile collection.
//	users.allowlists                        updated via users.SetAllowlist for AllowAccess.
//	users.guards.auth                       RequireAuth. Unauthenticated requests are redirected.
//	users.current_user                      effective user ID, role, and superuser flag.
//	users.RoleAdmin                         role constant from plugins/users/lib. Unassigned is not on the allowlist.
//
// Published:
//
//	routes                                      "GET /dashboard/bank-accounts" and all routes in routes.go
//	                                            (plus auto-mounted /partials/... and /nav/... variants).
//	html_frags                                  "lariv.bank_accounts.document", "lariv.bank_accounts.nav", "lariv.bank_accounts.body".
//	dashboard.apps.lariv.bank_accounts          the Bank Accounts launchpad tile.
//	migrations["bank_accounts"]                 schema migrations v1–v3 (via the migration registry).
//	models.lariv.bank_account                   *pgdb.Model for bank_accounts.bank_accounts.
//	models.lariv.bank                           *pgdb.Model for bank_accounts.banks, the per-branch IFSC
//	                                            directory synced daily from the Razorpay IFSC release.
//	                                            bank_accounts.ifsc_code references banks.ifsc.
//	bank_accounts.services.create_bank_account  CreateBankAccountFunc
//	bank_accounts.services.update_bank_account  UpdateBankAccountFunc
//	bank_accounts.services.delete_bank_account  DeleteBankAccountFunc
//	bank_accounts.services.get_bank_account     GetBankAccountFunc
//	bank_accounts.services.list_bank_accounts   ListBankAccountsFunc
package lib

import (
	"context"

	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const busNamespace = "bank_accounts"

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

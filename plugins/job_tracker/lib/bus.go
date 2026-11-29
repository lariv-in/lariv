package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	customer "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The job_tracker plugin reads and publishes these keys on core.App.
//
// Consumed:
//
//	db.pg                                  *pgxpool.Pool, set by lariv.pgdb.
//	routes                                 route registry, set by lariv.http_server.
//	html_frags                             fragment registry, set by lariv.http_server.
//	migrations                             *migration.Registry, set by lariv.migration.
//	dashboard.apps                         launchpad tile collection.
//	users.guards.auth                      RequireAuth.
//	users.current_user                     effective user ID, role, and superuser flag.
//	transacting_party.services.get_transacting_party         customer.GetTransactingPartyFunc.
//	transacting_party.services.require_existing     customer.RequireExistingTransactingPartyFunc.
//	finance_invoices.transition_hooks      invoice state-change hooks.
//
// Published:
//
//	routes                                      job and job-log routes in routes.go.
//	html_frags                                  "lariv.job_tracker.document", nav, and body.
//	dashboard.apps["lariv.job_tracker"]         the Jobs tile.
//	migrations["job_tracker"]                   schema migration, including job_id columns.
//	models.lariv.job                            *pgdb.Model for job_tracker.jobs.
//	models.lariv.job_log                        *pgdb.Model for job_tracker.job_logs.
//	finance_invoices.transition_hooks["job_tracker"]
//	                                            copies job_id onto the new invoice header.
const busNamespace = "job_tracker"

// currentUserFunc is the unnamed type users publishes as users.current_user.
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

func requireExistingCustomerFromBus(app *core.App, ctx context.Context, customerID int64) error {
	if customerID <= 0 {
		return ValidationError{Message: "transacting party is required"}
	}
	fn, ok := app.GetItem[customer.RequireExistingTransactingPartyFunc]("transacting_party", "services", "require_existing")
	if !ok || fn == nil {
		return errors.New("transacting_party.services.require_existing not available")
	}
	if _, err := fn(ctx, customerID); err != nil {
		return ValidationError{Message: "transacting party is required"}
	}
	return nil
}

func customerRecordFromBus(app *core.App, ctx context.Context, customerID int64) (customer.TransactingPartyRecord, error) {
	if customerID <= 0 {
		return customer.TransactingPartyRecord{}, ValidationError{Message: "transacting party is required"}
	}
	fn, ok := app.GetItem[customer.GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party")
	if !ok || fn == nil {
		return customer.TransactingPartyRecord{}, errors.New("transacting_party.services.get_transacting_party not available")
	}
	return fn(ctx, customerID)
}

// Package lib implements the lariv.transacting_party plugin: a unified
// transacting-party table wrapping either a company or an individual contact,
// bus CRUD/lookup services, HTML fragments, and picker/creation HTTP routes.
package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	contacts "github.com/lariv-in/lariv/plugins/contacts/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The transacting party plugin reads and publishes these keys on core.App. Other plugins never
// import its functions. They use the keys, route names, and html fragment names below.
//
// Consumed:
//
//	db.pg                                     *pgxpool.Pool, set by lariv.pgdb.
//	routes                                    map of route name to getter, set by lariv.http_server.
//	html_frags                                fragment registry, set by lariv.http_server.
//	migrations                                *migration.Registry, set by lariv.migration.
//	users.guards.auth                         RequireAuth. Unauthenticated requests are redirected.
//	users.current_user                        effective user ID, role, and superuser flag.
//	users.allowlists                          allowlist registry (seeded empty for transacting_party.access).
//	companies.services.company_display_label  companies.CompanyDisplayLabelFunc: look up company name by ID.
//	companies.services.get_company            companies.GetCompanyFunc: verify company existence.
//	contacts.services.get_contact             contacts.GetContactFunc: verify contact existence and read name.
//
// Published:
//
//	routes                                "GET /dashboard/transacting-parties/pick" and all routes in routes.go.
//	html_frags                            "lariv.transacting_party.document", "lariv.transacting_party.nav", "lariv.transacting_party.body".
//	migrations["transacting_party"]                the schema migration (via the migration registry).
//	models.lariv.transacting_party                 *pgdb.Model for transacting_party.transacting_parties.
//	transacting_party.services.create_transacting_party     CreateTransactingPartyFunc: find or create a transacting party for a company or contact.
//	transacting_party.services.update_transacting_party     UpdateTransactingPartyFunc: point an existing transacting party at a company or contact.
//	transacting_party.services.delete_transacting_party     DeleteTransactingPartyFunc: delete a transacting party by ID.
//	transacting_party.services.get_transacting_party        GetTransactingPartyFunc: load a transacting party by ID with its party display name.
//	transacting_party.services.search_transacting_parties   SearchTransactingPartiesFunc: search transacting parties by party display name.
//	transacting_party.services.list_transacting_parties     ListTransactingPartiesFunc: one page of transacting parties, using the table page size.
//	transacting_party.services.list_transacting_parties_query ListTransactingPartiesQueryFunc: one sorted page of transacting parties; an invalid search is a ValidationError.
//	transacting_party.services.require_existing             RequireExistingTransactingPartyFunc: verify a transacting party ID exists.
//	transacting_party.services.display_name                 TransactingPartyDisplayNameFunc: resolve the display name for a transacting party ID.
//	transacting_party.services.detail_href                  TransactingPartyDetailHrefFunc: resolve the party detail URL for a transacting party.
const busNamespace = "transacting_party"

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

func companyDisplayLabel(app *core.App, ctx context.Context, id int64) string {
	if id <= 0 {
		return ""
	}
	fn, ok := app.GetItem[companies.CompanyDisplayLabelFunc]("companies", "services", "company_display_label")
	if !ok || fn == nil {
		return ""
	}
	label, err := fn(ctx, id)
	if err != nil {
		return ""
	}
	return label
}

func contactDisplayLabel(app *core.App, ctx context.Context, id int64) string {
	if id <= 0 {
		return ""
	}
	fn, ok := app.GetItem[contacts.GetContactFunc]("contacts", "services", "get_contact")
	if !ok || fn == nil {
		return ""
	}
	c, err := fn(ctx, id)
	if err != nil {
		return ""
	}
	return c.Name
}

func verifyCompanyExists(app *core.App, ctx context.Context, companyID int64) error {
	if companyID <= 0 {
		return nil
	}
	fn, ok := app.GetItem[companies.GetCompanyFunc]("companies", "services", "get_company")
	if !ok || fn == nil {
		return errors.New("companies.services.get_company not available")
	}
	if _, err := fn(ctx, companyID); err != nil {
		return ValidationError{Message: "company not found"}
	}
	return nil
}

func verifyContactExists(app *core.App, ctx context.Context, individualID int64) error {
	if individualID <= 0 {
		return nil
	}
	fn, ok := app.GetItem[contacts.GetContactFunc]("contacts", "services", "get_contact")
	if !ok || fn == nil {
		return errors.New("contacts.services.get_contact not available")
	}
	if _, err := fn(ctx, individualID); err != nil {
		return ValidationError{Message: "contact not found"}
	}
	return nil
}

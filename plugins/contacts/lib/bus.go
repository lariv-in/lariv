// Package lib implements the lariv.contacts plugin, which manages contact records
// optionally linked to companies, exposes CRUD and search services on the app bus,
// and serves role-gated HTML UI routes and picker modals.
//
// The contacts plugin reads and publishes these keys on core.App. Other plugins never
// import its functions; they use the keys, route names, and html fragment names below.
//
// Consumed:
//
//	db.pg                                    *pgxpool.Pool, set by lariv.pgdb.
//	routes                                   map of route name to getter, set by lariv.http_server.
//	                                         Also resolves companies.select and companies.detail paths.
//	html_frags                               fragment registry, set by lariv.http_server.
//	migrations                               *migration.Registry, set by lariv.migration.
//	dashboard.apps                           the launchpad tile collection.
//	users.allowlists                         updated via users.SetAllowlist for AllowAccess.
//	users.guards.auth                        RequireAuth. Unauthenticated requests are redirected.
//	users.current_user                       effective user ID, role, and superuser flag.
//	users.RoleAdmin                          role constant from plugins/users/lib. Unassigned is not on the allowlist.
//	companies.services.company_display_label companies.CompanyDisplayLabelFunc: look up company name by ID.
//	companies.services.get_company           companies.GetCompanyFunc: verify company existence/visibility.
//
// Published:
//
//	routes                              "GET /dashboard/contacts" and all routes in routes.go
//	                                    (plus auto-mounted /partials/... and /nav/... variants).
//	html_frags                          "lariv.contacts.document", "lariv.contacts.nav", and
//	                                    "lariv.contacts.body".
//	dashboard.apps.lariv.contacts       the Contacts launchpad tile.
//	migrations["contacts"]              schema migration create_contacts (v1).
//	models.lariv.contact                *pgdb.Model for contacts.contacts.
//	contacts.services.create_contact    CreateContactFunc: create a contact.
//	contacts.services.update_contact    UpdateContactFunc: update a contact by ID.
//	contacts.services.delete_contact    DeleteContactFunc: delete a contact by ID.
//	contacts.services.get_contact       GetContactFunc: load a contact by ID.
//	contacts.services.search_contacts   SearchContactsFunc: search contacts by name/email/phone.
package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const busNamespace = "contacts"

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

// companyDisplayLabel returns the display name for id via companies.services.company_display_label,
// or "" when id is non-positive, the service is absent, or the lookup fails.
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

// verifyCompanyExists confirms a positive companyID resolves through companies.services.get_company.
// Nil or non-positive IDs represent an unlinked contact and succeed without calling the bus.
func verifyCompanyExists(app *core.App, ctx context.Context, companyID *int64) error {
	if companyID == nil || *companyID <= 0 {
		return nil
	}
	fn, ok := app.GetItem[companies.GetCompanyFunc]("companies", "services", "get_company")
	if !ok || fn == nil {
		return errors.New("companies.services.get_company not available")
	}
	if _, err := fn(ctx, *companyID); err != nil {
		return ValidationError{Message: "company not found"}
	}
	return nil
}

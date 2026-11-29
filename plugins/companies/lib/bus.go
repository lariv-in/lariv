package lib

import (
	"context"
	"sort"

	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The companies plugin reads and publishes these keys on core.App. Other plugins never
// import its functions. They use the keys, route names, and html fragment names below.
//
// Consumed:
//
//	db.pg                               *pgxpool.Pool, set by lariv.pgdb.
//	routes                              map of route name to getter, set by lariv.http_server.
//	html_frags                          fragment registry, set by lariv.http_server.
//	migrations                          *migration.Registry, set by lariv.migration.
//	dashboard.apps                      the launchpad tile collection.
//	users.guards.auth                   RequireAuth. Unauthenticated requests are redirected.
//	users.current_user                  effective user ID, role, and superuser flag.
//	users.services.find_by_identifier   FindByIdentifierFunc: look up user by email when adding members.
//	users.RoleAdmin, users.RoleUnassigned, users.RoleSuperuser (constants).
//
// Published:
//
//	routes                              "GET /dashboard/companies" and all routes in routes.go.
//	html_frags                          "lariv.companies.document", "lariv.companies.body".
//	dashboard.apps["lariv.companies"]   the app tile.
//	migrations["companies"]             the schema migration (via the migration registry).
//	models.lariv.company                *pgdb.Model for companies.companies.
//	companies.after_create              *map[string]any of AfterCreateFunc, seeded in Provide.
//	companies.services.create_company   CreateCompanyFunc: create a company + owner membership + hooks.
//	companies.services.update_company   UpdateCompanyFunc: update a company by ID.
//	companies.services.delete_company   DeleteCompanyFunc: delete a company by ID.
//	companies.services.get_company      GetCompanyFunc: load a scoped company by ID.
//	companies.services.search_companies SearchCompaniesFunc: search scoped companies.
//	companies.services.set_active_company       SetActiveCompanyFunc: set active company preference.
//	companies.services.active_company_for_user  ActiveCompanyForUserFunc: resolve active company ID.
//	companies.services.company_display_label    CompanyDisplayLabelFunc: resolve company name by ID.
//	companies.services.user_owns_company        UserOwnsCompanyFunc: check if user owns company.
//	companies.services.formatted_address_for_typst FormattedAddressForTypstFunc: format Typst address.
const (
	busNamespace   = "companies"
	busAfterCreate = "after_create"
)

// AfterCreateFunc runs after a company and its owner membership are created.
type AfterCreateFunc = func(ctx context.Context, companyID, ownerUserID int64) error

// SeedExtensions initializes the empty extension collections on app during Provide.
func SeedExtensions(app *core.App) {
	app.SetItem(&map[string]any{}, busNamespace, busAfterCreate)
}

func runAfterCreate(app *core.App, ctx context.Context, companyID, ownerUserID int64) error {
	raw, ok := app.GetItem[*map[string]any](busNamespace, busAfterCreate)
	if !ok || raw == nil || len(*raw) == 0 {
		return nil
	}
	keys := make([]string, 0, len(*raw))
	for k := range *raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if fn, ok := (*raw)[k].(AfterCreateFunc); ok && fn != nil {
			if err := fn(ctx, companyID, ownerUserID); err != nil {
				return err
			}
		}
	}
	return nil
}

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

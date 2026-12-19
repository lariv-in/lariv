// Package lib implements the lariv.crm plugin: CRM schema models and migrations
// (leads, converted/failed leads, tags, updates, timelines), lifecycle bus
// services, HTML fragments, and role-gated HTTP routes.
package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	customer "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The crm plugin reads and publishes these keys on core.App. Other plugins never
// import its functions. They use the keys, route names, and html fragment names below.
//
// Consumed:
//
//	db.pg                                     *pgxpool.Pool, set by lariv.pgdb.
//	routes                                    map of route name to getter, set by lariv.http_server.
//	html_frags                                fragment registry, set by lariv.http_server.
//	migrations                                *migration.Registry, set by lariv.migration.
//	dashboard.apps                            the launchpad tile collection (writes lariv.crm).
//	users.guards.auth                         RequireAuth. Unauthenticated requests are redirected.
//	users.current_user                        effective user ID, role, and superuser flag.
//	users.allowlists                          allowlist registry (seeded empty for crm.access).
//	transacting_party.services.get_transacting_party   customer.GetTransactingPartyFunc: resolve party record + href.
//	transacting_party.services.require_existing        customer.RequireExistingTransactingPartyFunc: verify party ID exists.
//	transacting_party.services.display_name            customer.TransactingPartyDisplayNameFunc: resolve party display name.
//	companies.services.company_display_label  companies.CompanyDisplayLabelFunc: look up company name by ID.
//
// Published:
//
//	routes                                "GET /dashboard/crm/leads" and all routes in routes.go.
//	html_frags                            "lariv.crm.document", "lariv.crm.nav", "lariv.crm.body".
//	dashboard.apps["lariv.crm"]           the app tile.
//	migrations["crm"]                     the schema migration (via the migration registry).
//	models.lariv.lead                     *pgdb.Model for crm.leads.
//	models.lariv.converted_lead           *pgdb.Model for crm.converted_leads.
//	models.lariv.failed_lead              *pgdb.Model for crm.failed_leads.
//	models.lariv.lead_tag                 *pgdb.Model for crm.lead_tags.
//	models.lariv.lead_update              *pgdb.Model for crm.lead_updates.
//	models.lariv.lead_timeline            *pgdb.Model for crm.lead_timelines.
//	crm.services.create_lead              CreateLeadFunc: create a lead + tags + timeline entry.
//	crm.services.update_lead              UpdateLeadFunc: update a lead + tags.
//	crm.services.delete_lead              DeleteLeadFunc: delete an active lead by ID.
//	crm.services.get_lead                 GetLeadFunc: load a lead record with status and tags.
//	crm.services.search_leads             SearchLeadsFunc: search leads by query/status/limit.
//	crm.services.convert_lead             ConvertLeadFunc: convert an active lead.
//	crm.services.fail_lead                FailLeadFunc: mark an active or converted lead as failed.
//	crm.services.reactivate_lead          ReactivateLeadFunc: reactivate a converted or failed lead.
//	crm.services.create_lead_tag          CreateLeadTagFunc: create a lead tag.
//	crm.services.update_lead_tag          UpdateLeadTagFunc: update a lead tag.
//	crm.services.delete_lead_tag          DeleteLeadTagFunc: delete a lead tag.
//	crm.services.get_lead_tag             GetLeadTagFunc: load a lead tag by ID.
//	crm.services.search_lead_tags         SearchLeadTagsFunc: search lead tags.
//	crm.services.create_lead_update       CreateLeadUpdateFunc: create a lead update.
//	crm.services.update_lead_update       UpdateLeadUpdateFunc: update a lead update.
//	crm.services.delete_lead_update       DeleteLeadUpdateFunc: delete a lead update.
//	crm.services.get_lead_update          GetLeadUpdateFunc: load a lead update by ID.
//	crm.services.search_lead_updates      SearchLeadUpdatesFunc: search lead updates.
const busNamespace = "crm"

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

func getCustomerFromBus(app *core.App, ctx context.Context, customerID int64) (customer.TransactingPartyRecord, error) {
	if customerID <= 0 {
		return customer.TransactingPartyRecord{}, ValidationError{Message: "transacting party is required"}
	}
	fn, ok := app.GetItem[customer.GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party")
	if !ok || fn == nil {
		return customer.TransactingPartyRecord{}, errors.New("transacting_party.services.get_transacting_party not available")
	}
	return fn(ctx, customerID)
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

func customerDisplayNameFromBus(app *core.App, ctx context.Context, customerID int64) string {
	if customerID <= 0 {
		return ""
	}
	fn, ok := app.GetItem[customer.TransactingPartyDisplayNameFunc]("transacting_party", "services", "display_name")
	if !ok || fn == nil {
		return ""
	}
	return fn(ctx, customerID)
}

func companyDisplayLabelFromBus(app *core.App, ctx context.Context, companyID int64) string {
	if companyID <= 0 {
		return ""
	}
	fn, ok := app.GetItem[companies.CompanyDisplayLabelFunc]("companies", "services", "company_display_label")
	if !ok || fn == nil {
		return ""
	}
	label, err := fn(ctx, companyID)
	if err != nil {
		return ""
	}
	return label
}

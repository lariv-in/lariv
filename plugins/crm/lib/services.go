package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// Lead service function types published on core.App under "crm.services.*".
type CreateLeadFunc = func(ctx context.Context, input LeadWrite) (int64, error)
type UpdateLeadFunc = func(ctx context.Context, leadID int64, input LeadWrite) (int64, error)
type DeleteLeadFunc = func(ctx context.Context, leadID int64) error
type GetLeadFunc = func(ctx context.Context, leadID int64) (LeadRecord, error)
type SearchLeadsFunc = func(ctx context.Context, query string, status string, limit int) ([]LeadListRow, error)
type ConvertLeadFunc = func(ctx context.Context, leadID int64) (int64, error)
type FailLeadFunc = func(ctx context.Context, leadID int64, reason *string) (int64, error)
type ReactivateLeadFunc = func(ctx context.Context, leadID int64) error

// LeadTag service function types published on core.App under "crm.services.*".
type CreateLeadTagFunc = func(ctx context.Context, name, color string) (LeadTag, error)
type UpdateLeadTagFunc = func(ctx context.Context, tagID int64, name, color string) (LeadTag, error)
type DeleteLeadTagFunc = func(ctx context.Context, tagID int64) error
type GetLeadTagFunc = func(ctx context.Context, tagID int64) (LeadTag, error)
type SearchLeadTagsFunc = func(ctx context.Context, query string, limit int) ([]LeadTag, error)

// LeadUpdate service function types published on core.App under "crm.services.*".
type CreateLeadUpdateFunc = func(ctx context.Context, input LeadUpdateWrite) (LeadUpdate, error)
type UpdateLeadUpdateFunc = func(ctx context.Context, updateID int64, input LeadUpdateWrite) (LeadUpdate, error)
type DeleteLeadUpdateFunc = func(ctx context.Context, updateID int64) error
type GetLeadUpdateFunc = func(ctx context.Context, updateID int64) (LeadUpdate, error)
type SearchLeadUpdatesFunc = func(ctx context.Context, leadID int64, query string, limit int) ([]LeadUpdate, error)

func installServices(app *core.App) {
	app.SetItem(createLeadService(app), busNamespace, "services", "create_lead")
	app.SetItem(updateLeadService(app), busNamespace, "services", "update_lead")
	app.SetItem(deleteLeadService(app), busNamespace, "services", "delete_lead")
	app.SetItem(getLeadService(app), busNamespace, "services", "get_lead")
	app.SetItem(searchLeadsService(app), busNamespace, "services", "search_leads")
	app.SetItem(convertLeadService(app), busNamespace, "services", "convert_lead")
	app.SetItem(failLeadService(app), busNamespace, "services", "fail_lead")
	app.SetItem(reactivateLeadService(app), busNamespace, "services", "reactivate_lead")

	app.SetItem(createLeadTagService(app), busNamespace, "services", "create_lead_tag")
	app.SetItem(updateLeadTagService(app), busNamespace, "services", "update_lead_tag")
	app.SetItem(deleteLeadTagService(app), busNamespace, "services", "delete_lead_tag")
	app.SetItem(getLeadTagService(app), busNamespace, "services", "get_lead_tag")
	app.SetItem(searchLeadTagsService(app), busNamespace, "services", "search_lead_tags")

	app.SetItem(createLeadUpdateService(app), busNamespace, "services", "create_lead_update")
	app.SetItem(updateLeadUpdateService(app), busNamespace, "services", "update_lead_update")
	app.SetItem(deleteLeadUpdateService(app), busNamespace, "services", "delete_lead_update")
	app.SetItem(getLeadUpdateService(app), busNamespace, "services", "get_lead_update")
	app.SetItem(searchLeadUpdatesService(app), busNamespace, "services", "search_lead_updates")
}

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

func createLeadService(app *core.App) CreateLeadFunc {
	return func(ctx context.Context, input LeadWrite) (int64, error) {
		if err := requireExistingCustomerFromBus(app, ctx, input.TransactingPartyID); err != nil {
			return 0, err
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		if input.AssignedToID != nil && *input.AssignedToID > 0 && !userExists(ctx, pool, *input.AssignedToID) {
			return 0, ValidationError{Message: "assigned user not found"}
		}
		return createLead(ctx, pool, input)
	}
}

func updateLeadService(app *core.App) UpdateLeadFunc {
	return func(ctx context.Context, leadID int64, input LeadWrite) (int64, error) {
		if err := requireExistingCustomerFromBus(app, ctx, input.TransactingPartyID); err != nil {
			return 0, err
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		if input.AssignedToID != nil && *input.AssignedToID > 0 && !userExists(ctx, pool, *input.AssignedToID) {
			return 0, ValidationError{Message: "assigned user not found"}
		}
		return updateLead(ctx, pool, leadID, input)
	}
}

func deleteLeadService(app *core.App) DeleteLeadFunc {
	return func(ctx context.Context, leadID int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteLead(ctx, pool, leadID)
	}
}

func getLeadService(app *core.App) GetLeadFunc {
	return func(ctx context.Context, leadID int64) (LeadRecord, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return LeadRecord{}, err
		}
		return getLeadRecord(app, ctx, pool, leadID)
	}
}

func searchLeadsService(app *core.App) SearchLeadsFunc {
	return func(ctx context.Context, query string, status string, limit int) ([]LeadListRow, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		model, _ := LeadModel(app)
		rows, _, err := listLeads(ctx, pool, model, status, 0, query, "", 1, limit)
		return rows, err
	}
}

func convertLeadService(app *core.App) ConvertLeadFunc {
	return func(ctx context.Context, leadID int64) (int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		return convertLead(ctx, pool, leadID)
	}
}

func failLeadService(app *core.App) FailLeadFunc {
	return func(ctx context.Context, leadID int64, reason *string) (int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		return failLead(ctx, pool, leadID, reason)
	}
}

func reactivateLeadService(app *core.App) ReactivateLeadFunc {
	return func(ctx context.Context, leadID int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return reactivateLead(ctx, pool, leadID)
	}
}

func createLeadTagService(app *core.App) CreateLeadTagFunc {
	return func(ctx context.Context, name, color string) (LeadTag, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return LeadTag{}, err
		}
		return createLeadTag(ctx, pool, name, color)
	}
}

func updateLeadTagService(app *core.App) UpdateLeadTagFunc {
	return func(ctx context.Context, tagID int64, name, color string) (LeadTag, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return LeadTag{}, err
		}
		return updateLeadTag(ctx, pool, tagID, name, color)
	}
}

func deleteLeadTagService(app *core.App) DeleteLeadTagFunc {
	return func(ctx context.Context, tagID int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteLeadTag(ctx, pool, tagID)
	}
}

func getLeadTagService(app *core.App) GetLeadTagFunc {
	return func(ctx context.Context, tagID int64) (LeadTag, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return LeadTag{}, err
		}
		return getLeadTag(ctx, pool, tagID)
	}
}

func searchLeadTagsService(app *core.App) SearchLeadTagsFunc {
	return func(ctx context.Context, query string, limit int) ([]LeadTag, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		model, _ := LeadTagModel(app)
		rows, _, err := listLeadTags(ctx, pool, model, query, "", 1, limit)
		return rows, err
	}
}

func createLeadUpdateService(app *core.App) CreateLeadUpdateFunc {
	return func(ctx context.Context, input LeadUpdateWrite) (LeadUpdate, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return LeadUpdate{}, err
		}
		return createLeadUpdate(ctx, pool, input)
	}
}

func updateLeadUpdateService(app *core.App) UpdateLeadUpdateFunc {
	return func(ctx context.Context, updateID int64, input LeadUpdateWrite) (LeadUpdate, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return LeadUpdate{}, err
		}
		return updateLeadUpdate(ctx, pool, updateID, input)
	}
}

func deleteLeadUpdateService(app *core.App) DeleteLeadUpdateFunc {
	return func(ctx context.Context, updateID int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteLeadUpdate(ctx, pool, updateID)
	}
}

func getLeadUpdateService(app *core.App) GetLeadUpdateFunc {
	return func(ctx context.Context, updateID int64) (LeadUpdate, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return LeadUpdate{}, err
		}
		return getLeadUpdate(ctx, pool, updateID)
	}
}

func searchLeadUpdatesService(app *core.App) SearchLeadUpdatesFunc {
	return func(ctx context.Context, leadID int64, query string, limit int) ([]LeadUpdate, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return listLeadUpdates(ctx, pool, leadID, query, limit)
	}
}

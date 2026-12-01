package lib

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// CreateTransactingPartyFunc finds or creates a transacting party for a company or contact.
type CreateTransactingPartyFunc = func(ctx context.Context, input TransactingPartyWrite) (int64, error)

// UpdateTransactingPartyFunc points an existing transacting party at a company or contact.
type UpdateTransactingPartyFunc = func(ctx context.Context, customerID int64, input TransactingPartyWrite) (int64, error)

// DeleteTransactingPartyFunc deletes a transacting party by ID.
type DeleteTransactingPartyFunc = func(ctx context.Context, customerID int64) error

// GetTransactingPartyFunc loads a transacting party record (including its party display name) by ID.
type GetTransactingPartyFunc = func(ctx context.Context, customerID int64) (TransactingPartyRecord, error)

// SearchTransactingPartiesFunc searches transacting parties by party display name.
type SearchTransactingPartiesFunc = func(ctx context.Context, query string, limit int) ([]TransactingPartyRecord, error)

// ListTransactingPartiesFunc returns one page of transacting parties and the total number of matches.
type ListTransactingPartiesFunc = func(ctx context.Context, query string, page, pageSize int) ([]TransactingPartyRecord, int64, error)

// ListTransactingPartiesParams selects one sorted page of transacting parties.
// Sort is "Name ASC" or "Name DESC"; empty means "Name ASC".
type ListTransactingPartiesParams struct {
	Query    string
	Sort     string
	Page     int
	PageSize int
}

// ListTransactingPartiesQueryFunc is ListTransactingPartiesFunc with a sort order.
// An invalid search query returns a ValidationError.
type ListTransactingPartiesQueryFunc = func(ctx context.Context, params ListTransactingPartiesParams) ([]TransactingPartyRecord, int64, error)

// RequireExistingTransactingPartyFunc verifies that customerID exists in transacting_party.transacting_parties.
type RequireExistingTransactingPartyFunc = func(ctx context.Context, customerID int64) (int64, error)

// TransactingPartyDisplayNameFunc resolves the display name for transacting partyID (empty string if not found).
type TransactingPartyDisplayNameFunc = func(ctx context.Context, customerID int64) string

// TransactingPartyDetailHrefFunc resolves the party detail URL for a transacting party.
type TransactingPartyDetailHrefFunc = func(c TransactingParty) string

func installServices(app *core.App) {
	app.SetItem(createTransactingPartyService(app), busNamespace, "services", "create_transacting_party")
	app.SetItem(updateTransactingPartyService(app), busNamespace, "services", "update_transacting_party")
	app.SetItem(deleteTransactingPartyService(app), busNamespace, "services", "delete_transacting_party")
	app.SetItem(getTransactingPartyService(app), busNamespace, "services", "get_transacting_party")
	app.SetItem(listTransactingPartiesQueryService(app), busNamespace, "services", "list_transacting_parties_query")
	app.SetItem(searchTransactingPartiesService(app), busNamespace, "services", "search_transacting_parties")
	app.SetItem(listTransactingPartiesService(app), busNamespace, "services", "list_transacting_parties")
	app.SetItem(requireExistingService(app), busNamespace, "services", "require_existing")
	app.SetItem(displayNameService(app), busNamespace, "services", "display_name")
	app.SetItem(detailHrefService(app), busNamespace, "services", "detail_href")
}

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

func createTransactingPartyService(app *core.App) CreateTransactingPartyFunc {
	return func(ctx context.Context, input TransactingPartyWrite) (int64, error) {
		if _, _, _, err := validatePartyChoice(input.CompanyID, input.IndividualID); err != nil {
			return 0, err
		}
		if input.CompanyID > 0 {
			if err := verifyCompanyExists(app, ctx, input.CompanyID); err != nil {
				return 0, err
			}
		} else {
			if err := verifyContactExists(app, ctx, input.IndividualID); err != nil {
				return 0, err
			}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		return createForParty(ctx, pool, input.CompanyID, input.IndividualID)
	}
}

func updateTransactingPartyService(app *core.App) UpdateTransactingPartyFunc {
	return func(ctx context.Context, customerID int64, input TransactingPartyWrite) (int64, error) {
		if customerID <= 0 {
			return 0, ValidationError{Message: "update_transacting_party requires a positive transacting party id"}
		}
		if _, _, _, err := validatePartyChoice(input.CompanyID, input.IndividualID); err != nil {
			return 0, err
		}
		if input.CompanyID > 0 {
			if err := verifyCompanyExists(app, ctx, input.CompanyID); err != nil {
				return 0, err
			}
		} else {
			if err := verifyContactExists(app, ctx, input.IndividualID); err != nil {
				return 0, err
			}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		return updateForParty(ctx, pool, customerID, input.CompanyID, input.IndividualID)
	}
}

func deleteTransactingPartyService(app *core.App) DeleteTransactingPartyFunc {
	return func(ctx context.Context, customerID int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteTransactingParty(ctx, pool, customerID)
	}
}

func getTransactingPartyService(app *core.App) GetTransactingPartyFunc {
	return func(ctx context.Context, customerID int64) (TransactingPartyRecord, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return TransactingPartyRecord{}, err
		}
		return loadTransactingPartyRecord(app, ctx, pool, customerID)
	}
}

func listTransactingPartiesService(app *core.App) ListTransactingPartiesFunc {
	return func(ctx context.Context, query string, page, pageSize int) ([]TransactingPartyRecord, int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, 0, err
		}
		model, err := Model(app)
		if err != nil {
			return nil, 0, err
		}
		return listTransactingParties(app, ctx, pool, model, query, "", page, ParsePageSize(strconv.Itoa(pageSize)))
	}
}

func listTransactingPartiesQueryService(app *core.App) ListTransactingPartiesQueryFunc {
	return func(ctx context.Context, params ListTransactingPartiesParams) ([]TransactingPartyRecord, int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, 0, err
		}
		model, err := Model(app)
		if err != nil {
			return nil, 0, err
		}
		return listTransactingParties(app, ctx, pool, model, params.Query, params.Sort, params.Page, ParsePageSize(strconv.Itoa(params.PageSize)))
	}
}

func searchTransactingPartiesService(app *core.App) SearchTransactingPartiesFunc {
	return func(ctx context.Context, query string, limit int) ([]TransactingPartyRecord, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return searchTransactingParties(app, ctx, pool, query, limit)
	}
}

func requireExistingService(app *core.App) RequireExistingTransactingPartyFunc {
	return func(ctx context.Context, customerID int64) (int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		return requireExistingTransactingParty(ctx, pool, customerID)
	}
}

func displayNameService(app *core.App) TransactingPartyDisplayNameFunc {
	return func(ctx context.Context, customerID int64) string {
		if customerID <= 0 {
			return ""
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return ""
		}
		rec, err := loadTransactingPartyRecord(app, ctx, pool, customerID)
		if err != nil {
			return ""
		}
		return rec.Name
	}
}

func detailHrefService(app *core.App) TransactingPartyDetailHrefFunc {
	return func(c TransactingParty) string {
		return transactingPartyDetailHref(app, c)
	}
}

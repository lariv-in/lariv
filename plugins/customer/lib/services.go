package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// CreateCustomerFunc finds or creates a customer for a company or contact.
type CreateCustomerFunc = func(ctx context.Context, input CustomerWrite) (int64, error)

// UpdateCustomerFunc points an existing customer at a company or contact.
type UpdateCustomerFunc = func(ctx context.Context, customerID int64, input CustomerWrite) (int64, error)

// DeleteCustomerFunc deletes a customer by ID.
type DeleteCustomerFunc = func(ctx context.Context, customerID int64) error

// GetCustomerFunc loads a customer record (including its party display name) by ID.
type GetCustomerFunc = func(ctx context.Context, customerID int64) (CustomerRecord, error)

// SearchCustomersFunc searches customers by party display name.
type SearchCustomersFunc = func(ctx context.Context, query string, limit int) ([]CustomerRecord, error)

// RequireExistingCustomerFunc verifies that customerID exists in customer.customers.
type RequireExistingCustomerFunc = func(ctx context.Context, customerID int64) (int64, error)

// CustomerDisplayNameFunc resolves the display name for customerID (empty string if not found).
type CustomerDisplayNameFunc = func(ctx context.Context, customerID int64) string

// CustomerDetailHrefFunc resolves the party detail URL for a customer.
type CustomerDetailHrefFunc = func(c Customer) string

func installServices(app *core.App) {
	app.SetItem(createCustomerService(app), busNamespace, "services", "create_customer")
	app.SetItem(updateCustomerService(app), busNamespace, "services", "update_customer")
	app.SetItem(deleteCustomerService(app), busNamespace, "services", "delete_customer")
	app.SetItem(getCustomerService(app), busNamespace, "services", "get_customer")
	app.SetItem(searchCustomersService(app), busNamespace, "services", "search_customers")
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

func createCustomerService(app *core.App) CreateCustomerFunc {
	return func(ctx context.Context, input CustomerWrite) (int64, error) {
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

func updateCustomerService(app *core.App) UpdateCustomerFunc {
	return func(ctx context.Context, customerID int64, input CustomerWrite) (int64, error) {
		if customerID <= 0 {
			return 0, ValidationError{Message: "update_customer requires a positive customer id"}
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

func deleteCustomerService(app *core.App) DeleteCustomerFunc {
	return func(ctx context.Context, customerID int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteCustomer(ctx, pool, customerID)
	}
}

func getCustomerService(app *core.App) GetCustomerFunc {
	return func(ctx context.Context, customerID int64) (CustomerRecord, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return CustomerRecord{}, err
		}
		return loadCustomerRecord(app, ctx, pool, customerID)
	}
}

func searchCustomersService(app *core.App) SearchCustomersFunc {
	return func(ctx context.Context, query string, limit int) ([]CustomerRecord, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return searchCustomers(app, ctx, pool, query, limit)
	}
}

func requireExistingService(app *core.App) RequireExistingCustomerFunc {
	return func(ctx context.Context, customerID int64) (int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, err
		}
		return requireExistingCustomer(ctx, pool, customerID)
	}
}

func displayNameService(app *core.App) CustomerDisplayNameFunc {
	return func(ctx context.Context, customerID int64) string {
		if customerID <= 0 {
			return ""
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return ""
		}
		rec, err := loadCustomerRecord(app, ctx, pool, customerID)
		if err != nil {
			return ""
		}
		return rec.Name
	}
}

func detailHrefService(app *core.App) CustomerDetailHrefFunc {
	return func(c Customer) string {
		return customerDetailHref(app, c)
	}
}

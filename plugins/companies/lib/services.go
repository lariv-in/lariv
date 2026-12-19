package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// CreateCompanyFunc creates a company and runs registered after_create hooks.
// Unlike the HTTP create handler, it returns any error from after_create hooks.
type CreateCompanyFunc = func(ctx context.Context, input CompanyWrite) (Company, error)

// UpdateCompanyFunc updates an existing company by ID.
type UpdateCompanyFunc = func(ctx context.Context, companyID int64, input CompanyWrite) (Company, error)

// DeleteCompanyFunc deletes a company by ID.
type DeleteCompanyFunc = func(ctx context.Context, companyID int64) error

// GetCompanyFunc loads a company by ID.
type GetCompanyFunc = func(ctx context.Context, companyID int64) (Company, error)

// SearchCompaniesFunc searches companies by case-insensitive substring match against
// name, email, or city, ordered by id DESC. Non-positive limit defaults to 20 and caps at 50.
type SearchCompaniesFunc = func(ctx context.Context, query string, limit int) ([]Company, error)

// CompanyDisplayLabelFunc returns the company's display name for id, or ("", nil)
// when id is non-positive or no matching row exists.
type CompanyDisplayLabelFunc = func(ctx context.Context, id int64) (string, error)

// FormattedAddressForTypstFunc formats a Company's address for Typst invoice templates.
type FormattedAddressForTypstFunc = func(c Company) string

func installServices(app *core.App) {
	app.SetItem(createCompanyService(app), busNamespace, "services", "create_company")
	app.SetItem(updateCompanyService(app), busNamespace, "services", "update_company")
	app.SetItem(deleteCompanyService(app), busNamespace, "services", "delete_company")
	app.SetItem(getCompanyService(app), busNamespace, "services", "get_company")
	app.SetItem(searchCompaniesService(app), busNamespace, "services", "search_companies")
	app.SetItem(companyDisplayLabelService(app), busNamespace, "services", "company_display_label")
	app.SetItem(FormattedAddressForTypstFunc(func(c Company) string { return c.FormattedAddressForTypst() }), busNamespace, "services", "formatted_address_for_typst")
}

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

func createCompanyService(app *core.App) CreateCompanyFunc {
	return func(ctx context.Context, input CompanyWrite) (Company, error) {
		if _, err := requireCompanyName(input.Name); err != nil {
			return Company{}, err
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return Company{}, err
		}
		c, err := createCompany(ctx, pool, input)
		if err != nil {
			return Company{}, err
		}
		if err := runAfterCreate(app, ctx, c.ID); err != nil {
			return Company{}, err
		}
		return c, nil
	}
}

func updateCompanyService(app *core.App) UpdateCompanyFunc {
	return func(ctx context.Context, companyID int64, input CompanyWrite) (Company, error) {
		if companyID <= 0 {
			return Company{}, ValidationError{Message: "update_company requires a positive company id"}
		}
		if _, err := requireCompanyName(input.Name); err != nil {
			return Company{}, err
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return Company{}, err
		}
		return updateCompany(ctx, pool, companyID, input)
	}
}

func deleteCompanyService(app *core.App) DeleteCompanyFunc {
	return func(ctx context.Context, companyID int64) error {
		if companyID <= 0 {
			return ValidationError{Message: "delete_company requires a positive company id"}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteCompany(ctx, pool, companyID)
	}
}

func getCompanyService(app *core.App) GetCompanyFunc {
	return func(ctx context.Context, companyID int64) (Company, error) {
		if companyID <= 0 {
			return Company{}, ValidationError{Message: "get_company requires a positive company id"}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return Company{}, err
		}
		c, ok, err := findCompany(ctx, pool, companyID)
		if err != nil {
			return Company{}, err
		}
		if !ok {
			return Company{}, NotFoundError{Message: "company not found"}
		}
		return c, nil
	}
}

func searchCompaniesService(app *core.App) SearchCompaniesFunc {
	return func(ctx context.Context, query string, limit int) ([]Company, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return searchCompanies(ctx, pool, query, limit)
	}
}

func companyDisplayLabelService(app *core.App) CompanyDisplayLabelFunc {
	return func(ctx context.Context, id int64) (string, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return "", err
		}
		return companyDisplayLabel(ctx, pool, id)
	}
}

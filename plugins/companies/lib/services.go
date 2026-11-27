package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// CreateCompanyFunc creates a company, assigns ownerUserID as owner, and runs after_create hooks.
type CreateCompanyFunc = func(ctx context.Context, input CompanyWrite, ownerUserID int64) (Company, error)

// UpdateCompanyFunc updates an existing company by ID.
type UpdateCompanyFunc = func(ctx context.Context, companyID int64, input CompanyWrite) (Company, error)

// DeleteCompanyFunc deletes a company by ID.
type DeleteCompanyFunc = func(ctx context.Context, companyID int64) error

// GetCompanyFunc loads a company visible to the current user in ctx.
type GetCompanyFunc = func(ctx context.Context, companyID int64) (Company, error)

// SearchCompaniesFunc searches companies visible to the current user in ctx.
type SearchCompaniesFunc = func(ctx context.Context, query string, limit int) ([]Company, error)

// SetActiveCompanyFunc sets the active company preference for userID (nil = no company).
type SetActiveCompanyFunc = func(ctx context.Context, userID int64, companyID *int64) error

// ActiveCompanyForUserFunc returns the active company ID for userID, if any.
type ActiveCompanyForUserFunc = func(ctx context.Context, userID int64) (*int64, error)

// CompanyDisplayLabelFunc returns the company's display name for id.
type CompanyDisplayLabelFunc = func(ctx context.Context, id int64) (string, error)

// UserOwnsCompanyFunc reports whether userID owns companyID.
type UserOwnsCompanyFunc = func(ctx context.Context, companyID, userID int64) (bool, error)

// FormattedAddressForTypstFunc formats a Company's address for Typst invoice templates.
type FormattedAddressForTypstFunc = func(c Company) string

func installServices(app *core.App) {
	app.SetItem(createCompanyService(app), busNamespace, "services", "create_company")
	app.SetItem(updateCompanyService(app), busNamespace, "services", "update_company")
	app.SetItem(deleteCompanyService(app), busNamespace, "services", "delete_company")
	app.SetItem(getCompanyService(app), busNamespace, "services", "get_company")
	app.SetItem(searchCompaniesService(app), busNamespace, "services", "search_companies")
	app.SetItem(setActiveCompanyService(app), busNamespace, "services", "set_active_company")
	app.SetItem(activeCompanyForUserService(app), busNamespace, "services", "active_company_for_user")
	app.SetItem(companyDisplayLabelService(app), busNamespace, "services", "company_display_label")
	app.SetItem(userOwnsCompanyService(app), busNamespace, "services", "user_owns_company")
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
	return func(ctx context.Context, input CompanyWrite, ownerUserID int64) (Company, error) {
		if _, err := requireCompanyName(input.Name); err != nil {
			return Company{}, err
		}
		if ownerUserID <= 0 {
			return Company{}, ValidationError{Message: "create_company requires a signed-in user"}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return Company{}, err
		}
		c, err := createCompany(ctx, pool, input, ownerUserID)
		if err != nil {
			return Company{}, err
		}
		if err := runAfterCreate(app, ctx, c.ID, ownerUserID); err != nil {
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
		actor, _ := actorFromBus(app, ctx)
		c, ok, err := findCompanyScoped(ctx, pool, actor, companyID)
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
		actor, _ := actorFromBus(app, ctx)
		return searchCompanies(ctx, pool, actor, query, limit)
	}
}

func setActiveCompanyService(app *core.App) SetActiveCompanyFunc {
	return func(ctx context.Context, userID int64, companyID *int64) error {
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return setActiveCompany(ctx, pool, userID, companyID)
	}
}

func activeCompanyForUserService(app *core.App) ActiveCompanyForUserFunc {
	return func(ctx context.Context, userID int64) (*int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return activeCompanyForUser(ctx, pool, userID)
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

func userOwnsCompanyService(app *core.App) UserOwnsCompanyFunc {
	return func(ctx context.Context, companyID, userID int64) (bool, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return false, err
		}
		return userOwnsCompany(ctx, pool, companyID, userID)
	}
}

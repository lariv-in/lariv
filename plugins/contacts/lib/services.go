package lib

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// CreateContactFunc creates a contact after validating name and optional company_id.
type CreateContactFunc = func(ctx context.Context, input ContactWrite) (Contact, error)

// UpdateContactFunc updates an existing contact by ID.
type UpdateContactFunc = func(ctx context.Context, contactID int64, input ContactWrite) (Contact, error)

// DeleteContactFunc deletes a contact by ID.
type DeleteContactFunc = func(ctx context.Context, contactID int64) error

// GetContactFunc loads a contact by ID.
type GetContactFunc = func(ctx context.Context, contactID int64) (Contact, error)

// SearchContactsFunc searches contacts by name, email, or phone.
type SearchContactsFunc = func(ctx context.Context, query string, limit int) ([]Contact, error)

func installServices(app *core.App) {
	app.SetItem(createContactService(app), busNamespace, "services", "create_contact")
	app.SetItem(updateContactService(app), busNamespace, "services", "update_contact")
	app.SetItem(deleteContactService(app), busNamespace, "services", "delete_contact")
	app.SetItem(getContactService(app), busNamespace, "services", "get_contact")
	app.SetItem(searchContactsService(app), busNamespace, "services", "search_contacts")
}

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

func createContactService(app *core.App) CreateContactFunc {
	return func(ctx context.Context, input ContactWrite) (Contact, error) {
		if _, err := requireContactName(input.Name); err != nil {
			return Contact{}, err
		}
		if err := verifyCompanyExists(app, ctx, input.CompanyID); err != nil {
			return Contact{}, err
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return Contact{}, err
		}
		return createContact(ctx, pool, input)
	}
}

func updateContactService(app *core.App) UpdateContactFunc {
	return func(ctx context.Context, contactID int64, input ContactWrite) (Contact, error) {
		if contactID <= 0 {
			return Contact{}, ValidationError{Message: "update_contact requires a positive contact id"}
		}
		if _, err := requireContactName(input.Name); err != nil {
			return Contact{}, err
		}
		if err := verifyCompanyExists(app, ctx, input.CompanyID); err != nil {
			return Contact{}, err
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return Contact{}, err
		}
		return updateContact(ctx, pool, contactID, input)
	}
}

func deleteContactService(app *core.App) DeleteContactFunc {
	return func(ctx context.Context, contactID int64) error {
		if contactID <= 0 {
			return ValidationError{Message: "delete_contact requires a positive contact id"}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteContact(ctx, pool, contactID)
	}
}

func getContactService(app *core.App) GetContactFunc {
	return func(ctx context.Context, contactID int64) (Contact, error) {
		if contactID <= 0 {
			return Contact{}, ValidationError{Message: "get_contact requires a positive contact id"}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return Contact{}, err
		}
		c, found, err := findContact(ctx, pool, contactID)
		if err != nil {
			return Contact{}, err
		}
		if !found {
			return Contact{}, NotFoundError{Message: fmt.Sprintf("contact %d not found", contactID)}
		}
		return c, nil
	}
}

func searchContactsService(app *core.App) SearchContactsFunc {
	return func(ctx context.Context, query string, limit int) ([]Contact, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return searchContacts(ctx, pool, query, limit)
	}
}

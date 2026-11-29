package lib

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// CreateBankAccountFunc creates a bank account after validating required fields.
type CreateBankAccountFunc = func(ctx context.Context, input BankAccountWrite) (BankAccount, error)

// UpdateBankAccountFunc updates an existing bank account by ID.
type UpdateBankAccountFunc = func(ctx context.Context, accountID int64, input BankAccountWrite) (BankAccount, error)

// DeleteBankAccountFunc deletes a bank account by ID.
type DeleteBankAccountFunc = func(ctx context.Context, accountID int64) error

// GetBankAccountFunc loads a bank account by ID.
type GetBankAccountFunc = func(ctx context.Context, accountID int64) (BankAccount, error)

// ListBankAccountsFunc searches and paginates bank accounts.
type ListBankAccountsFunc = func(ctx context.Context, query, sort string, page, pageSize int) ([]BankAccount, int64, error)

func installServices(app *core.App) {
	app.SetItem(createBankAccountService(app), busNamespace, "services", "create_bank_account")
	app.SetItem(updateBankAccountService(app), busNamespace, "services", "update_bank_account")
	app.SetItem(deleteBankAccountService(app), busNamespace, "services", "delete_bank_account")
	app.SetItem(getBankAccountService(app), busNamespace, "services", "get_bank_account")
	app.SetItem(listBankAccountsService(app), busNamespace, "services", "list_bank_accounts")
}

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

func createBankAccountService(app *core.App) CreateBankAccountFunc {
	return func(ctx context.Context, input BankAccountWrite) (BankAccount, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return BankAccount{}, err
		}
		return createBankAccount(ctx, pool, input)
	}
}

func updateBankAccountService(app *core.App) UpdateBankAccountFunc {
	return func(ctx context.Context, accountID int64, input BankAccountWrite) (BankAccount, error) {
		if accountID <= 0 {
			return BankAccount{}, ValidationError{Message: "update_bank_account requires a positive account id"}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return BankAccount{}, err
		}
		return updateBankAccount(ctx, pool, accountID, input)
	}
}

func deleteBankAccountService(app *core.App) DeleteBankAccountFunc {
	return func(ctx context.Context, accountID int64) error {
		if accountID <= 0 {
			return ValidationError{Message: "delete_bank_account requires a positive account id"}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteBankAccount(ctx, pool, accountID)
	}
}

func getBankAccountService(app *core.App) GetBankAccountFunc {
	return func(ctx context.Context, accountID int64) (BankAccount, error) {
		if accountID <= 0 {
			return BankAccount{}, ValidationError{Message: "get_bank_account requires a positive account id"}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return BankAccount{}, err
		}
		a, found, err := findBankAccount(ctx, pool, accountID)
		if err != nil {
			return BankAccount{}, err
		}
		if !found {
			return BankAccount{}, NotFoundError{Message: fmt.Sprintf("bank account %d not found", accountID)}
		}
		return a, nil
	}
}

func listBankAccountsService(app *core.App) ListBankAccountsFunc {
	return func(ctx context.Context, query, sort string, page, pageSize int) ([]BankAccount, int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, 0, err
		}
		model, err := BankAccountModel(app)
		if err != nil {
			return nil, 0, err
		}
		return listBankAccounts(ctx, pool, model, query, sort, page, pageSize, nil)
	}
}

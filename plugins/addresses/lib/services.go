package lib

import (
	"context"
	"errors"
	"fmt"
	"io"

	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// CreateAddressFunc creates an address after validating required fields and pin code.
type CreateAddressFunc = func(ctx context.Context, input AddressWrite) (Address, error)

// UpdateAddressFunc updates an existing address by ID.
type UpdateAddressFunc = func(ctx context.Context, addressID int64, input AddressWrite) (Address, error)

// DeleteAddressFunc deletes an address by ID.
type DeleteAddressFunc = func(ctx context.Context, addressID int64) error

// GetAddressFunc loads an address by ID.
type GetAddressFunc = func(ctx context.Context, addressID int64) (Address, error)

// ListAddressesFunc searches and paginates addresses.
type ListAddressesFunc = func(ctx context.Context, query, sort string, page, pageSize int) ([]Address, int64, error)

// GetPinCodeFunc loads a pin code entry by its postal code.
type GetPinCodeFunc = func(ctx context.Context, pinCode string) (PinCode, error)

// ListPinCodesFunc searches and paginates pin code entries.
type ListPinCodesFunc = func(ctx context.Context, query, sort string, page, pageSize int) ([]PinCode, int64, error)

// ImportPinCodesFunc imports unique pin codes from a CSV reader.
type ImportPinCodesFunc = func(ctx context.Context, r io.Reader) (PinCodeImportResult, error)

func installServices(app *core.App) {
	app.SetItem(createAddressService(app), busNamespace, "services", "create_address")
	app.SetItem(updateAddressService(app), busNamespace, "services", "update_address")
	app.SetItem(deleteAddressService(app), busNamespace, "services", "delete_address")
	app.SetItem(getAddressService(app), busNamespace, "services", "get_address")
	app.SetItem(listAddressesService(app), busNamespace, "services", "list_addresses")
	app.SetItem(getPinCodeService(app), busNamespace, "services", "get_pin_code")
	app.SetItem(listPinCodesService(app), busNamespace, "services", "list_pin_codes")
	app.SetItem(importPinCodesService(app), busNamespace, "services", "import_pin_codes")
}

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

func createAddressService(app *core.App) CreateAddressFunc {
	return func(ctx context.Context, input AddressWrite) (Address, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return Address{}, err
		}
		return createAddress(ctx, pool, input)
	}
}

func updateAddressService(app *core.App) UpdateAddressFunc {
	return func(ctx context.Context, addressID int64, input AddressWrite) (Address, error) {
		if addressID <= 0 {
			return Address{}, ValidationError{Message: "update_address requires a positive address id"}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return Address{}, err
		}
		return updateAddress(ctx, pool, addressID, input)
	}
}

func deleteAddressService(app *core.App) DeleteAddressFunc {
	return func(ctx context.Context, addressID int64) error {
		if addressID <= 0 {
			return ValidationError{Message: "delete_address requires a positive address id"}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return err
		}
		return deleteAddress(ctx, pool, addressID)
	}
}

func getAddressService(app *core.App) GetAddressFunc {
	return func(ctx context.Context, addressID int64) (Address, error) {
		if addressID <= 0 {
			return Address{}, ValidationError{Message: "get_address requires a positive address id"}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return Address{}, err
		}
		a, found, err := findAddress(ctx, pool, addressID)
		if err != nil {
			return Address{}, err
		}
		if !found {
			return Address{}, NotFoundError{Message: fmt.Sprintf("address %d not found", addressID)}
		}
		return a, nil
	}
}

func listAddressesService(app *core.App) ListAddressesFunc {
	return func(ctx context.Context, query, sort string, page, pageSize int) ([]Address, int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, 0, err
		}
		model, err := AddressModel(app)
		if err != nil {
			return nil, 0, err
		}
		return listAddresses(ctx, pool, model, query, sort, page, pageSize, nil)
	}
}

func getPinCodeService(app *core.App) GetPinCodeFunc {
	return func(ctx context.Context, pinCode string) (PinCode, error) {
		pin := strings.TrimSpace(pinCode)
		if pin == "" {
			return PinCode{}, ValidationError{Message: "get_pin_code requires a pincode"}
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return PinCode{}, err
		}
		p, found, err := findPinCode(ctx, pool, pin)
		if err != nil {
			return PinCode{}, err
		}
		if !found {
			return PinCode{}, NotFoundError{Message: fmt.Sprintf("pin code %s not found", pin)}
		}
		return p, nil
	}
}

func listPinCodesService(app *core.App) ListPinCodesFunc {
	return func(ctx context.Context, query, sort string, page, pageSize int) ([]PinCode, int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, 0, err
		}
		model, err := PinCodeModel(app)
		if err != nil {
			return nil, 0, err
		}
		return listPinCodes(ctx, pool, model, query, sort, page, pageSize)
	}
}

func importPinCodesService(app *core.App) ImportPinCodesFunc {
	return func(ctx context.Context, r io.Reader) (PinCodeImportResult, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return PinCodeImportResult{}, err
		}
		return importPinCodesCSV(ctx, pool, r)
	}
}

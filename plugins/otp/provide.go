package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/otp/lib"
)

// ProvideOTPPhase seeds the OTP namespace on the bus with its in-memory code cache.
type ProvideOTPPhase struct{}

func (ProvideOTPPhase) Begin(app *core.App) error {
	lib.SeedBus(app)
	return nil
}

func (ProvideOTPPhase) End(app *core.App) error {
	delete(*app, "otp")
	return nil
}

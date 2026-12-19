package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvideOTPPhase seeds the OTP namespace on the bus with its in-memory code cache.
type ProvideOTPPhase struct{}

// Begin seeds otp.cache with a fresh MemoryCache.
func (ProvideOTPPhase) Begin(app *core.App) error {
	SeedBus(app)
	return nil
}

// End removes the otp namespace from app.
func (ProvideOTPPhase) End(app *core.App) error {
	delete(*app, "otp")
	return nil
}

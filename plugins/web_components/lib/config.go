package lib

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/nyaruka/phonenumbers"
)

// Config holds the [web_components] section from config.toml.
type Config struct {
	DefaultCountry string `toml:"defaultCountry"`
}

type RegisterConfigPhase struct{}

func (RegisterConfigPhase) Begin(app *core.App) error {
	app.SetItem(&Config{}, "config", "web_components")
	return nil
}

func (RegisterConfigPhase) End(app *core.App) error {
	return nil
}

type ValidateConfigPhase struct{}

func (ValidateConfigPhase) Begin(app *core.App) error {
	cfg, ok := app.GetItem[*Config]("config", "web_components")
	if !ok || cfg == nil {
		return errors.New("web_components config not set")
	}
	country := strings.ToUpper(strings.TrimSpace(cfg.DefaultCountry))
	if country == "" {
		return errors.New("[web_components].defaultCountry is required")
	}
	if phonenumbers.GetCountryCodeForRegion(country) == 0 {
		return fmt.Errorf("invalid [web_components].defaultCountry %q: must be a valid ISO 3166-1 alpha-2 country code", country)
	}
	cfg.DefaultCountry = country
	return nil
}

func (ValidateConfigPhase) End(app *core.App) error {
	return nil
}

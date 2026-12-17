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

// Validate normalizes and validates the [web_components] configuration.
func (c *Config) Validate() error {
	if c == nil {
		return errors.New("web_components config not set")
	}
	country := strings.ToUpper(strings.TrimSpace(c.DefaultCountry))
	if country == "" {
		return errors.New("[web_components].defaultCountry is required")
	}
	if phonenumbers.GetCountryCodeForRegion(country) == 0 {
		return fmt.Errorf("invalid [web_components].defaultCountry %q: must be a valid ISO 3166-1 alpha-2 country code", country)
	}
	c.DefaultCountry = country
	return nil
}

type RegisterConfigPhase struct{}

func (RegisterConfigPhase) Begin(app *core.App) error {
	app.SetItem(&Config{}, "config", "web_components")
	return nil
}

func (RegisterConfigPhase) End(app *core.App) error {
	return nil
}

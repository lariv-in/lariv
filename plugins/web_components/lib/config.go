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
	// DefaultCountry is the required ISO 3166-1 alpha-2 region code (for example
	// "IN" or "US") used by phone input components. Validate uppercases and trims it.
	DefaultCountry string `toml:"defaultCountry"`

	// Base theme colors in any valid CSS color format (e.g. oklab(), #hex,
	// rgb(), hsl(), oklch(), or named CSS colors). Light mode interpolates
	// lightColor -> accentColor; dark mode interpolates darkColor -> accentColor.
	LightColor  string `toml:"lightColor"`
	DarkColor   string `toml:"darkColor"`
	AccentColor string `toml:"accentColor"`

	// Percentage of the OKLab difference moved per whole-number priority step.
	LightPriorityIncrement float64 `toml:"lightPriorityIncrement"`
	DarkPriorityIncrement  float64 `toml:"darkPriorityIncrement"`

	// Nested semantic scales ([web_components.danger], [web_components.success],
	// [web_components.selection]). Omitted increments fall back to the top-level values.
	Danger    ColorScaleConfig `toml:"danger"`
	Success   ColorScaleConfig `toml:"success"`
	Selection ColorScaleConfig `toml:"selection"`

	// Optional surface texture configuration ([web_components.texture]).
	Texture TextureConfig `toml:"texture"`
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

	base := ColorScaleConfig{
		LightColor:             c.LightColor,
		DarkColor:              c.DarkColor,
		AccentColor:            c.AccentColor,
		LightPriorityIncrement: c.LightPriorityIncrement,
		DarkPriorityIncrement:  c.DarkPriorityIncrement,
	}
	if err := normalizeScale("[web_components]", &base, DefaultLightColor, DefaultDarkColor, DefaultAccentColor, DefaultPriorityIncrement, DefaultPriorityIncrement); err != nil {
		return err
	}
	c.LightColor = base.LightColor
	c.DarkColor = base.DarkColor
	c.AccentColor = base.AccentColor
	c.LightPriorityIncrement = base.LightPriorityIncrement
	c.DarkPriorityIncrement = base.DarkPriorityIncrement

	if err := normalizeScale("[web_components.danger]", &c.Danger, DefaultDangerLightColor, DefaultDangerDarkColor, DefaultDangerAccentColor, c.LightPriorityIncrement, c.DarkPriorityIncrement); err != nil {
		return err
	}
	if err := normalizeScale("[web_components.success]", &c.Success, DefaultSuccessLightColor, DefaultSuccessDarkColor, DefaultSuccessAccentColor, c.LightPriorityIncrement, c.DarkPriorityIncrement); err != nil {
		return err
	}
	if err := normalizeScale("[web_components.selection]", &c.Selection, DefaultSelectionLightColor, DefaultSelectionDarkColor, DefaultSelectionAccentColor, c.LightPriorityIncrement, c.DarkPriorityIncrement); err != nil {
		return err
	}
	if err := c.Texture.normalize(); err != nil {
		return err
	}
	return nil
}

// RegisterConfigPhase installs an empty *Config at ("config", "web_components")
// for lariv.config to decode into.
type RegisterConfigPhase struct{}

// Begin stores a zero-valued *Config at ("config", "web_components") on app.
func (RegisterConfigPhase) Begin(app *core.App) error {
	app.SetItem(&Config{}, "config", "web_components")
	return nil
}

// End is a no-op.
func (RegisterConfigPhase) End(app *core.App) error {
	return nil
}

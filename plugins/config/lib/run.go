package lib

import (
	"errors"
	"fmt"

	"github.com/lariv-in/lariv/core"

	"github.com/BurntSushi/toml"
)

// Validator is optionally implemented by registered config structs to validate
// their fields immediately after decoding.
type Validator interface {
	Validate() error
}

type ParseConfigPhase struct{}

// TODO: Make this more robust so that undefined keys are caught
func (ParseConfigPhase) Begin(app *core.App) error {
	var configParsed map[string]toml.Primitive
	meta, err := toml.DecodeFile("config.toml", &configParsed)
	if err != nil {
		return err
	}
	appConfigs, ok := app.GetItem[*map[string]any]("config")

	if !ok {
		return errors.New("The config plugin is somehow not installed")
	}

	for configKey, configPtr := range *appConfigs {
		err = meta.PrimitiveDecode(configParsed[configKey], configPtr)
		if err != nil {
			return errors.Join(fmt.Errorf("Failure while parsing config for plugin %s", configKey), err)
		}
		if v, ok := configPtr.(Validator); ok {
			if err := v.Validate(); err != nil {
				return errors.Join(fmt.Errorf("Failure while validating config for plugin %s", configKey), err)
			}
		}
	}

	return nil
}

func (ParseConfigPhase) End(app *core.App) error {
	return nil
}

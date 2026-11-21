package main

import (
	"log"

	"github.com/lariv-in/lariv/core"

	"github.com/BurntSushi/toml"
)

type ParseConfig struct{}

// TODO: Make this more robust so that undefined keys are caught
func (ParseConfig) Begin(app *core.App) error {
	meta, err := toml.DecodeFile("config.toml", (*app)["config"])
	if err != nil {
		return err
	}
	log.Println(meta.Keys())
	for _, undecoded := range meta.Undecoded() {
		log.Printf("Warning: stray undecoded key in config: %s", undecoded)
	}
	return nil
}

func (ParseConfig) End(app *core.App) error {
	return nil
}

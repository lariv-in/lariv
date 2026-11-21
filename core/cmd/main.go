package main

import (
	"log"
	"os"
	"path"
	"plugin"

	"github.com/lariv-in/lariv/core"
)

const (
	PLUGIN_DIR        = "plugins/"
	PLUGIN_ENTRYPOINT = "GetPlugin"
)

func main() {
	pluginDirEntries, err := os.ReadDir(PLUGIN_DIR)
	if err != nil {
		log.Panic(err)
	}
	plugins := make([]core.Plugin, 0, len(pluginDirEntries))
	for _, pluginDirEntry := range pluginDirEntries {
		if pluginDirEntry.IsDir() {
			log.Panic("Expected there to be no directories in the plugins directory")
		}
		pluginLibrary, err := plugin.Open(path.Join(PLUGIN_DIR, pluginDirEntry.Name()))
		if err != nil {
			log.Panic(err)
		}
		GetPluginSymbol, err := pluginLibrary.Lookup("GetPlugin")
		if err != nil {
			log.Panic(err)
		}
		GetPlugin, ok := GetPluginSymbol.(func() core.Plugin)
		if !ok {
			log.Panicf("GetPlugin function's signature doesn't match func() core.Plugin for the plugin named: %s", pluginDirEntry.Name())
		}
		plugins = append(plugins, GetPlugin())
	}

	for _, loadedPlugin := range plugins {
		log.Printf("Loaded plugin: %s\n", loadedPlugin.Name)
	}

	err = core.Run(plugins...)
	if err != nil {
		log.Panic(err)
	}
}

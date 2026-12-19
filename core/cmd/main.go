// Command main is the dynamic plugin host for Lariv.
//
// It loads every file in PLUGIN_DIR ("plugins/") via Go's plugin package,
// looks up the exported GetPlugin symbol with signature func() core.Plugin,
// and passes the collected plugins to core.Run. Subdirectories inside
// PLUGIN_DIR cause a panic.
//
// Any entry whose filename contains "html_template" is opened first because
// plugin package init functions run during plugin.Open, before dependency
// resolution (see htmlTemplateFirst).
package main

import (
	"log"
	"os"
	"path"
	"plugin"
	"strings"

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
	pluginDirEntries = htmlTemplateFirst(pluginDirEntries)
	plugins := make([]core.Plugin, 0, len(pluginDirEntries))
	for _, pluginDirEntry := range pluginDirEntries {
		if pluginDirEntry.IsDir() {
			log.Panic("Expected there to be no directories in the plugins directory")
		}
		pluginLibrary, err := plugin.Open(path.Join(PLUGIN_DIR, pluginDirEntry.Name()))
		if err != nil {
			log.Panic(err)
		}
		GetPluginSymbol, err := pluginLibrary.Lookup(PLUGIN_ENTRYPOINT)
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

// htmlTemplateFirst loads lariv.html_template before every other plugin.
// Plugin inits run at Open, before dependency resolution, and net/rpc.init
// parses an html/template. That parser only works if this plugin populated
// the shared keyword map first.
func htmlTemplateFirst(entries []os.DirEntry) []os.DirEntry {
	first := make([]os.DirEntry, 0, 1)
	rest := make([]os.DirEntry, 0, len(entries))
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "html_template") {
			first = append(first, entry)
			continue
		}
		rest = append(rest, entry)
	}
	return append(first, rest...)
}

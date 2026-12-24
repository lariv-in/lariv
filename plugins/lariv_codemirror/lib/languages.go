package lib

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed languages/*
var languageFS embed.FS

// DefaultLanguages returns the language modules embedded under languages/, keyed by name. The
// name is the file name without .js, so html.js is the "html" language.
func DefaultLanguages() (map[string]string, error) {
	languages := map[string]string{}
	err := fs.WalkDir(languageFS, "languages", func(filePath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || (!strings.HasSuffix(filePath, ".js") && !strings.HasSuffix(filePath, ".js.br")) {
			return nil
		}
		data, err := webcomponents.ReadAsset(languageFS, filePath)
		if err != nil {
			return fmt.Errorf("read %s: %w", filePath, err)
		}
		name := strings.TrimSuffix(strings.TrimSuffix(path.Base(filePath), ".br"), ".js")
		languages[name] = string(data)
		return nil
	})
	return languages, err
}

// SeedDefaultLanguages writes the default languages to the language provider.
func SeedDefaultLanguages(app *core.App) error {
	languages, err := DefaultLanguages()
	if err != nil {
		return err
	}
	for name, source := range languages {
		app.SetItem(source, BusNamespace, LanguagesKey, name)
	}
	return nil
}

// RegisterLanguages serves every language on the provider and repins component versions. Each
// language imports the editor module, so its URL must change whenever that module changes.
// RepinVersions covers that, because the editor module is already in the registry.
func RegisterLanguages(app *core.App) error {
	languages, ok := app.GetItem[*map[string]any](BusNamespace, LanguagesKey)
	if !ok {
		return errors.New("codemirror.languages not found in the app bus; is lariv.codemirror installed?")
	}
	names := make([]string, 0, len(*languages))
	for name := range *languages {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		source, ok := (*languages)[name].(string)
		if !ok {
			return fmt.Errorf("codemirror language %q must be a module source string", name)
		}
		if err := RegisterCodeLanguage(app, name, source); err != nil {
			return err
		}
	}
	return webcomponents.RepinVersions(app)
}

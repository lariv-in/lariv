package lib

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/lariv-in/lariv/core"
)

//go:embed js/*
var jsFS embed.FS

// RegisterEmbedded registers every JavaScript module under js/ on the app bus.
// The tag is the filename without the .js suffix (e.g. lariv-input-text.js -> lariv-input-text).
func RegisterEmbedded(app *core.App) error {
	if err := registerEmbeddedFiles(app); err != nil {
		return err
	}
	reg, err := FromApp(app)
	if err != nil {
		return err
	}
	pinVersions(reg)
	return nil
}

func registerEmbeddedFiles(app *core.App) error {
	return fs.WalkDir(jsFS, "js", func(filePath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(filePath, ".js") {
			return nil
		}
		data, err := jsFS.ReadFile(filePath)
		if err != nil {
			return fmt.Errorf("read %s: %w", filePath, err)
		}
		base := path.Base(filePath)
		tag := strings.TrimSuffix(base, ".js")
		if err := Register(app, Component{Tag: tag, Source: string(data)}); err != nil {
			return fmt.Errorf("register %s: %w", tag, err)
		}
		return nil
	})
}

// RepinVersions recomputes every component's version. Call it after components are
// registered outside RegisterEmbedded, such as by a plugin in its Register phase. A
// version covers the modules a component imports, so a dependency change must change the
// URL of every component that imports it.
func RepinVersions(app *core.App) error {
	reg, err := FromApp(app)
	if err != nil {
		return err
	}
	pinVersions(reg)
	return nil
}

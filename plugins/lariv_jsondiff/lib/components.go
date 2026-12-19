package lib

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// Tag is the custom element registered by this plugin.
const Tag = "lariv-json-diff"

//go:embed js/*
var jsFS embed.FS

// RegisterComponents walks the embedded js/ directory and registers each *.js
// file in the web_components registry using its filename stem as the element tag.
// It must run after web_components has created the registry.
func RegisterComponents(app *core.App) error {
	return fs.WalkDir(jsFS, "js", func(filePath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(filePath, ".js") {
			return nil
		}
		data, err := jsFS.ReadFile(filePath)
		if err != nil {
			return fmt.Errorf("read %s: %w", filePath, err)
		}
		tag := strings.TrimSuffix(path.Base(filePath), ".js")
		if err := webcomponents.Register(app, webcomponents.Component{Tag: tag, Source: string(data)}); err != nil {
			return fmt.Errorf("register %s: %w", tag, err)
		}
		return nil
	})
}

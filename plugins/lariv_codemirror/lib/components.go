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

//go:embed js/*
var jsFS embed.FS

// RegisterComponents adds the editor elements to the web_components registry. The tag is the
// file name without .js. It must run in a Provide phase, after web_components has created the
// registry.
func RegisterComponents(app *core.App) error {
	return fs.WalkDir(jsFS, "js", func(filePath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || (!strings.HasSuffix(filePath, ".js") && !strings.HasSuffix(filePath, ".js.br")) {
			return nil
		}
		data, err := webcomponents.ReadAsset(jsFS, filePath)
		if err != nil {
			return fmt.Errorf("read %s: %w", filePath, err)
		}
		tag := strings.TrimSuffix(strings.TrimSuffix(path.Base(filePath), ".br"), ".js")
		if err := webcomponents.Register(app, webcomponents.Component{Tag: tag, Source: string(data)}); err != nil {
			return fmt.Errorf("register %s: %w", tag, err)
		}
		return nil
	})
}

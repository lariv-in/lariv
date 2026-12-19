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

// RegisterComponents registers plugin-owned custom elements from embedded js/*.js files
// (currently lariv-llm-chat-toggle), deriving each tag name from the filename stem.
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

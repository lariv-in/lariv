package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	documents "github.com/lariv-in/lariv/plugins/documents/lib"
	lua "github.com/yuin/gopher-lua"
)

const (
	pluginKey = "lariv.documents_filesystem"

	fsTooltipDoc = "Filesystem (fs, read-only, permission-checked):\n" +
		"• fs.read(path_or_id) -> string\n" +
		"• fs.list(path_or_id?) -> [{ id, name, path, is_dir, size }]\n" +
		"• fs.stat(path_or_id) -> { id, name, path, is_dir, size }\n" +
		"• fs.exists(path_or_id) -> bool\n" +
		"• require(module) -> value (loads .lua files from filesystem)\n" +
		"• Templates: {{ template \"/path/or/id\" . }} loads VNode files in Markdown/HTML templates"
)

// Install registers the read-only fs Lua environment patch, text and HTML
// template patches, and Lua tooltip patch on lariv.documents.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if err := documents.RegisterLuaEnvPatch(app, pluginKey, func(ctx context.Context, a *core.App, l *lua.LState) error {
		installLuaFS(ctx, a, l)
		return nil
	}); err != nil {
		return err
	}
	if err := documents.RegisterTextTemplatePatch(app, pluginKey, patchTextTemplate); err != nil {
		return err
	}
	if err := documents.RegisterHTMLTemplatePatch(app, pluginKey, patchHTMLTemplate); err != nil {
		return err
	}
	return documents.RegisterLuaTooltipPatch(app, pluginKey, func(_ context.Context, _ *core.App, current string) string {
		if current == "" {
			return fsTooltipDoc
		}
		return current + "\n\n" + fsTooltipDoc
	})
}

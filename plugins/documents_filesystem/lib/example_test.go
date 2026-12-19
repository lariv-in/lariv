package lib_test

import (
	"context"
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	documents "github.com/lariv-in/lariv/plugins/documents/lib"
	docsfs "github.com/lariv-in/lariv/plugins/documents_filesystem/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = (documents.ProvidePhase{}).Begin(app)
	_ = docsfs.Install(app)

	out, err := documents.RenderDocumentHTML(context.Background(), app, documents.Document{
		LuaScript: `return {
			has_fs = type(fs) == "table",
			has_require = type(require) == "function",
		}`,
		Content: `{{define "badge"}}fs={{.has_fs}} require={{.has_require}}{{end}}{{template "badge" .}}`,
	}, `{{.Content}}`)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	tooltip := documents.BuildLuaTooltip(context.Background(), app)
	fmt.Println("rendered:", strings.TrimSpace(out))
	fmt.Println("tooltip:", strings.Contains(tooltip, "fs.read(path_or_id)"))
	// Output:
	// rendered: <p>fs=true require=true</p>
	// tooltip: true
}

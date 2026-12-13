package lib

import (
	"context"
	"html"
	"io"
	"strings"

	"github.com/a-h/templ"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// Slot renders registered head nodes, the route template and component version data blocks,
// and the lariv-runtime module script tag inside <head> when ctx carries *core.App.
func Slot() templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		app, ok := httplib.AppFromContext(ctx)
		if !ok || app == nil {
			return nil
		}

		headNodes, err := RenderHeadNodes(app, ctx)
		if err != nil {
			return err
		}
		routes, err := routesScript(app)
		if err != nil {
			return err
		}
		versions, err := versionsScript(app)
		if err != nil {
			return err
		}
		cfgScript, err := configScript(app)
		if err != nil {
			return err
		}

		var b strings.Builder
		b.WriteString(headNodes)
		b.WriteString(routes)
		b.WriteString(versions)
		b.WriteString(cfgScript)

		if reg, err := FromApp(app); err == nil {
			if rt, ok := reg["lariv-runtime"]; ok {
				src, err := ScriptPath(app, rt)
				if err != nil {
					return err
				}
				b.WriteString(`<script type="module" src="`)
				b.WriteString(src)
				b.WriteByte('"')
				if nonce := templ.GetNonce(ctx); nonce != "" {
					b.WriteString(` nonce="`)
					b.WriteString(html.EscapeString(nonce))
					b.WriteByte('"')
				}
				b.WriteString(`></script>`)
			}
		}

		_, err = io.WriteString(w, b.String())
		return err
	})
}

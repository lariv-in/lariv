package lib

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/pwa/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const (
	fragHead          = "lariv.pwa.head"
	fragInstallButton = "lariv.pwa.install_button"
	headNodeKey       = "pwa.head"
	installButtonKey  = "pwa.install"
)

// installChrome registers the full-page <head> node (Order 10) and hidden topbar install button (Order 50).
func installChrome(app *core.App) error {
	if err := httplib.Register(app, fragHead, httplib.HTMLFragFunc(renderHeadFrag)); err != nil {
		return err
	}
	if err := webcomponents.AddHeadNode(app, webcomponents.HeadNode{
		Key:      headNodeKey,
		Order:    10,
		Fragment: fragHead,
	}); err != nil {
		return err
	}
	if err := httplib.Register(app, fragInstallButton, httplib.HTMLFragFunc(renderInstallButtonFrag)); err != nil {
		return err
	}
	return webcomponents.AddTopbarButton(app, webcomponents.TopbarButton{
		Key:      installButtonKey,
		Order:    50,
		Fragment: fragInstallButton,
	})
}

func renderInstallButtonFrag(app *core.App, _ context.Context) templ.Component {
	var scriptSrc string
	if reg, err := webcomponents.FromApp(app); err == nil {
		if comp, ok := reg[pwaInitTag]; ok {
			if src, err := webcomponents.ScriptPath(app, comp); err == nil {
				scriptSrc = src
			}
		}
	}
	return fragments.InstallButton(scriptSrc)
}

// renderHeadFrag emits viewport, PWA head tags, and the SW/install-prompt boot script.
// It propagates templ.GetNonce(ctx) when CSP nonces are active.
func renderHeadFrag(app *core.App, ctx context.Context) templ.Component {
	reqPath, ok := httplib.RequestPathFromContext(ctx)
	if !ok {
		reqPath = "/"
	}
	set := currentConfigSet(app)
	headHTML := PWAHeadHTML(app, reqPath)
	swURL := serviceWorkerBasePath(app)
	swScope := ResolveSWScope(set, reqPath)
	nonce := templ.GetNonce(ctx)

	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		var b strings.Builder
		b.WriteString(`<meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover">`)
		b.WriteString(headHTML)
		b.WriteString(`<script`)
		if nonce != "" {
			b.WriteString(` nonce="`)
			b.WriteString(html.EscapeString(nonce))
			b.WriteByte('"')
		}
		b.WriteByte('>')
		b.WriteString(buildInstallBootScript(swURL, swScope))
		b.WriteString(`</script>`)
		_, err := io.WriteString(w, b.String())
		return err
	})
}

// buildInstallBootScript emits an idempotent inline ES-module service worker registration
// and install-prompt listener. opts.scope is omitted for empty or "/" scopes.
func buildInstallBootScript(swURL, swScope string) string {
	swURLJSON, _ := json.Marshal(swURL)
	var scopeLine string
	if swScope != "" && swScope != "/" {
		scopeJSON, _ := json.Marshal(swScope)
		scopeLine = `opts.scope=` + string(scopeJSON) + `;`
	}
	return `(()=>{if(globalThis.__LARIV_PWA_BOOT__)return;globalThis.__LARIV_PWA_BOOT__=true;` +
		`window.addEventListener("beforeinstallprompt",(e)=>{e.preventDefault();globalThis.__LARIV_PWA_INSTALL_PROMPT__=e;document.dispatchEvent(new Event("lariv:pwa-prompt-change"));});` +
		`window.addEventListener("appinstalled",()=>{globalThis.__LARIV_PWA_INSTALL_PROMPT__=null;document.dispatchEvent(new Event("lariv:pwa-prompt-change"));});` +
		`if(navigator.serviceWorker){const opts={type:"module"};` + scopeLine +
		`navigator.serviceWorker.register(` + string(swURLJSON) + `,opts).catch(()=>{});}})();`
}

package lib

import (
	"context"
	"errors"
	"html"
	"io"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// FragLoginPrefill is the HTML fragment name registered by lariv.demo_common
// and attached to users.login_links to prefill login credentials from URL query
// parameters (?email=...&password=...).
const FragLoginPrefill = "lariv.demo_common.login_prefill"

const loginPrefillJS = `(()=>{const params=new URLSearchParams(window.location.search);const script=document.currentScript;const form=(script&&script.closest("lariv-form"))||document.querySelector("lariv-form");if(!form)return;for(const name of ["email","password"]){const val=params.get(name);if(!val)continue;const el=form.querySelector('[name="'+name+'"]');if(!el)continue;const upgraded=Boolean(window.customElements&&window.customElements.get(el.localName));const current=upgraded?el.value:(el.getAttribute("value")||"");if(current)continue;if(upgraded){el.value=val;}else{el.setAttribute("value",val);}}})();`

// Install registers shared demo HTML fragments and hooks into the app bus.
func Install(app *core.App) error {
	if err := installLoginPrefill(app); err != nil {
		return err
	}
	if err := installLoginQueryHead(app); err != nil {
		return err
	}
	installServeRouteWrapper(app)
	return nil
}

// installLoginPrefill registers FragLoginPrefill and attaches it to
// users.login_links so it renders inside the users login form.
func installLoginPrefill(app *core.App) error {
	links, ok := app.GetItem[*map[string]any]("users", "login_links")
	if !ok || links == nil {
		return errors.New("users login_links not found in the app bus; is lariv.users installed?")
	}
	if err := httplib.Register(app, FragLoginPrefill, httplib.HTMLFragFunc(renderLoginPrefill)); err != nil {
		return err
	}
	(*links)[FragLoginPrefill] = FragLoginPrefill
	return nil
}

// renderLoginPrefill emits an inline script that prefills empty email and
// password inputs in the enclosing <lariv-form> from window.location.search.
// It propagates templ.GetNonce(ctx) when CSP nonces are active.
func renderLoginPrefill(_ *core.App, ctx context.Context) templ.Component {
	return inlineScript(ctx, loginPrefillJS)
}

func inlineScript(ctx context.Context, js string) templ.Component {
	nonce := templ.GetNonce(ctx)
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		var b strings.Builder
		b.WriteString(`<script`)
		if nonce != "" {
			b.WriteString(` nonce="`)
			b.WriteString(html.EscapeString(nonce))
			b.WriteByte('"')
		}
		b.WriteByte('>')
		b.WriteString(js)
		b.WriteString(`</script>`)
		_, err := io.WriteString(w, b.String())
		return err
	})
}

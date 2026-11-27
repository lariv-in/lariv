package lib

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/otp/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type pageKey struct{}

// pageState is the per-request view state that the fragment renderers read from ctx.
// Values and Errors are keyed by form field name. Errors[""] is the form-level message.
type pageState struct {
	Title  string
	Main   string
	Values map[string]string
	Errors map[string]string
}

func withPage(ctx context.Context, state pageState) context.Context {
	return context.WithValue(ctx, pageKey{}, &state)
}

func pageFrom(ctx context.Context) pageState {
	state, _ := ctx.Value(pageKey{}).(*pageState)
	if state == nil {
		return pageState{}
	}
	return *state
}

func formFrom(ctx context.Context) fragments.Form {
	state := pageFrom(ctx)
	return fragments.Form{Values: state.Values, Errors: state.Errors}
}

func installFragments(app *core.App) error {
	items := []struct {
		name string
		frag httplib.HTMLFrag
	}{
		{fragments.FragCard, httplib.HTMLFragFunc(renderCard)},
		{fragments.FragDocument, httplib.HTMLFragFunc(renderDocument)},
		{fragments.FragNav, httplib.HTMLFragFunc(renderNav)},
		{fragments.FragSidebar, httplib.HTMLFragFunc(renderSidebar)},
		{fragments.FragForgot, httplib.HTMLFragFunc(renderForgot)},
		{fragments.FragPhoneRequest, httplib.HTMLFragFunc(renderPhoneRequest)},
		{fragments.FragEmailRequest, httplib.HTMLFragFunc(renderEmailRequest)},
		{fragments.FragVerify, httplib.HTMLFragFunc(renderVerify)},
		{fragments.FragPreferences, httplib.HTMLFragFunc(renderPreferences)},
		{fragments.FragLoginLink, httplib.HTMLFragFunc(renderLoginLink)},
		{fragments.FragForbidden, httplib.HTMLFragFunc(renderForbiddenFrag)},
	}
	for _, item := range items {
		if err := httplib.Register(app, item.name, item.frag); err != nil {
			return err
		}
	}
	return nil
}

// renderPage writes the fragment name for the request. Status 200 uses the shared
// html fragment handler; other statuses render the fragment directly.
func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, status int, name string, state pageState) {
	if name == fragments.FragDocument && httplib.IsNav(r) {
		name = fragments.FragNav
	}
	req := r.WithContext(httplib.ContextWithApp(withPage(r.Context(), state), app))
	if status == http.StatusOK {
		httplib.HTMLFragHandler(name).ServeHTTP(w, req)
		return
	}
	component, err := fragmentComponent(app, req.Context(), name)
	if err != nil {
		serverError(w, err)
		return
	}
	var buf bytes.Buffer
	if err := component.Render(req.Context(), &buf); err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// formError re-renders only the form fragment with status 422. lariv-form swaps it in place.
func formError(app *core.App, w http.ResponseWriter, r *http.Request, state pageState) {
	renderPage(app, w, r, http.StatusUnprocessableEntity, state.Main, state)
}

func fragmentComponent(app *core.App, ctx context.Context, name string) (templ.Component, error) {
	reg, err := httplib.FromApp(app)
	if err != nil {
		return nil, err
	}
	frag, ok := reg[name]
	if !ok || frag == nil {
		return nil, fmt.Errorf("html fragment %q is not registered", name)
	}
	component := frag.Render(app, ctx)
	if component == nil {
		return nil, fmt.Errorf("html fragment %q rendered a nil component", name)
	}
	return component, nil
}

func redirect(w http.ResponseWriter, location string) {
	w.Header().Set("Location", location)
	w.WriteHeader(http.StatusSeeOther)
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("otp: %v", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

// verifyHref builds the verify page URL for identifier.
func verifyHref(app *core.App, identifier string) (string, error) {
	href, err := routePath(app, nameVerifyGet)
	if err != nil {
		return "", err
	}
	query := url.Values{}
	query.Set("identifier", identifier)
	return href + "?" + query.Encode(), nil
}

func withComponents(app *core.App, c templ.Component) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, c)
}

func renderCard(app *core.App, ctx context.Context) templ.Component {
	state := pageFrom(ctx)
	return withComponents(app, fragments.CardPage(app, ctx, state.Title, state.Main))
}

func renderDocument(app *core.App, ctx context.Context) templ.Component {
	state := pageFrom(ctx)
	return withComponents(app, fragments.DocumentPage(app, ctx, state.Title, state.Main))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	state := pageFrom(ctx)
	return withComponents(app, fragments.NavPage(app, ctx, state.Title, state.Main))
}

// renderSidebar is the OTP sidebar, with the preferences page as its only menu.
func renderSidebar(app *core.App, _ context.Context) templ.Component {
	preferences, err := routePath(app, namePrefsGet)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.PreferencesSidebar(preferences)
}

func renderForgot(app *core.App, ctx context.Context) templ.Component {
	email, err := routePath(app, nameEmailGet)
	if err != nil {
		return fragments.Fail(err)
	}
	phone, err := routePath(app, namePhoneGet)
	if err != nil {
		return fragments.Fail(err)
	}
	login, err := usersLoginPath(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.ForgotPage(email, phone, login)
}

func renderPhoneRequest(app *core.App, ctx context.Context) templ.Component {
	action, err := routePath(app, namePhonePost)
	if err != nil {
		return fragments.Fail(err)
	}
	login, err := usersLoginPath(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.PhoneRequest(action, login, formFrom(ctx))
}

func renderEmailRequest(app *core.App, ctx context.Context) templ.Component {
	action, err := routePath(app, nameEmailPost)
	if err != nil {
		return fragments.Fail(err)
	}
	login, err := usersLoginPath(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.EmailRequest(action, login, formFrom(ctx))
}

func renderVerify(app *core.App, ctx context.Context) templ.Component {
	// The verify GET and POST share a path, so the form posts to the same href with the identifier query.
	action, err := verifyHref(app, pageFrom(ctx).Values["identifier"])
	if err != nil {
		return fragments.Fail(err)
	}
	login, err := usersLoginPath(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.VerifyForm(action, login, formFrom(ctx))
}

func renderPreferences(app *core.App, ctx context.Context) templ.Component {
	action, err := routePath(app, namePrefsPost)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.PreferencesForm(action, formFrom(ctx))
}

func renderLoginLink(app *core.App, _ context.Context) templ.Component {
	href, err := routePath(app, nameForgot)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.LoginLink(href)
}

func renderForbiddenFrag(_ *core.App, _ context.Context) templ.Component {
	return fragments.Forbidden("You do not have access to this page.")
}

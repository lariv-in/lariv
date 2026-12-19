package lib

import (
	"errors"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// routeOwner is the bus namespace under which otp mounts its routes. Other code resolves them with
// httplib.Path(app, routeOwner, name) and never sees the raw paths, which exist only in otpRoutes.
const routeOwner = "otp"

// Names of the otp routes on the bus.
const (
	nameForgot     = "forgot"
	namePhoneGet   = "phone_get"
	namePhonePost  = "phone_post"
	nameEmailGet   = "email_get"
	nameEmailPost  = "email_post"
	nameVerifyGet  = "verify_get"
	nameVerifyPost = "verify_post"
	namePrefsGet   = "preferences_get"
	namePrefsPost  = "preferences_post"
)

const (
	guardAuth         = "auth"
	guardOptionalAuth = "optional_auth"
)

type handlerFunc func(*core.App, http.ResponseWriter, *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
	// guard is a users guard key ("auth" or "optional_auth"), or empty for no guard.
	guard string
}

// otpRoutes is the only place the otp paths are written.
var otpRoutes = []routeSpec{
	{nameForgot, http.MethodGet, "/otp/forgot-password", forgotPage, ""},
	{namePhoneGet, http.MethodGet, "/otp/login/sms", phoneGet, guardOptionalAuth},
	{namePhonePost, http.MethodPost, "/otp/login/sms", phonePost, guardOptionalAuth},
	{nameEmailGet, http.MethodGet, "/otp/login/email", emailGet, guardOptionalAuth},
	{nameEmailPost, http.MethodPost, "/otp/login/email", emailPost, guardOptionalAuth},
	{nameVerifyGet, http.MethodGet, "/otp/verify", verifyGet, ""},
	{nameVerifyPost, http.MethodPost, "/otp/verify", verifyPost, ""},
	{namePrefsGet, http.MethodGet, "/otp/preferences", preferencesGet, guardAuth},
	{namePrefsPost, http.MethodPost, "/otp/preferences", preferencesPost, guardAuth},
}

// installRoutes mounts each otpRoute under routeOwner ("otp") and auto-mounts a
// /nav/... variant for every GET route.
func installRoutes(app *core.App) error {
	if _, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes"); !ok {
		return errors.New("routes not found in the app bus; is lariv.http_server installed?")
	}
	for _, spec := range otpRoutes {
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guardedHandler(spec)); err != nil {
			return err
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), guardedHandler(spec)); err != nil {
				return err
			}
		}
	}
	return nil
}

// guardedHandler builds the handler at request time, so the users guard is fetched from the bus then.
func guardedHandler(spec routeSpec) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			spec.handle(a, w, r)
		})
		if spec.guard == "" {
			return next, nil
		}
		guard, err := usersGuard(a, spec.guard)
		if err != nil {
			return nil, err
		}
		return guard(a, next), nil
	}
}

// routePath resolves an otp route by name to its path.
func routePath(app *core.App, name string, values ...string) (string, error) {
	return httplib.Path(app, routeOwner, name, values...)
}

package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// routeOwner is the bus namespace under which addresses mounts its routes.
const routeOwner = "addresses"

// AllowAccess is the addresses allowlist. Baseline is admin. Unassigned is excluded. Superuser always passes.
const AllowAccess = "addresses.access"

const (
	nameList               = "list"
	nameListQuery          = "list_query"
	nameCreate             = "create"
	nameCreateSubmit       = "create_submit"
	nameSelect             = "select"
	nameSelectQuery        = "select_query"
	namePinCodes           = "pin_codes"
	namePinCodesQuery      = "pin_codes_query"
	namePinCodeSelect      = "pin_code_select"
	namePinCodeSelectQuery = "pin_code_select_query"
	namePrefs              = "preferences"
	namePrefsSubmit        = "preferences_submit"
	nameDetail             = "detail"
	nameEdit               = "edit"
	nameEditSubmit         = "edit_submit"
	nameDelete             = "delete"
	nameDeleteSubmit       = "delete_submit"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

// routeTable is the single source of truth for all addresses URL paths.
var routeTable = []routeSpec{
	{nameList, http.MethodGet, "/dashboard/addresses", listPage},
	{nameListQuery, httplib.MethodQuery, "/dashboard/addresses", listPage},
	{nameCreate, http.MethodGet, "/dashboard/addresses/create", createForm},
	{nameCreateSubmit, http.MethodPost, "/dashboard/addresses/create", createSubmit},
	{nameSelect, http.MethodGet, "/dashboard/addresses/pick", selectPage},
	{nameSelectQuery, httplib.MethodQuery, "/dashboard/addresses/pick", selectPage},
	{namePinCodes, http.MethodGet, "/dashboard/addresses/pin-codes", pinCodesListPage},
	{namePinCodesQuery, httplib.MethodQuery, "/dashboard/addresses/pin-codes", pinCodesListPage},
	{namePinCodeSelect, http.MethodGet, "/dashboard/addresses/pin-codes/pick", pinCodeSelectPage},
	{namePinCodeSelectQuery, httplib.MethodQuery, "/dashboard/addresses/pin-codes/pick", pinCodeSelectPage},
	{namePrefs, http.MethodGet, "/dashboard/addresses/preferences", preferencesForm},
	{namePrefsSubmit, http.MethodPost, "/dashboard/addresses/preferences", preferencesSubmit},
	{nameDetail, http.MethodGet, "/dashboard/addresses/{id}", detailPage},
	{nameEdit, http.MethodGet, "/dashboard/addresses/{id}/edit", editForm},
	{nameEditSubmit, http.MethodPost, "/dashboard/addresses/{id}/edit", editSubmit},
	{nameDelete, http.MethodGet, "/dashboard/addresses/{id}/delete", deleteForm},
	{nameDeleteSubmit, http.MethodPost, "/dashboard/addresses/{id}/delete", deleteSubmit},
}

func installRoutes(app *core.App) error {
	if err := usersLib.SetAllowlist(app, AllowAccess, []string{usersLib.RoleAdmin}); err != nil {
		return err
	}
	for _, spec := range routeTable {
		guard := guardedHandler(spec.handle)
		if spec.name == namePinCodeSelect || spec.name == namePinCodeSelectQuery {
			guard = authenticatedHandler(spec.handle)
		}
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guard); err != nil {
			return err
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), guard); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), guard); err != nil {
				return err
			}
		}
	}
	return nil
}

// authenticatedHandler requires any signed-in user without checking addresses.access.
// Used for the global pin-code reference picker consumed by other plugins.
func authenticatedHandler(handle handlerFunc) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		if !ok || guard == nil {
			return nil, fmt.Errorf("users guard \"auth\" not found in the app bus; is lariv.users installed?")
		}
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := actorFromBus(a, r.Context()); !ok {
				http.Error(w, "unauthenticated", http.StatusUnauthorized)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

func roleAllowed(app *core.App, actor usersLib.Actor) bool {
	if actor.Superuser {
		return true
	}
	return usersLib.Allowed(app, AllowAccess, actor.Role)
}

// guardedHandler fetches users.guards.auth from the bus at route resolution time
// and enforces the addresses role allowlist (admin, superuser).
func guardedHandler(handle handlerFunc) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		if !ok || guard == nil {
			return nil, fmt.Errorf("users guard \"auth\" not found in the app bus; is lariv.users installed?")
		}
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := actorFromBus(a, r.Context())
			if !ok {
				http.Error(w, "unauthenticated", http.StatusUnauthorized)
				return
			}
			if !roleAllowed(a, actor) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

func routePath(app *core.App, name string, values ...string) string {
	p, err := httplib.Path(app, routeOwner, name, values...)
	if err != nil {
		return ""
	}
	return p
}

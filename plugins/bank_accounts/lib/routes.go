package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// routeOwner is the bus namespace under which bank_accounts mounts its routes.
const routeOwner = "bank_accounts"

// AllowAccess is the bank-account allowlist. Baseline is admin. Unassigned is excluded. Superuser always passes.
const AllowAccess = "bank_accounts.access"

const (
	nameList            = "list"
	nameListQuery       = "list_query"
	nameCreate          = "create"
	nameCreateSubmit    = "create_submit"
	nameSelect          = "select"
	nameSelectQuery     = "select_query"
	nameBankSelect      = "bank_select"
	nameBankSelectQuery = "bank_select_query"
	nameDetail          = "detail"
	nameEdit            = "edit"
	nameEditSubmit      = "edit_submit"
	nameDelete          = "delete"
	nameDeleteSubmit    = "delete_submit"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

// routeTable is the single source of truth for all bank_accounts URL paths.
var routeTable = []routeSpec{
	{nameList, http.MethodGet, "/dashboard/bank-accounts", listPage},
	{nameListQuery, httplib.MethodQuery, "/dashboard/bank-accounts", listPage},
	{nameCreate, http.MethodGet, "/dashboard/bank-accounts/create", createForm},
	{nameCreateSubmit, http.MethodPost, "/dashboard/bank-accounts/create", createSubmit},
	{nameSelect, http.MethodGet, "/dashboard/bank-accounts/pick", selectPage},
	{nameSelectQuery, httplib.MethodQuery, "/dashboard/bank-accounts/pick", selectPage},
	{nameBankSelect, http.MethodGet, "/dashboard/bank-accounts/banks/pick", bankSelectPage},
	{nameBankSelectQuery, httplib.MethodQuery, "/dashboard/bank-accounts/banks/pick", bankSelectPage},
	{nameDetail, http.MethodGet, "/dashboard/bank-accounts/{id}", detailPage},
	{nameEdit, http.MethodGet, "/dashboard/bank-accounts/{id}/edit", editForm},
	{nameEditSubmit, http.MethodPost, "/dashboard/bank-accounts/{id}/edit", editSubmit},
	{nameDelete, http.MethodGet, "/dashboard/bank-accounts/{id}/delete", deleteForm},
	{nameDeleteSubmit, http.MethodPost, "/dashboard/bank-accounts/{id}/delete", deleteSubmit},
}

func installRoutes(app *core.App) error {
	if err := usersLib.SetAllowlist(app, AllowAccess, []string{usersLib.RoleAdmin}); err != nil {
		return err
	}
	for _, spec := range routeTable {
		guard := guardedHandler(spec.handle)
		if spec.name == nameBankSelect || spec.name == nameBankSelectQuery {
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

// authenticatedHandler requires any signed-in user without checking bank_accounts.access.
// Used for the global Razorpay IFSC reference directory picker consumed by other plugins (e.g. HR employee profiles).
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
// and enforces the bank_accounts role allowlist (admin, superuser).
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

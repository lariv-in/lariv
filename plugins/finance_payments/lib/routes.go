package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "finance_payments"

// AllowAccess is the payments allowlist. Empty until a deployment grants a role,
// so only superusers can access payment routes by default.
const AllowAccess = "finance_payments.access"

const (
	nameList                      = "list"
	nameListQuery                 = "list_query"
	nameCreate                    = "create"
	nameCreateSubmit              = "create_submit"
	nameDetail                    = "detail"
	nameSelect                    = "select"
	nameSelectQuery               = "select_query"
	nameTransactingPartyPayments  = "transacting_party_payments"
	nameTransactingPartyPaymentsQ = "transacting_party_payments_query"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

var routeTable = []routeSpec{
	{nameList, http.MethodGet, "/dashboard/finance-payments/payments", listPage},
	{nameListQuery, httplib.MethodQuery, "/dashboard/finance-payments/payments", listPage},
	{nameCreate, http.MethodGet, "/dashboard/finance-payments/payments/create", createForm},
	{nameCreateSubmit, http.MethodPost, "/dashboard/finance-payments/payments/create", createSubmit},
	{nameDetail, http.MethodGet, "/dashboard/finance-payments/payments/{id}", detailPage},
	{nameSelect, http.MethodGet, "/dashboard/finance-payments/payments/select", selectPage},
	{nameSelectQuery, httplib.MethodQuery, "/dashboard/finance-payments/payments/select", selectPage},
	{nameTransactingPartyPayments, http.MethodGet, "/dashboard/finance/transacting-parties/{id}/journal/payments", transactingPartyPaymentsPage},
	{nameTransactingPartyPaymentsQ, httplib.MethodQuery, "/dashboard/finance/transacting-parties/{id}/journal/payments", transactingPartyPaymentsPage},
}

// installRoutes initializes the empty AllowAccess allowlist and mounts each routeTable entry
// along with /partials (GET, QUERY) and /nav (GET) variants behind users.guards.auth.
func installRoutes(app *core.App) error {
	if err := usersLib.SetAllowlist(app, AllowAccess, nil); err != nil {
		return err
	}
	for _, spec := range routeTable {
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guardedHandler(spec.handle)); err != nil {
			return err
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), guardedHandler(spec.handle)); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), guardedHandler(spec.handle)); err != nil {
				return err
			}
		}
	}
	return nil
}

// guardedHandler wraps handle in users.guards.auth and enforces AllowAccess (superusers bypass).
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
			if !actor.Superuser && !usersLib.Allowed(a, AllowAccess, actor.Role) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

func routePath(app *core.App, name string, values ...string) string {
	return financecommon.RoutePath(app, routeOwner, name, values...)
}

package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "inventory"

const (
	nameStocks            = "stocks"
	nameStocksQuery       = "stocks_query"
	nameStockCreate       = "stock_create"
	nameStockCreateSubmit = "stock_create_submit"
	nameStockPick         = "stock_pick"
	nameStockPickQuery    = "stock_pick_query"
	namePrefs             = "preferences"
	namePrefsSubmit       = "preferences_submit"
	namePrefsPreview      = "preferences_preview"
	nameMovements         = "movements"
	nameMovementsIn       = "movements_in"
	nameMovementsInQuery  = "movements_in_query"
	nameMovementsOut      = "movements_out"
	nameMovementsOutQuery = "movements_out_query"
	nameMovementsProcess  = "movements_process"
	nameMovementsProcQ    = "movements_process_query"
	nameInPick            = "movement_in_pick"
	nameInPickQuery       = "movement_in_pick_query"
	nameProcessPick       = "movement_process_pick"
	nameProcessPickQuery  = "movement_process_pick_query"
	nameInSelected        = "movement_in_selected"
	nameInSelectedQuery   = "movement_in_selected_query"
	nameProcessSelected   = "movement_process_selected"
	nameProcessSelQuery   = "movement_process_selected_query"
	nameMovementCreate    = "movement_create"
	nameCreateIn          = "movement_create_in"
	nameCreateOut         = "movement_create_out"
	nameCreateProcess     = "movement_create_process"
	nameMovementPDF       = "movement_pdf"
	nameMovementEdit      = "movement_edit"
	nameEditSubmit        = "movement_edit_submit"
	nameMovementDelete    = "movement_delete"
	nameMovementDeleteSub = "movement_delete_submit"
	nameMovement          = "movement"
	nameStockEdit         = "stock_edit"
	nameStockEditSubmit   = "stock_edit_submit"
	nameStockDelete       = "stock_delete"
	nameStockDeleteSubmit = "stock_delete_submit"
	nameStock             = "stock"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
	mutate bool
}

func routeTable() []routeSpec {
	return []routeSpec{
		{nameStocks, http.MethodGet, "/dashboard/inventory", stocksPage, false},
		{nameStocksQuery, httplib.MethodQuery, "/dashboard/inventory", stocksPage, false},
		{nameStockCreate, http.MethodGet, "/dashboard/inventory/create", stockCreateForm, true},
		{nameStockCreateSubmit, http.MethodPost, "/dashboard/inventory/create", stockCreateSubmit, true},
		{nameStockPick, http.MethodGet, "/dashboard/inventory/pick", stockPickPage, false},
		{nameStockPickQuery, httplib.MethodQuery, "/dashboard/inventory/pick", stockPickPage, false},
		{namePrefs, http.MethodGet, "/dashboard/inventory/preferences", preferencesPage, true},
		{namePrefsSubmit, http.MethodPost, "/dashboard/inventory/preferences", preferencesSubmit, true},
		{namePrefsPreview, http.MethodPost, "/dashboard/inventory/preferences/preview", preferencesPreview, true},
		{nameMovements, http.MethodGet, "/dashboard/inventory/movements", movementsPage, false},
		{nameMovementsIn, http.MethodGet, "/dashboard/inventory/movements/in", movementsInPage, false},
		{nameMovementsInQuery, httplib.MethodQuery, "/dashboard/inventory/movements/in", movementsInPage, false},
		{nameMovementsOut, http.MethodGet, "/dashboard/inventory/movements/out", movementsOutPage, false},
		{nameMovementsOutQuery, httplib.MethodQuery, "/dashboard/inventory/movements/out", movementsOutPage, false},
		{nameMovementsProcess, http.MethodGet, "/dashboard/inventory/movements/process", movementsProcessPage, false},
		{nameMovementsProcQ, httplib.MethodQuery, "/dashboard/inventory/movements/process", movementsProcessPage, false},
		{nameInPick, http.MethodGet, "/dashboard/inventory/movements/in/pick", movementPickPage, false},
		{nameInPickQuery, httplib.MethodQuery, "/dashboard/inventory/movements/in/pick", movementPickPage, false},
		{nameProcessPick, http.MethodGet, "/dashboard/inventory/movements/process/pick", movementPickPage, false},
		{nameProcessPickQuery, httplib.MethodQuery, "/dashboard/inventory/movements/process/pick", movementPickPage, false},
		{nameInSelected, http.MethodGet, "/dashboard/inventory/movements/in/selected", movementSelectedPage, false},
		{nameInSelectedQuery, httplib.MethodQuery, "/dashboard/inventory/movements/in/selected", movementSelectedPage, false},
		{nameProcessSelected, http.MethodGet, "/dashboard/inventory/movements/process/selected", movementSelectedPage, false},
		{nameProcessSelQuery, httplib.MethodQuery, "/dashboard/inventory/movements/process/selected", movementSelectedPage, false},
		{nameMovementCreate, http.MethodGet, "/dashboard/inventory/movements/{kind}/create", movementCreateForm, true},
		{nameCreateIn, http.MethodPost, "/dashboard/inventory/movements/create/in", movementCreateIn, true},
		{nameCreateOut, http.MethodPost, "/dashboard/inventory/movements/create/out", movementCreateOut, true},
		{nameCreateProcess, http.MethodPost, "/dashboard/inventory/movements/create/process", movementCreateProcess, true},
		{nameMovementPDF, http.MethodGet, "/dashboard/inventory/movements/{kind}/{id}/pdf", movementPDFPage, false},
		{nameMovementEdit, http.MethodGet, "/dashboard/inventory/movements/{kind}/{id}/edit", movementEditForm, true},
		{nameEditSubmit, http.MethodPost, "/dashboard/inventory/movements/{kind}/{id}/edit", movementEditSubmit, true},
		{nameMovementDelete, http.MethodGet, "/dashboard/inventory/movements/{kind}/{id}/delete", movementDeleteForm, true},
		{nameMovementDeleteSub, http.MethodPost, "/dashboard/inventory/movements/{kind}/{id}/delete", movementDeleteSubmit, true},
		{nameMovement, http.MethodGet, "/dashboard/inventory/movements/{kind}/{id}", movementDetailPage, false},
		{nameStockEdit, http.MethodGet, "/dashboard/inventory/{id}/edit", stockEditForm, true},
		{nameStockEditSubmit, http.MethodPost, "/dashboard/inventory/{id}/edit", stockEditSubmit, true},
		{nameStockDelete, http.MethodGet, "/dashboard/inventory/{id}/delete", stockDeleteForm, true},
		{nameStockDeleteSubmit, http.MethodPost, "/dashboard/inventory/{id}/delete", stockDeleteSubmit, true},
		{nameStock, http.MethodGet, "/dashboard/inventory/{id}", stockDetailPage, false},
	}
}

// installRoutes mounts every route spec from routeTable, adding _partial
// (/partials/...) variants for GET/QUERY routes and _nav (/nav/...) variants
// for GET routes.
func installRoutes(app *core.App) error {
	for _, spec := range routeTable() {
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guarded(spec.handle, spec.mutate)); err != nil {
			return err
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), guarded(spec.handle, spec.mutate)); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), guarded(spec.handle, spec.mutate)); err != nil {
				return err
			}
		}
	}
	return nil
}

// guarded wraps a route handler with users.guards.auth and enforces the
// inventory.view or inventory.mutate allowlist (superusers always bypass).
func guarded(handle handlerFunc, mutate bool) func(*core.App) (http.Handler, error) {
	allow := allowView
	if mutate {
		allow = allowMutate
	}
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
			if !actor.Superuser && !usersLib.Allowed(a, allow, actor.Role) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

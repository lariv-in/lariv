package lib

import (
	"context"
	_ "embed"
	"net/http"
	"strconv"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_id_cards/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const routeOwner = "hr_id_cards"

const (
	nameSingleModal = "single_modal"
	nameBulkModal   = "bulk_modal"
	nameBulkData    = "bulk_data"
	namePicker      = "employee_picker"
	namePublicKey   = "public_key"
)

//go:embed js/lariv-hr-id-cards-sheet.js
var sheetComponentSource string

var routes = []struct {
	name, method, path string
	h                  func(*core.App, http.ResponseWriter, *http.Request)
	public             bool
}{
	{nameSingleModal, http.MethodGet, "/dashboard/hr/employees/{id}/id-card", singleIDCardModal, false},
	{nameBulkModal, http.MethodGet, "/dashboard/hr/id-cards/bulk", bulkIDCardsModal, false},
	{nameBulkData, http.MethodGet, "/dashboard/hr/id-cards/bulk-data", bulkIDCardsData, false},
	{namePicker, http.MethodGet, "/dashboard/hr/id-cards/employees/select", employeePicker, false},
	{namePicker + "_query", httplib.MethodQuery, "/dashboard/hr/id-cards/employees/select", employeePicker, false},
	{namePublicKey, http.MethodGet, "/hr/id-cards/public-key", publicIDCardKey, true},
}

// Install wires migrations, web components, routes, and HR extension points.
func Install(app *core.App) error {
	if err := installMigration(app); err != nil {
		return err
	}
	installServices(app)
	if err := webcomponents.Register(app, webcomponents.Component{
		Tag:    "lariv-hr-id-cards-sheet",
		Source: sheetComponentSource,
	}); err != nil {
		return err
	}
	if err := webcomponents.Register(app, webcomponents.Component{
		Tag:    "lariv-hr-id-card-preview",
		Source: sheetComponentSource,
	}); err != nil {
		return err
	}
	for _, spec := range routes {
		h := spec.h
		isPublic := spec.public
		factory := func(a *core.App) (http.Handler, error) {
			if isPublic {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					h(a, w, r)
				}), nil
			}
			g, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
			if !ok || g == nil {
				g = func(a *core.App, n http.Handler) http.Handler { return n }
			}
			inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				actor, ok := hr.CurrentActor(a, r.Context())
				if !ok {
					http.Error(w, "unauthenticated", http.StatusUnauthorized)
					return
				}
				if !actor.Superuser && !hr.Allowed(a, hr.AllowHrPeopleView, actor.Role) {
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
				h(a, w, r)
			})
			return g(a, inner), nil
		}
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, factory); err != nil {
			return err
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), factory); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", http.MethodGet, httplib.NavPath(spec.path), factory); err != nil {
				return err
			}
		}
	}

	hr.RegisterPreferencesAddon(app, hr.PreferencesAddon{
		ID:    "hr_id_cards",
		Order: 500,
		Title: "ID Cards",
		Render: func(a *core.App, ctx context.Context) templ.Component {
			pool, err := poolOf(a)
			var prefs Preferences
			if err == nil {
				prefs, _ = LoadPreferences(ctx, pool)
			}
			actor, hasActor := hr.CurrentActor(a, ctx)
			showKey := hasActor && actor.Superuser
			signingKey := ""
			if showKey && pool != nil {
				_, signingKey, _ = EnsureSigningKey(ctx, pool)
			}
			var signatureIDStr, signatureDisplay string
			if prefs.SignatureVNodeID != nil && *prefs.SignatureVNodeID > 0 {
				signatureIDStr = strconv.FormatInt(*prefs.SignatureVNodeID, 10)
				signatureDisplay = vnodeLabel(ctx, pool, prefs.SignatureVNodeID)
			}
			var signatureHref string
			if href, pathErr := httplib.Path(a, "filesystem", "file_select"); pathErr == nil && href != "" {
				signatureHref = webcomponents.AppendQuery(href, "for", "id_card_signature")
			}
			return fragments.PreferencesSection(fragments.PreferencesSectionView{
				CardTemplate:     prefs.CardTemplate,
				LayoutTemplate:   prefs.LayoutTemplate,
				SignatureVNodeID: signatureIDStr,
				SignatureDisplay: signatureDisplay,
				SignatureHref:    signatureHref,
				ShowSigningKey:   showKey,
				SigningKey:       signingKey,
			})
		},
		Save: func(a *core.App, ctx context.Context, values map[string][]string) error {
			pool, err := poolOf(a)
			if err != nil {
				return err
			}
			first := func(k string) string {
				if v := values[k]; len(v) > 0 {
					return v[0]
				}
				return ""
			}
			actor, hasActor := hr.CurrentActor(a, ctx)
			updateKey := hasActor && actor.Superuser
			return SavePreferences(ctx, pool, Preferences{
				CardTemplate:     first("id_card_template"),
				LayoutTemplate:   first("id_card_layout_template"),
				SigningKey:       first("id_card_signing_key"),
				SignatureVNodeID: optID(first("id_card_signature_vnode_id")),
			}, updateKey)
		},
	})

	hr.RegisterEmployeeDetailAction(app, hr.EmployeeDetailAction{
		Key:   "id_card",
		Order: 10,
		Render: func(a *core.App, ctx context.Context, employeeID int64) templ.Component {
			href := routePath(a, nameSingleModal, strconv.FormatInt(employeeID, 10))
			if href == "" {
				return nil
			}
			return fragments.DetailButton(href)
		},
	})

	hr.RegisterEmployeeBulkAction(app, hr.EmployeeBulkAction{
		Key:     "id_cards",
		Order:   10,
		Label:   "ID Cards",
		Icon:    "id",
		Mode:    "modal",
		Variant: "ghost",
		Href: func(a *core.App, ctx context.Context) string {
			return routePath(a, nameBulkModal)
		},
	})

	return nil
}

package lib

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/documents/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// bitFields maps each permission checkbox to its bit.
var bitFields = []struct {
	field string
	bit   Permissions
}{
	{"owner_view", UserRead}, {"owner_change", UserWrite}, {"owner_open", UserExecute},
	{"role_view", RoleRead}, {"role_change", RoleWrite}, {"role_open", RoleExecute},
	{"other_view", OtherRead}, {"other_change", OtherWrite}, {"other_open", OtherExec},
	{"anyone_view", AllRead}, {"anyone_change", AllWrite}, {"anyone_open", AllExecute},
}

func bitsFromForm(vals interface{ Get(string) string }) Permissions {
	var bits Permissions
	for _, f := range bitFields {
		if vals.Get(f.field) != "" {
			bits |= f.bit
		}
	}
	return bits
}

func permissionsView(p Permissions) fragments.PermissionsView {
	return fragments.PermissionsView{
		OwnerView: p.Has(UserRead), OwnerChange: p.Has(UserWrite), OwnerOpen: p.Has(UserExecute),
		RoleView: p.Has(RoleRead), RoleChange: p.Has(RoleWrite), RoleOpen: p.Has(RoleExecute),
		OtherView: p.Has(OtherRead), OtherChange: p.Has(OtherWrite), OtherOpen: p.Has(OtherExec),
		AnyoneView: p.Has(AllRead), AnyoneChange: p.Has(AllWrite), AnyoneOpen: p.Has(AllExecute),
	}
}

func roleOptions(app *core.App, selected string) []fragments.RoleOption {
	roles := usersLib.Roles(app)
	out := make([]fragments.RoleOption, 0, len(roles))
	for _, r := range roles {
		label := r.Title
		if label == "" {
			label = r.Name
		}
		out = append(out, fragments.RoleOption{Value: r.Name, Label: label, Description: r.Description, Selected: r.Name == selected})
	}
	return out
}

func parseRole(app *core.App, raw string) (*string, error) {
	role := strings.TrimSpace(raw)
	if role == "" {
		return nil, nil
	}
	for _, known := range usersLib.Roles(app) {
		if known.Name == role {
			return &role, nil
		}
	}
	return nil, ValidationError{Message: "choose a valid role"}
}

func parseOwner(raw string) *int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return nil
	}
	return &id
}

// accessFormHandler shows the owner, role, and bits form for one document or template.
func accessFormHandler(kind accessKind) handlerFunc {
	return func(app *core.App, w http.ResponseWriter, r *http.Request) {
		accessPage(app, w, r, kind, "")
	}
}

func accessSubmitHandler(kind accessKind) handlerFunc {
	return func(app *core.App, w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			http.Error(w, "invalid id", http.StatusBadRequest)
			return
		}
		pool, err := poolFromBus(app)
		if err != nil {
			serverError(w, err)
			return
		}
		current, err := getAccess(r.Context(), pool, kind, id)
		if err != nil {
			if errors.As(err, &NotFoundError{}) {
				http.NotFound(w, r)
				return
			}
			serverError(w, err)
			return
		}
		if err := AuthorizeSetAccess(current, requestActor(app, r)); err != nil {
			forbidden(w)
			return
		}
		vals := requestValues(r)
		role, err := parseRole(app, vals.Get("role"))
		if err != nil {
			accessPage(app, w, r, kind, err.Error())
			return
		}
		next := Access{OwnerID: parseOwner(vals.Get("owner_id")), Role: role, Permissions: bitsFromForm(vals)}
		if err := setAccess(r.Context(), pool, kind, id, next); err != nil {
			accessPage(app, w, r, kind, err.Error())
			return
		}
		http.Redirect(w, r, itemHref(app, kind, id), http.StatusSeeOther)
	}
}

func itemHref(app *core.App, kind accessKind, id int64) string {
	if kind == kindTemplate {
		return routePath(app, nameTemplateDetail, itoa64(id))
	}
	return routePath(app, nameDetail, itoa64(id))
}

func accessPage(app *core.App, w http.ResponseWriter, r *http.Request, kind accessKind, errMsg string) {
	id, err := pathID(r)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	var (
		access Access
		doc    Document
	)
	if kind == kindDocument {
		doc, err = getDocument(r.Context(), pool, id)
		access = doc.Access
	} else {
		access, err = getAccess(r.Context(), pool, kind, id)
	}
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			http.NotFound(w, r)
			return
		}
		serverError(w, err)
		return
	}
	actor := requestActor(app, r)
	if err := AuthorizeSetAccess(access, actor); err != nil {
		forbidden(w)
		return
	}
	href := itemHref(app, kind, id)
	view := permissionsView(access.Permissions)
	view.Title = "Permissions"
	view.Error = errMsg
	view.ShowOwner = true
	view.Cancel = href
	view.Role = derefString(access.Role)
	view.RoleOptions = roleOptions(app, view.Role)
	view.Owner, err = ownerField(app, r, access.OwnerID)
	if err != nil {
		serverError(w, err)
		return
	}
	status := http.StatusOK
	if errMsg != "" {
		status = http.StatusUnprocessableEntity
	}
	var (
		title   string
		crumbs  []fragments.Crumb
		sidebar = documentsSidebarTab(app, "templates")
	)
	if kind == kindTemplate {
		view.Action = routePath(app, nameTemplatePermissionsPost, itoa64(id))
		title = "Permissions"
		crumbs = []fragments.Crumb{
			{Label: "Documents", Href: routePath(app, nameList)},
			{Label: "Templates", Href: routePath(app, nameTemplateList)},
			{Label: "#" + itoa64(id), Href: href},
			{Label: "Permissions"},
		}
	} else {
		view.Action = routePath(app, namePermissionsPost, itoa64(id))
		title = doc.DocumentNumber + " - Permissions"
		crumbs = []fragments.Crumb{
			{Label: "Documents", Href: routePath(app, nameList)},
			{Label: doc.DocumentNumber, Href: href},
			{Label: "Permissions"},
		}
		sidebar = detailSidebarTab(app, doc, actor, "permissions")
	}
	renderPage(app, w, r, status, fragments.Page{
		Title:   title,
		Crumbs:  crumbs,
		Sidebar: sidebar,
		Main:    fragments.PermissionsForm(view),
		Modal:   kind == kindTemplate,
	})
}

func ownerField(app *core.App, r *http.Request, ownerID *int64) (fragments.FieldValue, error) {
	href, err := httplib.Path(app, "users", "select")
	if err != nil {
		return fragments.FieldValue{}, err
	}
	p, err := poolFromBus(app)
	if err != nil {
		return fragments.FieldValue{}, err
	}
	field := fragments.FieldValue{Href: href + "?for=owner", Display: ownerName(r.Context(), p, ownerID)}
	if ownerID != nil {
		field.ID = *ownerID
	}
	return field, nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// defaultsForm shows the bits new documents and templates start with.
func defaultsForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	defaultsPage(app, w, r, "")
}

func defaultsPage(app *core.App, w http.ResponseWriter, r *http.Request, errMsg string) {
	if !roleAllowed(requestActor(app, r)) {
		forbidden(w)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	kind := r.URL.Query().Get("kind")
	if kind != "template" {
		kind = "document"
	}
	d, err := loadDefaultAccess(r.Context(), pool)
	if err != nil {
		serverError(w, err)
		return
	}
	bits, title := d.Document, "Default access for new documents"
	if kind == "template" {
		bits, title = d.Template, "Default access for new templates"
	}
	view := permissionsView(bits)
	view.Title = title
	view.Error = errMsg
	view.ShowAll = true
	view.Action = routePath(app, nameDefaultsPost) + "?kind=" + kind
	view.Cancel = routePath(app, namePrefsGet)
	status := http.StatusOK
	if errMsg != "" {
		status = http.StatusUnprocessableEntity
	}
	renderPage(app, w, r, status, fragments.Page{
		Title:   title,
		Crumbs:  []fragments.Crumb{{Label: "Documents", Href: routePath(app, nameList)}, {Label: "Preferences", Href: routePath(app, namePrefsGet)}, {Label: "Default access"}},
		Sidebar: documentsSidebarTab(app, "prefs"),
		Main:    fragments.PermissionsForm(view),
		Modal:   true,
	})
}

// defaultsSubmit saves the default bits. apply_all also writes the bits onto every existing
// item of that kind, and keeps each item's owner and role.
func defaultsSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	if !roleAllowed(requestActor(app, r)) {
		forbidden(w)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	d, err := loadDefaultAccess(r.Context(), pool)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	bits := bitsFromForm(vals)
	store := kindDocument
	if r.URL.Query().Get("kind") == "template" {
		store = kindTemplate
		d.Template = bits
	} else {
		d.Document = bits
	}
	if err := saveDefaultAccess(r.Context(), pool, d); err != nil {
		defaultsPage(app, w, r, err.Error())
		return
	}
	if vals.Get("apply_all") != "" {
		// Superusers only: this rewrites every item, including ones the actor does not own.
		if !requestActor(app, r).Superuser {
			forbidden(w)
			return
		}
		if err := setPermissionsAll(r.Context(), pool, store, bits); err != nil {
			defaultsPage(app, w, r, err.Error())
			return
		}
	}
	http.Redirect(w, r, routePath(app, namePrefsGet)+"?saved=1", http.StatusSeeOther)
}

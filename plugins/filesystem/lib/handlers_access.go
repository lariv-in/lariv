package lib

import (
	"net/http"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// bitFields maps each permission checkbox to its bit.
var bitFields = []struct {
	field string
	bit   Permissions
}{
	{"owner_view", UserRead},
	{"owner_change", UserWrite},
	{"owner_open", UserExecute},
	{"role_view", RoleRead},
	{"role_change", RoleWrite},
	{"role_open", RoleExecute},
	{"other_view", OtherRead},
	{"other_change", OtherWrite},
	{"other_open", OtherExec},
	{"anyone_view", AllRead},
	{"anyone_change", AllWrite},
	{"anyone_open", AllExecute},
}

// bitsFromForm reads the checkboxes into permission bits.
func bitsFromForm(r *http.Request) Permissions {
	var bits Permissions
	for _, f := range bitFields {
		if r.FormValue(f.field) != "" {
			bits |= f.bit
		}
	}
	return bits
}

// permissionsView fills the checkboxes from bits.
func permissionsView(p Permissions) fragments.PermissionsView {
	return fragments.PermissionsView{
		OwnerView:    p.Has(UserRead),
		OwnerChange:  p.Has(UserWrite),
		OwnerOpen:    p.Has(UserExecute),
		RoleView:     p.Has(RoleRead),
		RoleChange:   p.Has(RoleWrite),
		RoleOpen:     p.Has(RoleExecute),
		OtherView:    p.Has(OtherRead),
		OtherChange:  p.Has(OtherWrite),
		OtherOpen:    p.Has(OtherExec),
		AnyoneView:   p.Has(AllRead),
		AnyoneChange: p.Has(AllWrite),
		AnyoneOpen:   p.Has(AllExecute),
	}
}

// ownerField is the owner picker. It opens the users picker with the "owner" element id.
func (d deps) ownerField(ownerID *int64, ownerName string) (fragments.FieldValue, error) {
	href, err := httplib.Path(d.app, "users", "select")
	if err != nil {
		return fragments.FieldValue{}, err
	}
	field := fragments.FieldValue{Href: href + "?for=owner", Display: ownerName}
	if ownerID != nil {
		field.ID = *ownerID
	}
	return field, nil
}

// nodePermissionsForm shows the access form for one node.
func nodePermissionsForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	n, err := d.nodeFromPath(r.Context(), r, "id")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := AuthorizeSetAccess(n, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	d.renderNodePermissions(w, r, n, "")
}

// renderNodePermissions shows the node access form, with errMsg when a save failed.
func (d deps) renderNodePermissions(w http.ResponseWriter, r *http.Request, n Node, errMsg string) {
	ctx := r.Context()
	action, err := d.childRouteFor(nameNodePermissions, n.ID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	cancel, err := nodeHref(d.app, n)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	names, err := ownerNames(ctx, d.pool, []*int64{n.OwnerID})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	var ownerName string
	if n.OwnerID != nil {
		ownerName = names[*n.OwnerID]
	}
	owner, err := d.ownerField(n.OwnerID, ownerName)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view := permissionsView(n.Permissions)
	view.Title = "Permissions"
	view.Action = action
	view.Error = errMsg
	view.Owner = owner
	view.Role = derefString(n.Role)
	view.RoleOptions = roleOptions(d.app, view.Role)
	view.ShowInside = n.IsDirectory
	view.Cancel = cancel
	page, err := d.nodePage(r, n, "Permissions", fragments.PermissionsForm(view))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.sendForm(w, r, formStatus(errMsg), page)
}

// nodePermissionsSubmit saves owner, role, and bits on the node. apply_inside also writes them
// to every folder and file under a folder.
func nodePermissionsSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	n, err := d.nodeFromPath(ctx, r, "id")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := AuthorizeSetAccess(n, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	if err := parseForm(r); err != nil {
		d.fail(w, r, err)
		return
	}
	owner := optionalID(r.FormValue("owner_id"))
	role, err := parseRole(d.app, r.FormValue("role"))
	if err != nil {
		d.renderNodePermissions(w, r, n, reportError("node permissions", err))
		return
	}
	recursive := n.IsDirectory && r.FormValue("apply_inside") != ""
	if err := SetAccess(ctx, d.model, d.pool, n, owner, role, bitsFromForm(r), recursive); err != nil {
		d.renderNodePermissions(w, r, n, reportError("node permissions", err))
		return
	}
	target, err := nodeHref(d.app, n)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	redirectTo(w, r, target)
}

// roleOptions builds the dropdown choices from the registered role catalog.
func roleOptions(app *core.App, selected string) []fragments.RoleOption {
	roles := usersLib.Roles(app)
	out := make([]fragments.RoleOption, 0, len(roles))
	for _, r := range roles {
		label := r.Title
		if label == "" {
			label = r.Name
		}
		out = append(out, fragments.RoleOption{
			Value:       r.Name,
			Label:       label,
			Description: r.Description,
			Selected:    r.Name == selected,
		})
	}
	return out
}

// parseRole validates a submitted role against the registered role catalog. A blank role is nil.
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
	return nil, validationf("choose a valid role")
}

// rootPermissionsForm shows the access form for the filesystem root.
func rootPermissionsForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	prefs, err := LoadPreferences(r.Context(), d.pool)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := AuthorizeSetRootAccess(prefs, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	d.renderRootPermissions(w, r, prefs, "")
}

// renderRootPermissions shows the root access form, with errMsg when a save failed.
func (d deps) renderRootPermissions(w http.ResponseWriter, r *http.Request, prefs Preferences, errMsg string) {
	action, err := routePath(d.app, namePermissionsSubmit)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	cancel, err := d.browseURL(nil)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	names, err := ownerNames(r.Context(), d.pool, []*int64{prefs.OwnerID})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	var ownerName string
	if prefs.OwnerID != nil {
		ownerName = names[*prefs.OwnerID]
	}
	owner, err := d.ownerField(prefs.OwnerID, ownerName)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	view := permissionsView(prefs.Permissions)
	view.Title = "Root access"
	view.Action = action
	view.Error = errMsg
	view.Owner = owner
	view.Role = derefString(prefs.Role)
	view.RoleOptions = roleOptions(d.app, view.Role)
	view.ShowAll = true
	view.Cancel = cancel
	page, err := d.formPage(r, nil, "Root access", fragments.PermissionsForm(view))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.sendForm(w, r, formStatus(errMsg), page)
}

// rootPermissionsSubmit saves the root access. apply_all also writes it to every node.
func rootPermissionsSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	prefs, err := LoadPreferences(ctx, d.pool)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if err := AuthorizeSetRootAccess(prefs, d.actor); err != nil {
		d.fail(w, r, err)
		return
	}
	if err := parseForm(r); err != nil {
		d.fail(w, r, err)
		return
	}
	owner := optionalID(r.FormValue("owner_id"))
	role, err := parseRole(d.app, r.FormValue("role"))
	if err != nil {
		d.renderRootPermissions(w, r, prefs, reportError("root permissions", err))
		return
	}
	bits := bitsFromForm(r)
	if err := SavePreferences(ctx, d.pool, owner, role, bits); err != nil {
		d.renderRootPermissions(w, r, prefs, reportError("root permissions", err))
		return
	}
	if r.FormValue("apply_all") != "" {
		if err := SetAccessAll(ctx, d.model, d.pool, owner, role, bits); err != nil {
			d.renderRootPermissions(w, r, prefs, reportError("root permissions", err))
			return
		}
	}
	target, err := d.browseURL(nil)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	redirectTo(w, r, target)
}

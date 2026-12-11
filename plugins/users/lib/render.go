package lib

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/users/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type pageKey struct{}

type pageState struct {
	Title         string
	Crumbs        []fragments.Crumb
	Main          string
	Extra         string
	Inner         string
	Form          userForm
	List          listView
	User          User
	ShowLastLogin bool
	Timezone      string
	EditHref      string
	PasswordHref  string
	Method        string
	Action        string
	Username      string
	FormTitle     string
	Submit        string
	DeleteAction  string
	NavID         int64
	NavCurrent    string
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

func userFormState(form userForm, method, action, title, submit, deleteAction string) pageState {
	return pageState{
		Main:         fragments.FragUserForm,
		Form:         form,
		Method:       method,
		Action:       action,
		FormTitle:    title,
		Submit:       submit,
		DeleteAction: deleteAction,
	}
}

func passwordState(action, username string, errs map[string]string) pageState {
	return pageState{
		Main:     fragments.FragPasswordForm,
		Action:   action,
		Username: username,
		Form:     userForm{Errors: errs},
	}
}

func detailState(user User, showLast bool, tz, edit, password, title, extra, current string) pageState {
	return pageState{
		Title:         title,
		Main:          fragments.FragUserDetail,
		Extra:         extra,
		User:          user,
		ShowLastLogin: showLast,
		Timezone:      tz,
		EditHref:      edit,
		PasswordHref:  password,
		NavID:         user.ID,
		NavCurrent:    current,
	}
}

func installFragments(app *core.App) error {
	items := []struct {
		name string
		frag httplib.HTMLFrag
	}{
		{fragments.FragDocument, httplib.HTMLFragFunc(renderDocument)},
		{fragments.FragNav, httplib.HTMLFragFunc(renderNav)},
		{fragments.FragCard, httplib.HTMLFragFunc(renderCard)},
		{fragments.FragTopbar, httplib.HTMLFragFunc(renderTopbar)},
		{fragments.FragSidebar, httplib.HTMLFragFunc(renderSidebar)},
		{fragments.FragUnauthorized, httplib.HTMLFragFunc(renderUnauthorized)},
		{fragments.FragUnauthenticated, httplib.HTMLFragFunc(renderUnauthenticated)},
		{fragments.FragModal, httplib.HTMLFragFunc(renderModal)},
		{fragments.FragMiniForm, httplib.HTMLFragFunc(renderMiniForm)},
		{fragments.FragEffectiveSwitcher, httplib.HTMLFragFunc(renderEffectiveSwitcher)},
		{fragments.FragMenuItem, httplib.HTMLFragFunc(renderMenuItem)},
		{fragments.FragDetailNav, httplib.HTMLFragFunc(renderDetailNav)},
		{fragments.FragSelfNav, httplib.HTMLFragFunc(renderSelfNav)},
		{fragments.FragErrorText, httplib.HTMLFragFunc(renderErrorText)},
		{fragments.FragField, httplib.HTMLFragFunc(renderField)},
		{fragments.FragHiddenField, httplib.HTMLFragFunc(renderHiddenField)},
		{fragments.FragOption, httplib.HTMLFragFunc(renderOption)},
		{fragments.FragRoleSelect, httplib.HTMLFragFunc(renderRoleSelect)},
		{fragments.FragTimezoneSelect, httplib.HTMLFragFunc(renderTimezoneSelect)},
		{fragments.FragDisplayField, httplib.HTMLFragFunc(renderDisplayField)},
		{fragments.FragUserFields, httplib.HTMLFragFunc(renderUserFields)},
		{fragments.FragUserForm, httplib.HTMLFragFunc(renderUserForm)},
		{fragments.FragLoginForm, httplib.HTMLFragFunc(renderLoginForm)},
		{fragments.FragPasswordForm, httplib.HTMLFragFunc(renderPasswordForm)},
		{fragments.FragListForm, httplib.HTMLFragFunc(renderListForm)},
		{fragments.FragListTable, httplib.HTMLFragFunc(renderListTable)},
		{fragments.FragColumnPicker, httplib.HTMLFragFunc(renderColumnPicker)},
		{fragments.FragFilterInput, httplib.HTMLFragFunc(renderFilterInput)},
		{fragments.FragSortLink, httplib.HTMLFragFunc(renderSortLink)},
		{fragments.FragUserRow, httplib.HTMLFragFunc(renderUserRow)},
		{fragments.FragPagination, httplib.HTMLFragFunc(renderPagination)},
		{fragments.FragPicker, httplib.HTMLFragFunc(renderPickerShell)},
		{fragments.FragUserDetail, httplib.HTMLFragFunc(renderUserDetail)},
	}
	for _, item := range items {
		if err := httplib.Register(app, item.name, item.frag); err != nil {
			return err
		}
	}
	if _, ok := app.GetItem[*map[string]webcomponents.TopbarButton](webcomponents.TopbarButtonsKey); ok {
		return webcomponents.AddTopbarButton(app, webcomponents.TopbarButton{
			Key:      "users.account",
			Order:    1000,
			Fragment: fragments.FragTopbar,
		})
	}
	return nil
}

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
	// Full pages already carry their component scripts. A bare fragment (a 422
	// form re-render) must emit its own, or elements the page never used before
	// (e.g. lariv-container-error) would not be registered when it is swapped in.
	if name != fragments.FragDocument && name != fragments.FragNav && name != fragments.FragCard {
		component = withComponents(app, component)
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

func formResponse(app *core.App, w http.ResponseWriter, r *http.Request, status int, title string, state pageState) {
	state.Title = title
	name := state.Main
	if status != http.StatusUnprocessableEntity && wantsDocument(r) {
		name = fragments.FragDocument
	}
	renderPage(app, w, r, status, name, state)
}

func writeDenied(app *core.App, w http.ResponseWriter, r *http.Request) {
	state := pageState{Title: "Unauthorized", Main: fragments.FragUnauthorized}
	name := fragments.FragUnauthorized
	if wantsDocument(r) {
		name = fragments.FragDocument
	}
	renderPage(app, w, r, http.StatusUnauthorized, name, state)
}

func renderDocument(app *core.App, ctx context.Context) templ.Component {
	state := pageFrom(ctx)
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.DocumentPage(app, ctx, state.Title, documentCrumbs(state), state.Main))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	state := pageFrom(ctx)
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.NavPage(app, ctx, state.Title, documentCrumbs(state), state.Main))
}

func renderCard(app *core.App, ctx context.Context) templ.Component {
	state := pageFrom(ctx)
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.CardPage(app, ctx, state.Title, state.Main))
}

func renderTopbar(app *core.App, ctx context.Context) templ.Component {
	session, ok := sessionFrom(ctx)
	links, err := resolveLinks(app, 0)
	if err != nil {
		return fragments.Fail(err)
	}
	view := fragments.TopbarView{
		LoggedIn:   ok,
		LoginPath:  links.Login,
		LogoutPath: links.Logout,
		SelfPath:   links.Self,
	}
	if ok {
		view.Name = session.Effective.Name
		view.Superuser = IsSuperuser(session.Actual.Role)
	}
	return fragments.Topbar(app, ctx, view)
}

func renderSidebar(app *core.App, ctx context.Context) templ.Component {
	session, ok := sessionFrom(ctx)
	links, err := resolveLinks(app, 0)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.Sidebar(app, ctx, fragments.SidebarView{
		LoggedIn:  ok,
		Superuser: ok && IsSuperuser(session.Effective.Role),
		UsersPath: links.Users,
		Extra:     pageFrom(ctx).Extra,
	})
}

func renderUnauthorized(app *core.App, ctx context.Context) templ.Component {
	session, _ := sessionFrom(ctx)
	links, err := resolveLinks(app, 0)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.UnauthorizedPage(app, ctx, IsSuperuser(session.Actual.Role), links.Effective, links.Home)
}

func renderUnauthenticated(app *core.App, _ context.Context) templ.Component {
	links, err := resolveLinks(app, 0)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.UnauthenticatedPage(links.Login)
}

func renderModal(app *core.App, ctx context.Context) templ.Component {
	return withComponents(app, fragments.Modal(app, ctx, pageFrom(ctx).Inner))
}

// withComponents emits the web component scripts used by a fragment, so the
// client can register them when the fragment is inserted into a page.
func withComponents(app *core.App, c templ.Component) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, c)
}

func renderMiniForm(_ *core.App, ctx context.Context) templ.Component {
	return fragments.MiniForm(fragments.MiniFrom(ctx))
}

func renderEffectiveSwitcher(app *core.App, ctx context.Context) templ.Component {
	session, _ := sessionFrom(ctx)
	user := session.Effective
	links, err := resolveLinks(app, 0)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.EffectiveSwitcher(strconv.FormatInt(user.ID, 10), user.Name, links.Effective)
}

func renderMenuItem(_ *core.App, ctx context.Context) templ.Component {
	return fragments.MenuItemLink(fragments.MenuFrom(ctx))
}

func renderDetailNav(app *core.App, ctx context.Context) templ.Component {
	state := pageFrom(ctx)
	items := make([]fragments.MenuItemData, 0)
	for _, link := range sortedDetailLinks(app) {
		href, err := link.URL(app, state.NavID)
		if err != nil {
			return fragments.Fail(err)
		}
		items = append(items, fragments.MenuItemData{Href: href, Title: link.Title, Active: href == state.NavCurrent})
	}
	return fragments.DetailNav(app, ctx, state.User.Name, items)
}

func renderSelfNav(app *core.App, ctx context.Context) templ.Component {
	current := pageFrom(ctx).NavCurrent
	links, err := resolveLinks(app, 0)
	if err != nil {
		return fragments.Fail(err)
	}
	items := []fragments.MenuItemData{{
		Href:   links.Self,
		Title:  "Profile",
		Active: current == links.Self,
	}}
	return fragments.SelfNav(app, ctx, items)
}

func renderErrorText(_ *core.App, ctx context.Context) templ.Component {
	return fragments.ErrorText(fragments.ErrorFrom(ctx))
}

func renderField(_ *core.App, ctx context.Context) templ.Component {
	return fragments.FieldInput(fragments.FieldFrom(ctx))
}

func renderHiddenField(_ *core.App, ctx context.Context) templ.Component {
	return fragments.HiddenInput(fragments.HiddenFrom(ctx))
}

func renderOption(_ *core.App, ctx context.Context) templ.Component {
	return fragments.OptionItem(fragments.OptionFrom(ctx))
}

func renderRoleSelect(app *core.App, ctx context.Context) templ.Component {
	form := pageFrom(ctx).Form
	options := make([]fragments.Option, 0)
	for _, role := range Roles(app) {
		options = append(options, fragments.Option{
			Value:       role.Name,
			Label:       role.Title,
			Description: role.Description,
			Selected:    role.Name == form.Role,
		})
	}
	return fragments.RoleSelect(app, ctx, form.Role, options, fieldError(form.Errors, "role"))
}

func renderTimezoneSelect(app *core.App, ctx context.Context) templ.Component {
	selected := pageFrom(ctx).Form.Timezone
	if selected == "" {
		selected = DefaultTimezone(app)
	}
	zones := []string{
		"Asia/Kolkata",
		"UTC",
		"America/New_York",
		"America/Los_Angeles",
		"Europe/London",
		"Europe/Paris",
		"Asia/Dubai",
		"Asia/Singapore",
		"Asia/Tokyo",
		"Australia/Sydney",
	}
	options := make([]fragments.Option, 0, len(zones)+1)
	found := false
	for _, zone := range zones {
		if zone == selected {
			found = true
		}
		options = append(options, fragments.Option{Value: zone, Label: zone, Selected: zone == selected})
	}
	if !found {
		options = append(options, fragments.Option{Value: selected, Label: selected, Selected: true})
	}
	return fragments.TimezoneSelect(app, ctx, selected, options, fieldError(pageFrom(ctx).Form.Errors, "timezone"))
}

func renderDisplayField(_ *core.App, ctx context.Context) templ.Component {
	return fragments.DisplayItem(fragments.DisplayFrom(ctx))
}

func renderUserFields(app *core.App, ctx context.Context) templ.Component {
	form := pageFrom(ctx).Form
	return fragments.UserFields(app, ctx, fragments.UserFormView{
		FormError:  fieldError(form.Errors, ""),
		NameError:  fieldError(form.Errors, "name"),
		EmailError: fieldError(form.Errors, "email"),
		PhoneError: fieldError(form.Errors, "phone"),
		Name:       inputField("lariv-input-text", "name", "Name", form.Name, true),
		Email:      inputField("lariv-input-email", "email", "Email", form.Email, false),
		Phone:      inputField("lariv-input-phone", "phone", "Phone", form.Phone, true),
		Self:       form.Self,
	})
}

func renderUserForm(app *core.App, ctx context.Context) templ.Component {
	state := pageFrom(ctx)
	return fragments.UserForm(app, ctx, state.Method, state.Action, state.FormTitle, state.Submit, state.DeleteAction)
}

func renderLoginForm(app *core.App, ctx context.Context) templ.Component {
	form := pageFrom(ctx).Form
	links, err := resolveLinks(app, 0)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.LoginForm(app, ctx, links.Login, form.Email, fieldError(form.Errors, ""), fieldError(form.Errors, "email"), fieldError(form.Errors, "password"), loginLinkFragments(app))
}

func renderPasswordForm(app *core.App, ctx context.Context) templ.Component {
	state := pageFrom(ctx)
	return fragments.PasswordForm(app, ctx, state.Action, state.Username, fieldError(state.Form.Errors, ""), fieldError(state.Form.Errors, "new_password"), fieldError(state.Form.Errors, "confirm_password"))
}

func renderListForm(app *core.App, ctx context.Context) templ.Component {
	list := pageFrom(ctx).List
	forValue := ""
	if list.Picker {
		forValue = webcomponents.SanitizeForID(list.Query.For)
	}
	return fragments.ListForm(app, ctx, forValue, list.Path, list.Query.PageSize, list.Picker && list.Query.Multi)
}

func renderListTable(app *core.App, ctx context.Context) templ.Component {
	view := pageFrom(ctx).List
	viewName := "List"
	if view.Picker {
		viewName = "list"
	}
	links, err := resolveLinks(app, 0)
	if err != nil {
		return fragments.Fail(err)
	}
	_, enabled, _ := webcomponents.ParseColumns(view.Query.Columns, userColumnSpecs(view.ShowLastLogin))
	rows, err := tableRows(app, ctx, view, enabled)
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.ListTable(app, ctx, fragments.ListTableView{
		Picker:        view.Picker,
		Multi:         view.Picker && view.Query.Multi,
		Slot:          fragments.SlotFrom(ctx),
		NewPath:       newUserHref(links.New, view),
		ViewName:      viewName,
		ShowLastLogin: view.ShowLastLogin,
		PageSize:      view.Query.PageSize,
		ShowMyself:    view.ShowMyself,
		Myself:        myselfRow(view),
		Rows:          rows,
		SortLabels:    enabledColumnNames(view.ShowLastLogin, enabled),
	})
}

func renderColumnPicker(_ *core.App, ctx context.Context) templ.Component {
	view := pageFrom(ctx).List
	opts, _, _ := webcomponents.ParseColumns(view.Query.Columns, userColumnSpecs(view.ShowLastLogin))
	columns := make([]fragments.Column, len(opts))
	for i, o := range opts {
		columns[i] = fragments.Column{Key: o.Key, Name: o.Label, Enabled: o.Enabled}
	}
	return fragments.ColumnPicker(columns)
}

func renderFilterInput(app *core.App, ctx context.Context) templ.Component {
	query := pageFrom(ctx).List.Query
	model, err := Model(app)
	if err != nil {
		return fragments.Fail(err)
	}
	schema, err := model.LuceneSchema()
	if err != nil {
		return fragments.Fail(err)
	}
	return fragments.FilterInput(app, ctx, fragments.FilterView{
		Query:  query.Q,
		Schema: schema,
		Sort:   query.Sort,
	})
}

func renderSortLink(_ *core.App, ctx context.Context) templ.Component {
	view := pageFrom(ctx).List
	label := fragments.SortFrom(ctx)
	current, dir := splitSort(view.Query.Sort)
	active := strings.EqualFold(current, label)
	next := label + " ASC"
	arrow := ""
	if active && dir == "ASC" {
		next = label + " DESC"
		arrow = "asc"
	} else if active && dir == "DESC" {
		next = ""
		arrow = "desc"
	}
	return fragments.SortLink(listHref(view.Path, view.Query, next, 1), label, arrow)
}

func renderUserRow(_ *core.App, ctx context.Context) templ.Component {
	return fragments.UserRow(fragments.RowFrom(ctx))
}

func renderPagination(_ *core.App, ctx context.Context) templ.Component {
	view := pageFrom(ctx).List
	pages := webcomponents.PageCount(view.Total, view.Query.PageSize)
	return webcomponents.PaginationFor(max(view.Query.Page, 1), pages, func(p int) string {
		return listHref(view.Path, view.Query, view.Query.Sort, p)
	})
}

func renderPickerShell(app *core.App, ctx context.Context) templ.Component {
	return withComponents(app, fragments.PickerShell(app, ctx))
}

func renderUserDetail(app *core.App, ctx context.Context) templ.Component {
	state := pageFrom(ctx)
	user := state.User
	return fragments.UserDetail(app, ctx, fragments.Detail{
		Name:          user.Name,
		Email:         emailText(user.Email),
		Phone:         user.Phone,
		Role:          TitleOf(app, user.Role),
		Timezone:      user.Timezone,
		LastLogin:     formatWhen(user.LastLoginTime, state.Timezone),
		EditHref:      state.EditHref,
		PasswordHref:  state.PasswordHref,
		ShowLastLogin: state.ShowLastLogin,
	})
}

func fieldError(errs map[string]string, key string) string {
	if errs == nil {
		return ""
	}
	return errs[key]
}

func inputField(tag, name, label, value string, required bool) fragments.Field {
	return fragments.Field{Tag: tag, Name: name, Label: label, Value: value, Required: required}
}

func userColumnSpecs(showLastLogin bool) []webcomponents.ColumnSpec {
	specs := []webcomponents.ColumnSpec{
		{Key: "name", Label: "Name"},
		{Key: "email", Label: "Email"},
		{Key: "phone", Label: "Phone"},
	}
	if showLastLogin {
		specs = append(specs, webcomponents.ColumnSpec{Key: "last_login", Label: "Last login"})
	}
	return specs
}

func enabledColumnNames(showLastLogin bool, enabled map[string]bool) []string {
	var names []string
	for _, s := range userColumnSpecs(showLastLogin) {
		if enabled == nil || enabled[s.Key] {
			names = append(names, s.Label)
		}
	}
	return names
}

func tableRows(app *core.App, ctx context.Context, view listView, enabled map[string]bool) ([]fragments.Row, error) {
	session, hasSession := sessionFrom(ctx)
	canEdit := !view.Picker && hasSession && Allowed(app, nameUserEdit, session.Effective.Role)
	canDelete := !view.Picker && hasSession && Allowed(app, nameUser, session.Effective.Role)
	rows := make([]fragments.Row, 0, len(view.Users))
	for _, user := range view.Users {
		idStr := strconv.FormatInt(user.ID, 10)
		href, err := userHref(app, user.ID)
		if err != nil {
			return nil, err
		}
		var editHref, deleteAction string
		if canEdit {
			editHref, err = httplib.Path(app, routeOwner, nameUserEdit, idStr)
			if err != nil {
				return nil, err
			}
		}
		if canDelete {
			deleteAction = href
		}
		rows = append(rows, fragments.Row{
			ID:            idStr,
			Name:          user.Name,
			Email:         emailText(user.Email),
			Phone:         user.Phone,
			Href:          href,
			EditHref:      editHref,
			DeleteAction:  deleteAction,
			For:           view.Query.For,
			LastLogin:     formatWhen(user.LastLoginTime, view.Timezone),
			Picker:        view.Picker,
			Multi:         view.Picker && view.Query.Multi,
			ShowLastLogin: view.ShowLastLogin,
			Enabled:       enabled,
		})
	}
	return rows, nil
}

func myselfRow(view listView) fragments.Row {
	return fragments.Row{
		ID:     strconv.FormatInt(view.MyselfID, 10),
		For:    view.Query.For,
		Myself: true,
	}
}

// newUserHref is the create link. In a picker it carries the for query, so the created user
// is handed back to the widget that opened the picker.
func newUserHref(base string, view listView) string {
	if !view.Picker {
		return base
	}
	return webcomponents.AppendQuery(base, "for", webcomponents.SanitizeForID(view.Query.For))
}

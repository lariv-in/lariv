package lib

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	"github.com/lariv-in/lariv/plugins/users/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
	"github.com/spf13/cobra"
)

func TestRolesAndAllowlist(t *testing.T) {
	app := newTestApp(t)
	if err := RegisterRole(app, Role{Name: RoleAdmin, Title: "Again", Description: "nope"}); err == nil {
		t.Fatal("duplicate role was accepted")
	}
	if err := knownRole(app, "nope"); err == nil {
		t.Fatal("unknown role was accepted")
	}
	if !IsSuperuser(app, RoleSuperuser) || IsSuperuser(app, RoleAdmin) || IsSuperuser(app, "unknown") {
		t.Fatal("superuser check")
	}
	if Allowed(app, nameList, RoleAdmin) {
		t.Fatal("empty allowlist allowed admin")
	}
	if !Allowed(app, nameList, RoleSuperuser) {
		t.Fatal("superuser was denied")
	}
	if err := SetAllowlist(app, nameList, []string{RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	if !Allowed(app, nameList, RoleAdmin) || !Allowed(app, nameList, RoleSuperuser) {
		t.Fatal("admin allowlist")
	}
	if err := GrantAllowlist(app, nameList, RoleUnassigned); err != nil {
		t.Fatal(err)
	}
	if !Allowed(app, nameList, RoleUnassigned) || !Allowed(app, nameList, RoleAdmin) {
		t.Fatal("grant dropped the baseline")
	}
	if err := GrantAllowlist(app, nameList, RoleUnassigned); err != nil {
		t.Fatal(err)
	}
	if err := assignableRole(app, RoleAdmin, RoleSuperuser, ""); err == nil {
		t.Fatal("admin granted superuser")
	}
	if err := assignableRole(app, RoleAdmin, RoleUnassigned, RoleSuperuser); err == nil {
		t.Fatal("admin revoked superuser")
	}
	if err := assignableRole(app, RoleSuperuser, RoleAdmin, RoleSuperuser); err != nil {
		t.Fatal(err)
	}
	const customSuper = "root_operator"
	if err := RegisterRole(app, Role{Name: customSuper, Title: "Root Operator", Description: "Custom superuser", IsSuperuser: true}); err != nil {
		t.Fatal(err)
	}
	if !IsSuperuser(app, customSuper) {
		t.Fatal("custom superuser role was not recognized")
	}
	if !Allowed(app, nameNew, customSuper) {
		t.Fatal("custom superuser role was denied empty allowlist")
	}
	if err := assignableRole(app, RoleAdmin, customSuper, ""); err == nil {
		t.Fatal("admin granted custom superuser")
	}
	if err := assignableRole(app, RoleAdmin, RoleUnassigned, customSuper); err == nil {
		t.Fatal("admin revoked custom superuser")
	}
	if err := assignableRole(app, customSuper, RoleAdmin, RoleSuperuser); err != nil {
		t.Fatal(err)
	}
	if err := assignableRole(app, RoleAdmin, customSuper, customSuper); err != nil {
		t.Fatal("keeping existing custom superuser role should be allowed")
	}
	model, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	q, err := filteredQuery(app, model, listFilter{ExcludeSuperuser: true}, model.Fields)
	if err != nil {
		t.Fatal(err)
	}
	sql, args, err := q.SQL()
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 2 || args[0] != RoleSuperuser || args[1] != customSuper {
		t.Fatalf("ExcludeSuperuser args = %v (sql=%s), want [%s %s]", args, sql, RoleSuperuser, customSuper)
	}
	if TitleOf(app, "custom") != "custom" {
		t.Fatal(TitleOf(app, "custom"))
	}
	if TitleOf(app, RoleAdmin) != "Admin" {
		t.Fatal(TitleOf(app, RoleAdmin))
	}
	if err := RemoveRole(app, RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := knownRole(app, RoleAdmin); err == nil {
		t.Fatal("removed role was accepted")
	}
}

func TestPasswordRoundTrip(t *testing.T) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	hash, err := hashPassword([]byte("secret"), salt)
	if err != nil {
		t.Fatal(err)
	}
	if !checkPassword(hash, salt, "secret") {
		t.Fatal("matching password was rejected")
	}
	if checkPassword(hash, salt, "other") {
		t.Fatal("wrong password was accepted")
	}
}

func TestTokenSubject(t *testing.T) {
	app := newTestApp(t)
	user := &User{ID: 9, PasswordSalt: []byte("salt")}
	want := "9-" + base64.StdEncoding.EncodeToString(user.PasswordSalt)
	if tokenSubject(user) != want {
		t.Fatalf("subject = %s, want %s", tokenSubject(user), want)
	}
	raw, _, err := signToken(app, user, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	id, subject, err := parseToken(app, raw)
	if err != nil {
		t.Fatal(err)
	}
	if id != 9 || subject != want || !subjectsMatch(subject, tokenSubject(user)) {
		t.Fatalf("parsed id=%d subject=%s", id, subject)
	}
	if _, _, err := parseToken(app, raw+"x"); err == nil {
		t.Fatal("tampered token was accepted")
	}
}

func TestQueryBodyAndGetURL(t *testing.T) {
	body := strings.NewReader("name=from-body&page=2")
	req := httptest.NewRequest(httplib.MethodQuery, "/users?name=from-url", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	query, err := readListQuery(req)
	if err != nil {
		t.Fatal(err)
	}
	if query.Name != "from-body" || query.Page != 2 {
		t.Fatalf("query body = %#v", query)
	}

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writer.WriteField("name", "from-multipart"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(httplib.MethodQuery, "/users?name=from-url", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	query, err = readListQuery(req)
	if err != nil {
		t.Fatal(err)
	}
	if query.Name != "from-multipart" {
		t.Fatalf("multipart name = %q", query.Name)
	}

	req = httptest.NewRequest(http.MethodGet, "/users?name=from-url&sort=Name+ASC", nil)
	query, err = readListQuery(req)
	if err != nil {
		t.Fatal(err)
	}
	if query.Name != "from-url" || query.Sort != "Name ASC" {
		t.Fatalf("get query = %#v", query)
	}
}

func TestRoutes(t *testing.T) {
	app := newTestApp(t)
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		t.Fatal("routes")
	}
	for _, name := range []string{
		nameUserUpdate,
		nameLoginPost,
		nameLogout,
		nameListQuery,
		nameList,
		nameUserDelete,
		nameSelectQuery,
		nameEffectivePost,
		nameEffectiveDelete,
	} {
		handlerFor(t, app, name)
	}
	// The route table must not contain these keys.
	for _, key := range []string{"GET /users/roles", "POST /users/{id}", "GET /users/logout"} {
		if _, ok := (*routes)[key]; ok {
			t.Fatalf("%s registered", key)
		}
	}
}

func TestLoginForm(t *testing.T) {
	app := newTestApp(t)
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatal(err)
	}
	get := handlerFor(t, app, nameLogin)
	req := httptest.NewRequest(http.MethodGet, pathOf(t, app, nameLogin), nil)
	rec := httptest.NewRecorder()
	get.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "<lariv-layout-card") || !strings.Contains(body, "<lariv-form") || strings.Contains(body, "<lariv-layout-sidebar") {
		t.Fatalf("login get status=%d body=%s", rec.Code, body)
	}
	for _, want := range []string{
		`<lariv-input-email name="email" label="Email" value="" autocomplete="username" required></lariv-input-email>`,
		`<lariv-input-password name="password" label="Password" value="" autocomplete="current-password" required></lariv-input-password>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("login get missing %s in %s", want, body)
		}
	}

	post := handlerFor(t, app, nameLoginPost)
	form := strings.NewReader("email=ada@example.com&password=")
	req = httptest.NewRequest(http.MethodPost, pathOf(t, app, nameLogin), form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	post.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "lariv-form") {
		t.Fatalf("login post status=%d body=%s", rec.Code, rec.Body.String())
	}
	errBody := rec.Body.String()
	for _, want := range []string{"<lariv-container-error", "<lariv-container-column"} {
		if !strings.Contains(errBody, want) {
			t.Fatalf("login 422 missing %s in %s", want, errBody)
		}
	}
	if strings.Index(errBody, "</lariv-form>") != len(strings.TrimRight(errBody, " \n"))-len("</lariv-form>") {
		t.Fatalf("login 422 renders content after the form: %s", errBody)
	}
}

func TestPasswordFormAutocomplete(t *testing.T) {
	app := newTestApp(t)
	ctx := withPage(context.Background(), passwordState("/self/password", "ada@example.com", nil))
	body := renderRegistered(t, app, ctx, fragments.FragPasswordForm)
	for _, want := range []string{
		`<lariv-form method="PUT" action="/self/password" title="Change password" aria-label="Change password">`,
		`name="username" value="ada@example.com" autocomplete="username" readonly aria-hidden="true" tabindex="-1"`,
		`<div role="group" aria-label="Set password">`,
		`<lariv-input-password name="new_password" label="New password" value="" autocomplete="new-password" required></lariv-input-password>`,
		`<lariv-input-password name="confirm_password" label="Confirm new password" value="" autocomplete="new-password" required></lariv-input-password>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("password form missing %s in %s", want, body)
		}
	}

	noUserCtx := withPage(context.Background(), passwordState("/self/password", "", nil))
	noUserBody := renderRegistered(t, app, noUserCtx, fragments.FragPasswordForm)
	if strings.Contains(noUserBody, `name="username"`) {
		t.Fatalf("password form rendered empty username field: %s", noUserBody)
	}
}

func TestDetailAndProfileMarkup(t *testing.T) {
	app := newTestApp(t)
	email := "ada@example.com"
	user := User{ID: 3, Name: "Ada", Email: &email, Phone: "+919876543210", Role: RoleAdmin, Timezone: "UTC"}
	detailCtx := withPage(context.Background(), detailState(user, true, "UTC", "/users/3/edit", "/users/3/password", user.Name, fragments.FragDetailNav, "/users/3"))
	body := renderRegistered(t, app, detailCtx, fragments.FragUserDetail)
	for _, want := range []string{
		`<lariv-detail-header title="Ada">`,
		`<lariv-button-modal href="/users/3/edit" icon="pencil" aria-label="Edit" shape="square" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/users/3/password" icon="key" aria-label="Change password" shape="square" variant="plain"></lariv-button-modal>`,
		"<lariv-detail>",
		"<lariv-field-subtitle>ada@example.com</lariv-field-subtitle>",
		`<lariv-field-phone label="Phone">+919876543210</lariv-field-phone>`,
		`<lariv-field-text label="Role">Admin</lariv-field-text>`,
		`<lariv-field-text label="Timezone">UTC</lariv-field-text>`,
		`<lariv-field-datetime label="Last login">Never</lariv-field-datetime>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in %s", want, body)
		}
	}
	if strings.Contains(body, "<h1>") || strings.Contains(body, "<p>") || strings.Contains(body, "lariv-button-delete") || strings.Contains(body, "lariv-field-title") {
		t.Fatalf("raw tags in %s", body)
	}
	formCtx := withPage(context.Background(), userFormState(userForm{}, "PUT", "/users/3", "Edit", "Save", "/users/3"))
	form := renderRegistered(t, app, formCtx, fragments.FragUserForm)
	if !strings.Contains(form, `<lariv-button-delete fit action="/users/3" label="Delete"></lariv-button-delete>`) || !strings.Contains(form, `<lariv-button-submit fit label="Save"></lariv-button-submit>`) {
		t.Fatal(form)
	}
	nav := renderRegistered(t, app, detailCtx, fragments.FragDetailNav)
	if !strings.Contains(nav, `<lariv-sidebar-menu title="Ada">`) || !strings.Contains(nav, `<lariv-sidebar-menu-item href="/users/3" active>Detail</lariv-sidebar-menu-item>`) || strings.Contains(nav, "/edit") || strings.Contains(nav, "<a ") {
		t.Fatal(nav)
	}
	selfCtx := withPage(context.Background(), pageState{NavCurrent: pathOf(t, app, nameSelf)})
	self := renderRegistered(t, app, selfCtx, fragments.FragSelfNav)
	if !strings.Contains(self, `<lariv-sidebar-menu-item href="/users/self" active>Profile</lariv-sidebar-menu-item>`) || strings.Contains(self, pathOf(t, app, nameSelfEdit)) || strings.Contains(self, "<a ") {
		t.Fatal(self)
	}
}

// The open item's menu sits above the Users menu, so the Users list is the parent below it.
func TestSidebarStacksOpenItemAboveUsersMenu(t *testing.T) {
	app := newTestApp(t)
	user := User{ID: 3, Name: "Ada", Role: RoleAdmin, Timezone: "UTC"}
	ctx := withSession(context.Background(), Session{Effective: User{ID: 1, Name: "Root", Role: RoleSuperuser}})
	ctx = withPage(ctx, detailState(user, true, "UTC", "/users/3/edit", "/users/3/password", user.Name, fragments.FragDetailNav, "/users/3"))
	body := renderRegistered(t, app, ctx, fragments.FragSidebar)
	ada := strings.Index(body, `<lariv-sidebar-menu title="Ada">`)
	users := strings.Index(body, `<lariv-sidebar-menu title="Users">`)
	if ada < 0 || users < 0 || ada > users {
		t.Fatalf("open item's menu should come before the Users menu: %s", body)
	}
}

func TestUsersTableTitle(t *testing.T) {
	app := newTestApp(t)
	ctx := withPage(context.Background(), pageState{List: listView{Path: pathOf(t, app, nameList)}})
	html := renderRegistered(t, app, ctx, fragments.FragListForm)
	if !strings.Contains(html, `<lariv-table slot="body" title="All users"`) {
		t.Fatalf("table title: %s", html)
	}
}

func TestDocumentBreadcrumbs(t *testing.T) {
	app := newTestApp(t)
	user := User{ID: 3, Name: "Ada", Role: RoleAdmin, Timezone: "UTC"}
	listLinks, err := resolveLinks(app, 0)
	if err != nil {
		t.Fatal(err)
	}
	userLinks, err := resolveLinks(app, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		crumbs []fragments.Crumb
		want   string
	}{
		{
			name:   "list",
			crumbs: documentCrumbs(pageState{Title: "Users", Crumbs: listCrumbs(listLinks)}),
			want:   `<lariv-breadcrumbs><lariv-breadcrumbs-item current>All Users</lariv-breadcrumbs-item></lariv-breadcrumbs>`,
		},
		{
			name:   "detail",
			crumbs: documentCrumbs(pageState{Title: user.Name, Crumbs: userCrumbs(userLinks, user)}),
			want:   `<lariv-breadcrumbs><lariv-breadcrumbs-item href="/users">All Users</lariv-breadcrumbs-item><lariv-breadcrumbs-item current>Ada</lariv-breadcrumbs-item></lariv-breadcrumbs>`,
		},
		{
			name:   "fallback to title",
			crumbs: documentCrumbs(pageState{Title: "Log in"}),
			want:   `<lariv-breadcrumbs><lariv-breadcrumbs-item current>Log in</lariv-breadcrumbs-item></lariv-breadcrumbs>`,
		},
	}
	for _, tc := range cases {
		var buf bytes.Buffer
		if err := fragments.Breadcrumbs(tc.crumbs).Render(context.Background(), &buf); err != nil {
			t.Fatalf("%s: render: %v", tc.name, err)
		}
		if buf.String() != tc.want {
			t.Fatalf("%s breadcrumbs:\n got %s\nwant %s", tc.name, buf.String(), tc.want)
		}
	}
}

func renderRegistered(t *testing.T, app *core.App, ctx context.Context, name string) string {
	t.Helper()
	component, err := fragmentComponent(app, ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := component.Render(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestHomePath(t *testing.T) {
	app := newTestApp(t)
	want, err := httplib.Key(app, routeOwner, nameList)
	if err != nil {
		t.Fatal(err)
	}
	key, ok := app.GetItem[string]("users", "home")
	if !ok || key != want {
		t.Fatalf("home key = %q ok=%v", key, ok)
	}
	home, err := homePath(app)
	if err != nil || home != pathOf(t, app, nameList) {
		t.Fatalf("home = %q err=%v", home, err)
	}
	// A plugin overrides the home page by mounting its own route and storing its key.
	appsKey, err := httplib.Mount(app, "stub", "apps", http.MethodGet, "/apps", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	app.SetItem(appsKey, "users", "home")
	home, err = homePath(app)
	if err != nil || home != "/apps" {
		t.Fatalf("override = %q err=%v", home, err)
	}
}

func TestCommandsAndMigration(t *testing.T) {
	app := newTestApp(t)
	commands, ok := app.GetItem[*map[string]*cobra.Command]("commands")
	if !ok {
		t.Fatal("commands")
	}
	for _, name := range []string{"createsuperuser", "changepassword", "revalidate_users"} {
		cmd := (*commands)[name]
		if cmd == nil {
			t.Fatalf("missing command %s", name)
		}
	}
	create := (*commands)["createsuperuser"]
	for _, name := range []string{"name", "email", "phone", "password"} {
		flag := create.Flags().Lookup(name)
		if flag == nil || flag.Annotations[cobra.BashCompOneRequiredFlag] == nil {
			t.Fatalf("flag %s is not required", name)
		}
	}
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok {
		t.Fatal("migrations")
	}
	var list []migration.Migration
	for _, pm := range *registry {
		if pm.Plugin == "users" {
			list = pm.Migrations
		}
	}
	if len(list) != 1 || list[0].Version != 1 || list[0].Up == nil || list[0].Name != "create_users" {
		t.Fatalf("migration = %#v", list)
	}
}

func TestNormalize(t *testing.T) {
	email, err := normalizeEmail("Ada <ada@example.com>")
	if err != nil || email == nil || *email != "ada@example.com" {
		t.Fatalf("email = %v %v", email, err)
	}
	email, err = normalizeEmail("  ")
	if err != nil || email != nil {
		t.Fatalf("blank email = %v %v", email, err)
	}
	phone, err := normalizePhone("9876543210")
	if err != nil || phone != "+919876543210" {
		t.Fatalf("phone = %s %v", phone, err)
	}
}

// The picker is the list table with the picker extras: Lucene search, the column enabler, a create
// button that names the widget to fill, and a pager that keeps the for query.
func TestUsersPickerMarkup(t *testing.T) {
	app := newTestApp(t)
	email := "ada@example.com"
	path := pathOf(t, app, nameSelect)
	view := listView{
		Path:   path,
		Picker: true,
		Total:  100,
		Query:  listQuery{For: "assignee", Page: 2, PageSize: webcomponents.ParsePageSize("12")},
		Users:  []User{{ID: 3, Name: "Ada", Email: &email}},
	}
	ctx := withPage(context.Background(), pageState{List: view})
	html := renderRegistered(t, app, ctx, fragments.FragListForm)
	for _, want := range []string{
		`storage-key="users-picker"`,
		`views="Grid,list"`,
		`<lariv-table-enabled-columns slot="actions">`,
		`<lariv-codemirror-singleline`,
		`slot="search"`,
		`language="lucene"`,
		`aria-label="New user"`,
		`for=assignee`,
		`<lariv-table-pagination slot="pagination">`,
		`<lariv-table-row value="3" display="Ada" for="assignee">`,
		`<lariv-table-row header>`,
	} {
		if !strings.Contains(strings.ReplaceAll(html, `"`, ""), strings.ReplaceAll(want, `"`, "")) {
			t.Fatalf("missing %s in %s", want, html)
		}
	}
	if strings.Contains(html, `name="email"`) {
		t.Fatalf("picker still renders the old Name/Email filter form: %s", html)
	}
}

func TestUsersListRowContextMenu(t *testing.T) {
	app := newTestApp(t)
	email := "ada@example.com"
	listPath := pathOf(t, app, nameList)
	view := listView{
		Path:  listPath,
		Total: 1,
		Query: listQuery{Page: 1, PageSize: webcomponents.ParsePageSize("12")},
		Users: []User{{ID: 3, Name: "Ada", Email: &email}},
	}

	// Superuser gets Edit modal and Delete modal actions in the row context menu.
	superCtx := withSession(withPage(context.Background(), pageState{List: view}), Session{
		Actual:    User{ID: 1, Role: RoleSuperuser},
		Effective: User{ID: 1, Role: RoleSuperuser},
	})
	html := renderRegistered(t, app, superCtx, fragments.FragListForm)
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/users/3/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-delete action="/users/3" label="Delete"></lariv-button-delete>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %s in %s", want, html)
		}
	}

	// A role without edit/delete allowlists gets no context menu.
	unassignedCtx := withSession(withPage(context.Background(), pageState{List: view}), Session{
		Actual:    User{ID: 2, Role: RoleUnassigned},
		Effective: User{ID: 2, Role: RoleUnassigned},
	})
	unassignedHTML := renderRegistered(t, app, unassignedCtx, fragments.FragListForm)
	if strings.Contains(unassignedHTML, `slot="context-menu"`) {
		t.Fatalf("unexpected context-menu for unpermitted role: %s", unassignedHTML)
	}

	// Picker rows never render a context menu, even for a superuser.
	pickerView := view
	pickerView.Picker = true
	pickerView.Query.For = "assignee"
	pickerCtx := withSession(withPage(context.Background(), pageState{List: pickerView}), Session{
		Actual:    User{ID: 1, Role: RoleSuperuser},
		Effective: User{ID: 1, Role: RoleSuperuser},
	})
	pickerHTML := renderRegistered(t, app, pickerCtx, fragments.FragListForm)
	if strings.Contains(pickerHTML, `slot="context-menu"`) {
		t.Fatalf("unexpected context-menu on picker row: %s", pickerHTML)
	}
}

package lib_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleInstallRoleCatalog() {
	app := &core.App{}
	_ = userslib.InstallRoleCatalog(app)
	_ = userslib.RegisterRole(app, userslib.Role{
		Name:        "accountant",
		Title:       "Accountant",
		Description: "Manages ledgers and invoices.",
	})

	fmt.Println("roles:", len(userslib.Roles(app)))
	fmt.Println("admin superuser:", userslib.IsSuperuser(app, userslib.RoleAdmin))
	fmt.Println("superuser flag:", userslib.IsSuperuser(app, userslib.RoleSuperuser))
	fmt.Println("title:", userslib.TitleOf(app, "accountant"))
	fmt.Println("unknown title:", userslib.TitleOf(app, "guest"))

	// Output:
	// roles: 4
	// admin superuser: false
	// superuser flag: true
	// title: Accountant
	// unknown title: guest
}

func ExampleSetAllowlist() {
	app := &core.App{}
	_ = userslib.InstallRoleCatalog(app)

	fmt.Println("empty allows admin:", userslib.Allowed(app, userslib.AllowSelect, userslib.RoleAdmin))
	fmt.Println("empty allows superuser:", userslib.Allowed(app, userslib.AllowSelect, userslib.RoleSuperuser))

	_ = userslib.SetAllowlist(app, userslib.AllowSelect, []string{userslib.RoleAdmin})
	_ = userslib.GrantAllowlist(app, userslib.AllowSelect, "accountant")

	fmt.Println("after grant admin:", userslib.Allowed(app, userslib.AllowSelect, userslib.RoleAdmin))
	fmt.Println("after grant accountant:", userslib.Allowed(app, userslib.AllowSelect, "accountant"))
	fmt.Println("after grant unassigned:", userslib.Allowed(app, userslib.AllowSelect, userslib.RoleUnassigned))

	// Output:
	// empty allows admin: false
	// empty allows superuser: true
	// after grant admin: true
	// after grant accountant: true
	// after grant unassigned: false
}

func ExampleWithActor() {
	ctx := userslib.WithActor(context.Background(), userslib.Actor{
		UserID: 42,
		Role:   userslib.RoleAdmin,
	})

	eff, ok := userslib.CurrentUser(ctx)
	act, _ := userslib.ActualUser(ctx)
	fmt.Println("ok:", ok, "effective:", eff.ID, eff.Role, "actual:", act.ID)
	fmt.Println("ctx role:", ctx.Value(userslib.CtxRole), "ctx tz:", ctx.Value(userslib.CtxTZ))

	// Output:
	// ok: true effective: 42 admin actual: 42
	// ctx role: admin ctx tz: Asia/Kolkata
}

func ExampleDefaultTimezone() {
	app := &core.App{}
	fmt.Println("fallback:", userslib.DefaultTimezone(app))

	app.SetItem(&userslib.Config{DefaultTimezone: "Europe/Berlin"}, "config", "users")
	fmt.Println("configured:", userslib.DefaultTimezone(app))
	fmt.Println("location:", userslib.Location(app, context.Background()))

	ctx := context.WithValue(context.Background(), userslib.CtxTZ, "Invalid/Zone")
	fmt.Println("invalid CtxTZ:", userslib.Location(app, ctx))
	fmt.Println("no app:", userslib.LocationFromContext(context.Background()))

	// Output:
	// fallback: Asia/Kolkata
	// configured: Europe/Berlin
	// location: Europe/Berlin
	// invalid CtxTZ: Europe/Berlin
	// no app: UTC
}

func ExampleRequireRole() {
	app := &core.App{}
	_ = httplib.ProvideRoutesPhase{}.Begin(app)
	_, _ = httplib.Mount(app, "users", "login", httplib.MethodGet, "/users/login", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	})
	_ = userslib.InstallRoleCatalog(app)
	_ = userslib.SetAllowlist(app, "list", []string{userslib.RoleAdmin})

	h := userslib.RequireRole(app, "list", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/users", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	fmt.Println("status:", rec.Code, "location:", rec.Header().Get("Location"))

	// Output:
	// status: 303 location: /users/login
}

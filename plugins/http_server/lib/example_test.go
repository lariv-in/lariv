package lib_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func ExampleMount() {
	app := &core.App{}
	_ = httplib.ProvideRoutesPhase{}.Begin(app)

	noop := func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}

	key, _ := httplib.Mount(app, "crm", "lead", httplib.MethodGet, "/leads/{id}", noop)
	resolved, _ := httplib.Path(app, "crm", "lead", "42")
	tmpl, _ := httplib.Template(app, "crm", "lead")
	fmt.Println("key:", key)
	fmt.Println("path:", resolved)
	fmt.Println("template:", tmpl)

	// Output:
	// key: GET /leads/{id}
	// path: /leads/42
	// template: /leads/{id}
}

func ExampleRelocateOwner() {
	app := &core.App{}
	_ = httplib.ProvideRoutesPhase{}.Begin(app)

	noop := func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}
	_, _ = httplib.Mount(app, "users", "login", httplib.MethodGet, "/users/login", noop)
	_, _ = httplib.Mount(app, "users", "login_nav", httplib.MethodGet, httplib.NavPath("/users/login"), noop)
	_, _ = httplib.Mount(app, "users", "login_partial", httplib.MethodGet, httplib.PartialPath("/users/login"), noop)

	_ = httplib.RelocateOwner(app, "users", "/dashboard")

	key, _ := httplib.Key(app, "users", "login")
	docPath, _ := httplib.Path(app, "users", "login")
	navPath, _ := httplib.Path(app, "users", "login_nav")
	partialPath, _ := httplib.Path(app, "users", "login_partial")
	fmt.Println("key:", key)
	fmt.Println("doc:", docPath)
	fmt.Println("nav:", navPath)
	fmt.Println("partial:", partialPath)

	// Output:
	// key: GET /users/login
	// doc: /dashboard/users/login
	// nav: /nav/dashboard/users/login
	// partial: /partials/dashboard/users/login
}

func ExampleHTMLFragHandler() {
	app := &core.App{}
	_ = httplib.ProvideHTMLFragsPhase{}.Begin(app)

	_ = httplib.Register(app, "greeting", httplib.HTMLFragFunc(func(a *core.App, ctx context.Context) templ.Component {
		reqPath, _ := httplib.RequestPathFromContext(ctx)
		who, _ := a.GetItem[string]("who")
		return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
			_, err := fmt.Fprintf(w, "<p>hello %s from %s</p>", who, reqPath)
			return err
		})
	}))
	app.SetItem("lariv", "who")

	req := httptest.NewRequest(httplib.MethodGet, "/hi", nil)
	ctx := httplib.ContextWithApp(req.Context(), app)
	ctx = httplib.ContextWithRequestPath(ctx, req.URL.Path)
	rec := httptest.NewRecorder()
	httplib.HTMLFragHandler("greeting").ServeHTTP(rec, req.WithContext(ctx))

	fmt.Println(rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())

	// Output:
	// 200 text/html; charset=utf-8 <p>hello lariv from /hi</p>
}

func ExampleRegisterServeStartup() {
	app := &core.App{}
	httplib.RegisterServeStartup(app, func(*core.App) error {
		fmt.Println("startup 1")
		return nil
	})
	httplib.RegisterServeStartup(app, func(*core.App) error {
		fmt.Println("startup 2")
		return nil
	})

	_ = httplib.RunServeStartup(app)

	// Output:
	// startup 1
	// startup 2
}

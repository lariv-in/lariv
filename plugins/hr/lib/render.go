package lib

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func installFragments(app *core.App) error {
	if err := httplib.Register(app, fragments.FragDocument, httplib.HTMLFragFunc(renderDocument)); err != nil {
		return err
	}
	if err := httplib.Register(app, fragments.FragNav, httplib.HTMLFragFunc(renderNav)); err != nil {
		return err
	}
	if err := httplib.Register(app, fragments.FragBody, httplib.HTMLFragFunc(renderBody)); err != nil {
		return err
	}
	patchUserProfileFragment(app)
	return nil
}

func patchUserProfileFragment(app *core.App) {
	reg, err := httplib.FromApp(app)
	if err != nil {
		return
	}
	const userDetailFrag = "lariv.users.user_detail"
	orig, ok := reg[userDetailFrag]
	if !ok || orig == nil {
		return
	}
	reg[userDetailFrag] = httplib.HTMLFragFunc(func(a *core.App, ctx context.Context) templ.Component {
		base := orig.Render(a, ctx)
		if !isSelfProfileRequest(a, ctx) {
			return base
		}
		actor, ok := currentActor(a, ctx)
		if !ok {
			return base
		}
		pool, err := poolOf(a)
		if err != nil {
			return base
		}
		emp, found, err := employeeForUser(ctx, pool, actor.UserID)
		if err != nil || !found {
			return base
		}
		empComp := fragments.Detail(fragments.DetailView{
			Title:    "Employee details",
			Fields:   employeeDetailFields(emp),
			EditHref: routePath(a, nameSelfEmpEdit),
		})
		return templ.Join(base, empComp)
	})
}

func isSelfProfileRequest(app *core.App, ctx context.Context) bool {
	reqPath, ok := httplib.RequestPathFromContext(ctx)
	if !ok {
		return false
	}
	selfPath, err := httplib.Path(app, "users", "self")
	if err != nil || selfPath == "" {
		return false
	}
	return reqPath == selfPath ||
		reqPath == httplib.PartialPath(selfPath) ||
		reqPath == httplib.NavPath(selfPath)
}

func selfProfilePath(app *core.App) string {
	if p, err := httplib.Path(app, "users", "self"); err == nil && p != "" {
		return p
	}
	return "/users/self"
}

func renderDocument(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Shell(app, ctx, fragments.PageFrom(ctx)))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Nav(fragments.PageFrom(ctx)))
}

func renderBody(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Body(fragments.PageFrom(ctx)))
}

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, status int, page fragments.Page) {
	isPartial := httplib.IsPartial(r)
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if isPartial {
		name = fragments.FragBody
	}
	page.Modal = page.Modal && r.Method == http.MethodGet && isPartial
	req := r.WithContext(httplib.ContextWithApp(fragments.WithPage(r.Context(), page), app))
	if status == http.StatusOK {
		httplib.HTMLFragHandler(name).ServeHTTP(w, req)
		return
	}
	reg, err := httplib.FromApp(app)
	if err != nil {
		serverError(w, err)
		return
	}
	frag, ok := reg[name]
	if !ok || frag == nil {
		serverError(w, fmt.Errorf("html fragment %q is not registered", name))
		return
	}
	component := frag.Render(app, req.Context())
	if component == nil {
		serverError(w, fmt.Errorf("html fragment %q rendered a nil component", name))
		return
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

func serverError(w http.ResponseWriter, err error) {
	log.Printf("hr: %v", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

func statusFor(err error) int {
	var valErr *ValidationError
	var nfErr *NotFoundError
	var forbErr *ForbiddenError
	switch {
	case errors.As(err, &valErr):
		return http.StatusUnprocessableEntity
	case errors.As(err, &nfErr):
		return http.StatusNotFound
	case errors.As(err, &forbErr):
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}

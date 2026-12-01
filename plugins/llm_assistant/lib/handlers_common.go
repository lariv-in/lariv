package lib

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/llm_assistant/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const maxFormBytes = 10 << 20

func currentActor(app *core.App, r *http.Request) (usersLib.Actor, bool) {
	if app == nil {
		return usersLib.Actor{}, false
	}
	fn, ok := app.GetItem[func(context.Context) (int64, string, bool, bool)]("users", "current_user")
	if !ok || fn == nil {
		return usersLib.Actor{}, false
	}
	uid, role, su, signedIn := fn(r.Context())
	if !signedIn {
		return usersLib.Actor{}, false
	}
	return usersLib.Actor{UserID: uid, Role: role, Superuser: su}, true
}

func canMutateSkills(a usersLib.Actor) bool {
	return a.Superuser || a.Role == usersLib.RoleAdmin
}

func dbPool(app *core.App) (*pgxpool.Pool, error) {
	if app == nil {
		return nil, errors.New("app is nil")
	}
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("db.pg pool not found")
	}
	return pool, nil
}

func requestValues(r *http.Request) (url.Values, error) {
	if r.Method == httplib.MethodQuery {
		values, err := queryBody(r)
		if err != nil {
			return nil, err
		}
		for key, vals := range r.URL.Query() {
			if values.Get(key) == "" && len(vals) > 0 {
				values[key] = vals
			}
		}
		return values, nil
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return r.URL.Query(), nil
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil && r.Header.Get("Content-Type") != "" {
		return nil, err
	}
	if media == "multipart/form-data" {
		if err := r.ParseMultipartForm(maxFormBytes); err != nil {
			return nil, err
		}
		if r.MultipartForm == nil {
			return url.Values{}, nil
		}
		return r.MultipartForm.Value, nil
	}
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	return r.PostForm, nil
}

func queryBody(r *http.Request) (url.Values, error) {
	contentType := r.Header.Get("Content-Type")
	if contentType == "" {
		return url.Values{}, nil
	}
	media, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, err
	}
	switch media {
	case "multipart/form-data":
		boundary := params["boundary"]
		if boundary == "" {
			return nil, http.ErrMissingBoundary
		}
		reader := multipart.NewReader(io.LimitReader(r.Body, maxFormBytes+1), boundary)
		form, err := reader.ReadForm(maxFormBytes)
		if err != nil {
			return nil, err
		}
		return form.Value, nil
	case "application/x-www-form-urlencoded":
		body, err := io.ReadAll(io.LimitReader(r.Body, maxFormBytes+1))
		if err != nil {
			return nil, err
		}
		if len(body) > maxFormBytes {
			return nil, errors.New("query body is too large")
		}
		return url.ParseQuery(string(body))
	default:
		return url.Values{}, nil
	}
}

func installFragments(app *core.App) error {
	if err := httplib.Register(app, fragments.FragDocument, httplib.HTMLFragFunc(renderDocument)); err != nil {
		return err
	}
	if err := httplib.Register(app, fragments.FragNav, httplib.HTMLFragFunc(renderNav)); err != nil {
		return err
	}
	return httplib.Register(app, fragments.FragBody, httplib.HTMLFragFunc(renderBody))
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
	log.Printf("llm_assistant: %v", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

func routeHref(app *core.App, name string, values ...any) string {
	strs := make([]string, len(values))
	for i, v := range values {
		strs[i] = fmt.Sprint(v)
	}
	p, err := httplib.Path(app, routeOwner, name, strs...)
	if err != nil {
		return ""
	}
	return p
}

func skillBreadcrumbs(app *core.App, id int64, name, action string) []fragments.Breadcrumb {
	crumbs := []fragments.Breadcrumb{
		{Label: "Assistant", Href: routeHref(app, nameChat)},
		{Label: "Skills", Href: routeHref(app, nameSkills)},
	}
	action = strings.TrimSpace(action)
	label := strings.TrimSpace(name)
	if id > 0 && label == "" {
		label = "#" + strconv.FormatInt(id, 10)
	}
	if action == "" {
		if label != "" {
			crumbs = append(crumbs, fragments.Breadcrumb{Label: label})
		}
		return crumbs
	}
	if label != "" {
		crumb := fragments.Breadcrumb{Label: label}
		if id > 0 {
			crumb.Href = routeHref(app, nameSkillDetail, id)
		}
		crumbs = append(crumbs, crumb)
	}
	crumbs = append(crumbs, fragments.Breadcrumb{Label: action})
	return crumbs
}

func skillRecordMenus(app *core.App, actor usersLib.Actor, id int64, name string) []fragments.SidebarMenu {
	label := strings.TrimSpace(name)
	if label == "" {
		label = "#" + strconv.FormatInt(id, 10)
	}
	record := fragments.SidebarMenu{
		Title: "Skill: " + label,
		Items: []fragments.SidebarItem{{
			Label:  "Skill Details",
			Href:   routeHref(app, nameSkillDetail, id),
			Active: true,
		}},
	}
	return append([]fragments.SidebarMenu{record}, buildSidebarMenus(app, actor, "skills")...)
}

func buildSidebarMenus(app *core.App, actor usersLib.Actor, active string) []fragments.SidebarMenu {
	items := []fragments.SidebarItem{
		{Label: "History", Href: routeHref(app, nameHistory), Icon: "history", Active: active == "history"},
		{Label: "Skills", Href: routeHref(app, nameSkills), Icon: "wand", Active: active == "skills"},
	}
	if actor.Superuser {
		items = append(items,
			fragments.SidebarItem{Label: "Usage", Href: routeHref(app, nameUsage), Icon: "chart-bar", Active: active == "usage"},
			fragments.SidebarItem{Label: "Preferences", Href: routeHref(app, namePreferences), Icon: "settings", Active: active == "preferences"},
		)
	}
	return []fragments.SidebarMenu{{Title: "Assistant", Items: items}}
}

func parseIDParam(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.PathValue("id"))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

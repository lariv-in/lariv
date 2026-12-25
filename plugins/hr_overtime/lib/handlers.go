package lib

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_overtime/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const routeOwner = "hr_overtime"

var errPool = errors.New("pg pool not found")

func poolOf(app *core.App) (*pgxpool.Pool, error) {
	p, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || p == nil {
		return nil, errPool
	}
	return p, nil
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
	return fragments.Shell(app, ctx, fragments.PageFrom(ctx))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	return fragments.Nav(app, fragments.PageFrom(ctx))
}

func renderBody(_ *core.App, ctx context.Context) templ.Component {
	return fragments.Body(fragments.PageFrom(ctx))
}

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, status int, page fragments.Page) {
	isPartial := httplib.IsPartial(r)
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if isPartial {
		name = fragments.FragBody
	}
	// Preserve modal wrapping only on GET partial requests so 422 validation
	// responses replace the open <lariv-form> inline without nesting a modal.
	page.Modal = page.Modal && r.Method == http.MethodGet && isPartial
	if page.Menu == "" {
		page.Menu = overtimeMenu(r.URL.Path)
	}
	req := r.WithContext(httplib.ContextWithApp(fragments.WithPage(r.Context(), page), app))
	if status == http.StatusOK {
		httplib.HTMLFragHandler(name).ServeHTTP(w, req)
		return
	}
	reg, err := httplib.FromApp(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	frag, ok := reg[name]
	if !ok || frag == nil {
		http.Error(w, fmt.Sprintf("html fragment %q is not registered", name), http.StatusInternalServerError)
		return
	}
	comp := frag.Render(app, req.Context())
	if comp == nil {
		http.Error(w, "nil component", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := comp.Render(req.Context(), &buf); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func actorInfo(app *core.App, r *http.Request) (int64, bool) {
	actor, ok := hr.CurrentActor(app, r.Context())
	if !ok {
		return 0, false
	}
	return actor.UserID, actor.Superuser
}

// actorMayApprove reports whether actorID is a superuser or the direct manager
// recorded in hr.hr_employees for targetUserID.
func actorMayApprove(ctx context.Context, pool *pgxpool.Pool, actorID int64, isSuper bool, targetUserID int64) bool {
	if isSuper {
		return true
	}
	if actorID <= 0 {
		return false
	}
	var mgr *int64
	err := pool.QueryRow(ctx, `SELECT manager_id FROM hr.hr_employees WHERE user_id = $1 ORDER BY id LIMIT 1`, targetUserID).Scan(&mgr)
	if err != nil || mgr == nil {
		return false
	}
	return *mgr == actorID
}

func overtimeMenu(p string) string {
	p = strings.TrimPrefix(p, httplib.NavPrefix)
	p = strings.TrimPrefix(p, httplib.PartialPrefix)
	switch {
	case strings.Contains(p, "/approved"):
		return "overtime_approved_queue"
	case strings.Contains(p, "/rejected"):
		return "overtime_rejected_queue"
	case strings.Contains(p, "/payouts"):
		return "overtime_payouts"
	default:
		return "overtime_pending"
	}
}

func path(app *core.App, name string, id int64, extra ...string) string {
	args := append([]string{}, extra...)
	if id > 0 {
		args = append([]string{strconv.FormatInt(id, 10)}, args...)
	}
	p, _ := httplib.Path(app, routeOwner, name, args...)
	return p
}

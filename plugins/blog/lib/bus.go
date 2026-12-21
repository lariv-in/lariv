// Package lib implements the lariv.blog plugin: blog post and tag CRUD in the
// PostgreSQL schema "blog" (tables blog.blogs, blog.blog_tags, blog.p_blog_tags),
// Lucene search, pickers, safe Markdown preview, and dashboard administration routes.
//
// Consumed bus keys:
//
//	db.pg                  *pgxpool.Pool
//	migrations             *migration.Registry
//	routes                 route registry (via httplib)
//	html_frags             fragment registry (via httplib)
//	dashboard.apps         launchpad tile map
//	users.guards.auth      func(*core.App, http.Handler) http.Handler
//	users.current_user     func(context.Context) (id int64, role string, superuser, ok bool)
//	users.allowlists       via SetAllowlist / Allowed (type-only import)
//	users.select (route)   optional author picker href
//	users.user (route)     optional author detail link
//
// Published bus keys:
//
//	models.blog.post       *pgdb.Model for blog.blogs
//	models.blog.tag        *pgdb.Model for blog.blog_tags
//	migrations["blog"]     schema migration v1 (create_blog)
//	routes                 /dashboard/blog* routes (plus _partial and _nav variants)
//	html_frags             "lariv.blog.document", "lariv.blog.nav", "lariv.blog.body"
//	dashboard.apps.lariv.blog  Blog launchpad tile (superuser-only by default)
package lib

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	busNamespace = "blog"
	// AllowAccess gates all /dashboard/blog* routes. Empty allowlist means superuser-only.
	AllowAccess = "blog.access"
)

type (
	currentUserFunc = func(context.Context) (int64, string, bool, bool)
	guardMiddleware = func(*core.App, http.Handler) http.Handler
)

func dbPool(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("db.pg not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

func actorFromBus(app *core.App, ctx context.Context) (usersLib.Actor, bool) {
	fn, ok := app.GetItem[currentUserFunc]("users", "current_user")
	if !ok || fn == nil {
		return usersLib.Actor{}, false
	}
	id, role, superuser, ok := fn(ctx)
	if !ok {
		return usersLib.Actor{}, false
	}
	return usersLib.Actor{UserID: id, Role: role, Superuser: superuser}, true
}

func authGuard(app *core.App) guardMiddleware {
	mw, ok := app.GetItem[guardMiddleware]("users", "guards", "auth")
	if !ok || mw == nil {
		return func(_ *core.App, next http.Handler) http.Handler { return next }
	}
	return mw
}

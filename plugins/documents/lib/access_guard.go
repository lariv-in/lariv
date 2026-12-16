package lib

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// requestActor returns the signed-in actor. The route guard already rejects anonymous requests.
func requestActor(app *core.App, r *http.Request) usersLib.Actor {
	actor, _ := actorFromBus(app, r.Context())
	return actor
}

func forbidden(w http.ResponseWriter) {
	http.Error(w, ErrForbidden.Error(), http.StatusForbidden)
}

// requireAccess checks right on one item. It writes the 403 or 500 response itself and reports
// false. A missing item passes, so the handler's own not-found handling still runs.
func requireAccess(app *core.App, w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, kind accessKind, id int64, right Right) bool {
	access, err := getAccess(r.Context(), pool, kind, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			return true
		}
		serverError(w, err)
		return false
	}
	if !access.Allows(right, requestActor(app, r)) {
		forbidden(w)
		return false
	}
	return true
}

// requireAccessJSON is requireAccess for JSON endpoints.
func requireAccessJSON(app *core.App, w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, kind accessKind, id int64, right Right) bool {
	access, err := getAccess(r.Context(), pool, kind, id)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			return true
		}
		writeJSON(w, http.StatusInternalServerError, autosaveResponse{Error: "internal error"})
		return false
	}
	if !access.Allows(right, requestActor(app, r)) {
		writeJSON(w, http.StatusForbidden, autosaveResponse{Error: ErrForbidden.Error()})
		return false
	}
	return true
}

// templateUsable reports ErrForbidden when the actor may not use the template. A missing
// template passes, as the existing code treats it as no template.
func templateUsable(ctx context.Context, pool *pgxpool.Pool, actor usersLib.Actor, templateID *int64) error {
	if templateID == nil || *templateID <= 0 || pool == nil {
		return nil
	}
	access, err := getAccess(ctx, pool, kindTemplate, *templateID)
	if err != nil {
		if errors.As(err, &NotFoundError{}) {
			return nil
		}
		return err
	}
	return AuthorizeUse(access, actor)
}

// templateChangeUsable checks Use only when a document switches to a different template.
func templateChangeUsable(ctx context.Context, pool *pgxpool.Pool, actor usersLib.Actor, docID int64, templateID *int64) error {
	if templateID == nil {
		return nil
	}
	var current *int64
	_ = pool.QueryRow(ctx, `SELECT template_id FROM documents.documents WHERE id = $1`, docID).Scan(&current)
	if current != nil && *current == *templateID {
		return nil
	}
	return templateUsable(ctx, pool, actor, templateID)
}

// failAccess answers an access or lookup error: 403 for forbidden, 500 otherwise.
func failAccess(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrForbidden) {
		forbidden(w)
		return
	}
	serverError(w, err)
}

// grantNew makes the actor the owner of a new item, with the default bits for its kind.
func grantNew(ctx context.Context, pool *pgxpool.Pool, kind accessKind, id int64, actor usersLib.Actor) error {
	defaults, err := loadDefaultAccess(ctx, pool)
	if err != nil {
		return err
	}
	bits := defaults.Document
	if kind == kindTemplate {
		bits = defaults.Template
	}
	var owner *int64
	if actor.UserID > 0 {
		owner = &actor.UserID
	}
	return setAccess(ctx, pool, kind, id, newAccess(owner, actor.Role, bits))
}

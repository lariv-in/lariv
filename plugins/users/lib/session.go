package lib

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// Context keys populated by session middleware and WithActor.
const (
	// CtxUser is the effective user (*User).
	CtxUser = "$user"
	// CtxRole is the effective role name.
	CtxRole = "$role"
	// CtxTZ is the effective timezone.
	CtxTZ = "$tz"
	// CtxActualUser is the logged-in user (*User), before the effective-user cookie.
	CtxActualUser = "$actualUser"

	authCookie      = "auth-token"
	effectiveCookie = "effective-user"
)

var errUnauthenticated = errors.New("unauthenticated")

type sessionKey struct{}

// Session is the effective principal and the user who actually logged in.
type Session struct {
	Effective User
	Actual    User
}

// DefaultTimezone returns the configured [users].defaultTimezone from config.toml
// if set and valid, falling back to defaultTimezone ("Asia/Kolkata").
func DefaultTimezone(app *core.App) string {
	if app != nil {
		if cfg, ok := app.GetItem[*Config]("config", "users"); ok && cfg != nil {
			if tz := strings.TrimSpace(cfg.DefaultTimezone); tz != "" {
				if _, err := time.LoadLocation(tz); err == nil {
					return tz
				}
			}
		}
	}
	return defaultTimezone
}

// DefaultLocation returns the *time.Location for DefaultTimezone(app).
func DefaultLocation(app *core.App) *time.Location {
	tz := DefaultTimezone(app)
	if loc, err := time.LoadLocation(tz); err == nil {
		return loc
	}
	return time.UTC
}

// Location returns the requesting user's *time.Location from ctx, falling back
// to DefaultLocation(app) (configured via [users].defaultTimezone in config.toml).
func Location(app *core.App, ctx context.Context) *time.Location {
	if ctx != nil {
		if tz, _ := ctx.Value(CtxTZ).(string); tz != "" {
			if loc, err := time.LoadLocation(tz); err == nil {
				return loc
			}
		}
	}
	return DefaultLocation(app)
}

// LocationFromContext returns the requesting user's *time.Location from ctx,
// falling back to time.UTC when no app reference is available.
func LocationFromContext(ctx context.Context) *time.Location {
	if ctx != nil {
		if tz, _ := ctx.Value(CtxTZ).(string); tz != "" {
			if loc, err := time.LoadLocation(tz); err == nil {
				return loc
			}
		}
	}
	return time.UTC
}

func withSession(ctx context.Context, session Session) context.Context {
	return withSessionDefaultTZ(ctx, session, defaultTimezone)
}

// WithActor attaches an Actor as a Session on ctx when no session is already present,
// so background turns and Lua scripts carry the acting user into DB audit hooks.
// It is a no-op when actor.UserID <= 0 or ctx already holds a session. The fallback
// timezone written to CtxTZ is defaultTimezone ("Asia/Kolkata").
func WithActor(ctx context.Context, actor Actor) context.Context {
	if actor.UserID <= 0 {
		return ctx
	}
	if _, ok := CurrentUser(ctx); ok {
		return ctx
	}
	u := User{ID: actor.UserID, Role: actor.Role}
	return withSession(ctx, Session{Actual: u, Effective: u})
}

// withSessionDefaultTZ strips password secrets from both users before attaching
// the Session and its string-keyed context values (CtxUser, CtxRole, CtxTZ, CtxActualUser).
func withSessionDefaultTZ(ctx context.Context, session Session, fallbackTZ string) context.Context {
	session.Effective.Password = nil
	session.Effective.PasswordSalt = nil
	session.Actual.Password = nil
	session.Actual.PasswordSalt = nil
	stored := &session
	tz := stored.Effective.Timezone
	if tz == "" {
		tz = fallbackTZ
		if tz == "" {
			tz = defaultTimezone
		}
	}
	ctx = context.WithValue(ctx, sessionKey{}, stored)
	ctx = context.WithValue(ctx, CtxUser, &stored.Effective)
	ctx = context.WithValue(ctx, CtxRole, stored.Effective.Role)
	ctx = context.WithValue(ctx, CtxTZ, tz)
	ctx = context.WithValue(ctx, CtxActualUser, &stored.Actual)
	return ctx
}

func sessionFrom(ctx context.Context) (Session, bool) {
	session, ok := ctx.Value(sessionKey{}).(*Session)
	if !ok || session == nil || session.Effective.ID == 0 {
		return Session{}, false
	}
	return *session, true
}

// CurrentUser returns the effective user.
func CurrentUser(ctx context.Context) (User, bool) {
	session, ok := sessionFrom(ctx)
	if !ok {
		return User{}, false
	}
	return session.Effective, true
}

// ActualUser returns the logged-in user.
func ActualUser(ctx context.Context) (User, bool) {
	session, ok := sessionFrom(ctx)
	if !ok {
		return User{}, false
	}
	return session.Actual, true
}

func readSession(app *core.App, r *http.Request) (Session, error) {
	raw := cookieValue(r, authCookie)
	if raw == "" {
		return Session{}, errUnauthenticated
	}
	id, subject, err := parseToken(app, raw)
	if err != nil {
		return Session{}, errUnauthenticated
	}
	pool, err := database(app)
	if err != nil {
		return Session{}, err
	}
	user, err := getAuthUser(r.Context(), pool, app, id)
	if errors.Is(err, errNotFound) {
		return Session{}, errUnauthenticated
	}
	if err != nil {
		return Session{}, err
	}
	if !subjectsMatch(subject, tokenSubject(&user)) {
		return Session{}, errUnauthenticated
	}
	effective, err := resolveEffective(r.Context(), pool, app, user, r)
	if err != nil {
		return Session{}, err
	}
	return Session{Effective: effective, Actual: user}, nil
}

// resolveEffective applies the effective-user cookie only when the logged-in
// user is a superuser and the target exists and is not itself a superuser.
// Invalid or disallowed cookies silently fall back to actual.
func resolveEffective(ctx context.Context, pool *pgxpool.Pool, app *core.App, actual User, r *http.Request) (User, error) {
	if !IsSuperuser(app, actual.Role) {
		return actual, nil
	}
	raw := cookieValue(r, effectiveCookie)
	if raw == "" {
		return actual, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 || id == actual.ID {
		return actual, nil
	}
	user, err := getUser(ctx, pool, app, id)
	if errors.Is(err, errNotFound) {
		return actual, nil
	}
	if err != nil {
		return User{}, err
	}
	if IsSuperuser(app, user.Role) {
		return actual, nil
	}
	return user, nil
}

func canChangePassword(app *core.App, session Session, target int64) bool {
	return IsSuperuser(app, session.Effective.Role) || session.Effective.ID == target
}

// RequireAuth redirects anonymous requests (HTTP 303) to the login page and
// attaches the resolved Session and context keys for authenticated requests.
func RequireAuth(app *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, err := readSession(app, r)
		if errors.Is(err, errUnauthenticated) {
			redirectToLogin(app, w)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(withSessionDefaultTZ(r.Context(), session, DefaultTimezone(app))))
	})
}

// OptionalAuth attaches a session when the auth cookie is valid.
func OptionalAuth(app *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, err := readSession(app, r)
		if errors.Is(err, errUnauthenticated) {
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(withSessionDefaultTZ(r.Context(), session, DefaultTimezone(app))))
	})
}

// RequireRole wraps RequireAuth and allows a superuser, or a role named in the
// allowlist for the route name. An empty allowlist allows only a superuser.
// Unauthorized authenticated requests receive HTTP 401. The check runs at request time.
func RequireRole(app *core.App, name string, next http.Handler) http.Handler {
	return RequireAuth(app, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, ok := sessionFrom(r.Context())
		if !ok || !Allowed(app, name, session.Effective.Role) {
			writeDenied(app, w, r)
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// requireActualSuperuser checks session.Actual.Role rather than session.Effective.Role
// so a superuser who is currently impersonating a non-superuser can still switch back.
func requireActualSuperuser(app *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, err := readSession(app, r)
		if errors.Is(err, errUnauthenticated) {
			redirectToLogin(app, w)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		r = r.WithContext(withSessionDefaultTZ(r.Context(), session, DefaultTimezone(app)))
		if !IsSuperuser(app, session.Actual.Role) {
			writeDenied(app, w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func cookieValue(r *http.Request, name string) string {
	cookie, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func secureRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func setCookie(w http.ResponseWriter, r *http.Request, name, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secureRequest(r),
	})
}

func clearCookie(w http.ResponseWriter, r *http.Request, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secureRequest(r),
	})
}

func redirect(w http.ResponseWriter, location string) {
	w.Header().Set("Location", location)
	w.WriteHeader(http.StatusSeeOther)
}

// redirectToLogin sends the request to the login page.
func redirectToLogin(app *core.App, w http.ResponseWriter) {
	login, err := httplib.Path(app, routeOwner, nameLogin)
	if err != nil {
		serverError(w, err)
		return
	}
	redirect(w, login)
}

// redirectHome sends the request to the page users opens after login.
func redirectHome(app *core.App, w http.ResponseWriter) {
	home, err := homePath(app)
	if err != nil {
		serverError(w, err)
		return
	}
	redirect(w, home)
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("users: %v", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

package lib

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
)

// FindByIdentifierFunc looks up a user by email (when identifier contains "@")
// or by phone. found is false when no user matches.
type FindByIdentifierFunc = func(ctx context.Context, identifier string) (user User, found bool, err error)

// SetPasswordFunc replaces the password of user id and returns the updated user.
// The returned user carries the new password salt, which session tokens depend on.
type SetPasswordFunc = func(ctx context.Context, id int64, plain string) (User, error)

// IssueSessionFunc records a login for user and sets the auth cookie on w.
type IssueSessionFunc = func(w http.ResponseWriter, r *http.Request, user User) error

func findByIdentifierService(app *core.App) FindByIdentifierFunc {
	return func(ctx context.Context, identifier string) (User, bool, error) {
		identifier = strings.TrimSpace(identifier)
		if identifier == "" {
			return User{}, false, nil
		}
		pool, err := database(app)
		if err != nil {
			return User{}, false, err
		}
		var user User
		if strings.Contains(identifier, "@") {
			email, err := normalizeEmail(identifier)
			if err != nil || email == nil {
				return User{}, false, nil
			}
			user, err = findByEmail(ctx, pool, app, *email)
			return foundResult(user, err)
		}
		phone, err := normalizePhone(identifier)
		if err != nil || phone == "" {
			return User{}, false, nil
		}
		user, err = findAuthBy(ctx, pool, app, "phone", string(phone))
		return foundResult(user, err)
	}
}

// foundResult maps a store lookup error to the found flag. A missing row is not an error.
func foundResult(user User, err error) (User, bool, error) {
	if errors.Is(err, errNotFound) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, err
	}
	return user, true, nil
}

func setPasswordService(app *core.App) SetPasswordFunc {
	return func(ctx context.Context, id int64, plain string) (User, error) {
		if plain == "" {
			return User{}, errors.New("password is required")
		}
		pool, err := database(app)
		if err != nil {
			return User{}, err
		}
		hash, salt, err := newPassword(plain)
		if err != nil {
			return User{}, err
		}
		if err := setPassword(ctx, pool, app, id, hash, salt); err != nil {
			return User{}, err
		}
		return getAuthUser(ctx, pool, app, id)
	}
}

func issueSessionService(app *core.App) IssueSessionFunc {
	return func(w http.ResponseWriter, r *http.Request, user User) error {
		pool, err := database(app)
		if err != nil {
			return err
		}
		if err := touchLogin(r.Context(), pool, app, user.ID); err != nil {
			log.Printf("users: last login: %v", err)
		}
		raw, expires, err := signToken(app, &user, time.Now())
		if err != nil {
			return err
		}
		setCookie(w, r, authCookie, raw, expires)
		return nil
	}
}

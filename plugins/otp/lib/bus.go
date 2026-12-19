// Package lib implements the lariv.otp plugin, providing SMS (MSG91) and email
// (SMTP) one-time password login, password reset, superuser preferences, and a
// shared plain-text email bus service.
//
// The otp plugin reads and writes these bus entries. Consumers never import this package
// for behavior; only the users service types are imported for their signatures.
//
// Published by otp:
//
//	otp.cache                              *MemoryCache of pending OTP codes (Provide phase).
//	otp.services.send_email                SendEmailFunc: plain-text SMTP email using OTP
//	                                       preferences (Register phase).
//	users.login_links["lariv.otp.login_link"]
//	                                       "lariv.otp.login_link": the forgot-password link.
//	dashboard.apps.lariv.otp               dashboard.AppTile for the preferences page
//	                                       (empty Roles: visible to superusers only).
//	migrations["otp"]                      create_otp_preferences (v1).
//	routes                                 routes owned by "otp" under /otp/... (plus /nav/otp/...).
//	html_frags                             11 HTML fragments named "lariv.otp.*".
//
// Read by otp:
//
//	db.pg                                  *pgxpool.Pool.
//	users.guards.auth, users.guards.optional_auth, users.current_role
//	users.services.find_by_identifier, users.services.set_password, users.services.issue_session
//	users.home, users.login_links
//	dashboard.apps
package lib

import (
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

const cacheKey = "cache"

// SeedBus creates the empty OTP namespace and its code cache.
func SeedBus(app *core.App) {
	app.SetItem(newMemoryCache(), "otp", cacheKey)
}

func cacheFrom(app *core.App) (*MemoryCache, error) {
	cache, ok := app.GetItem[*MemoryCache]("otp", cacheKey)
	if !ok || cache == nil {
		return nil, errors.New("otp cache not found in the app bus")
	}
	return cache, nil
}

func dbPool(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("pg database pool not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

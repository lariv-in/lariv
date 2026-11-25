package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/otp/lib/fragments"
)

// installLoginLink adds the forgot-password link to the users login form. users renders
// every fragment name under users.login_links after the form.
func installLoginLink(app *core.App) error {
	links, ok := app.GetItem[*map[string]any]("users", "login_links")
	if !ok || links == nil {
		return errors.New("users login_links not found in the app bus; is lariv.users installed?")
	}
	(*links)[fragments.FragLoginLink] = fragments.FragLoginLink
	return nil
}

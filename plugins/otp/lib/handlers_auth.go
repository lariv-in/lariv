package lib

import (
	"context"
	"log"
	"net/http"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/otp/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	msgInternal        = "internal error. please try again later"
	msgSendFailed      = "failed to send OTP. please check configuration"
	msgPhoneRequired   = "phone number is required"
	msgPhoneNotFound   = "no user found with this phone number"
	msgEmailRequired   = "email address is required"
	msgEmailNotFound   = "no user found with this email"
	msgInvalidOTP      = "invalid OTP"
	msgUserNotFound    = "user not found"
	msgPasswordUpdate  = "could not update password. please try again"
	msgSessionFailed   = "Could not create session"
	msgNewPasswordReq  = "new password is required"
	msgConfirmPassword = "please confirm your new password"
	msgPasswordsDiffer = "passwords do not match"
)

// signedIn reports whether the request carries a valid session.
func signedIn(app *core.App, r *http.Request) (bool, error) {
	roleOf, err := usersCurrentRole(app)
	if err != nil {
		return false, err
	}
	_, _, ok := roleOf(r.Context())
	return ok, nil
}

// redirectIfSignedIn sends a signed-in visitor to the users home page. It reports whether it redirected.
func redirectIfSignedIn(app *core.App, w http.ResponseWriter, r *http.Request) bool {
	ok, err := signedIn(app, r)
	if err != nil {
		serverError(w, err)
		return true
	}
	if !ok {
		return false
	}
	home, err := usersHome(app)
	if err != nil {
		serverError(w, err)
		return true
	}
	redirect(w, home)
	return true
}

func redirectToLogin(app *core.App, w http.ResponseWriter) {
	login, err := usersLoginPath(app)
	if err != nil {
		serverError(w, err)
		return
	}
	redirect(w, login)
}

// findUser looks up a user by email or phone through the users bus service.
func findUser(ctx context.Context, app *core.App, identifier string) (usersLib.User, bool, error) {
	find, err := usersFindByIdentifier(app)
	if err != nil {
		return usersLib.User{}, false, err
	}
	return find(ctx, identifier)
}

func forgotPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, http.StatusOK, fragments.FragCard, pageState{
		Title: "Forgot Password",
		Main:  fragments.FragForgot,
	})
}

func phoneGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	if redirectIfSignedIn(app, w, r) {
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.FragCard, pageState{
		Title: "Login via SMS",
		Main:  fragments.FragPhoneRequest,
	})
}

// phonePost validates the phone number, finds the user, and sends an SMS code.
func phonePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	if redirectIfSignedIn(app, w, r) {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	identifier := strings.TrimSpace(r.PostForm.Get("identifier"))
	fail := func(msg string) {
		formError(app, w, r, pageState{
			Main:   fragments.FragPhoneRequest,
			Values: map[string]string{"identifier": identifier},
			Errors: map[string]string{"": msg},
		})
	}
	if identifier == "" {
		fail(msgPhoneRequired)
		return
	}
	user, found, err := findUser(r.Context(), app, identifier)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found || strings.Contains(identifier, "@") || user.Phone == "" {
		fail(msgPhoneNotFound)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	cache, err := cacheFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := sendSMSOTP(r.Context(), pool, cache, string(user.Phone)); err != nil {
		fail(msgSendFailed)
		return
	}
	href, err := verifyHref(app, string(user.Phone))
	if err != nil {
		serverError(w, err)
		return
	}
	redirect(w, href)
}

func emailGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	if redirectIfSignedIn(app, w, r) {
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.FragCard, pageState{
		Title: "Login via Email",
		Main:  fragments.FragEmailRequest,
	})
}

// emailPost validates the email address, finds the user, and sends an email code.
func emailPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	if redirectIfSignedIn(app, w, r) {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	identifier := strings.TrimSpace(r.PostForm.Get("identifier"))
	fail := func(msg string) {
		formError(app, w, r, pageState{
			Main:   fragments.FragEmailRequest,
			Values: map[string]string{"identifier": identifier},
			Errors: map[string]string{"": msg},
		})
	}
	if identifier == "" {
		fail(msgEmailRequired)
		return
	}
	user, found, err := findUser(r.Context(), app, identifier)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found || !strings.Contains(identifier, "@") || user.Email == nil {
		fail(msgEmailNotFound)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	cache, err := cacheFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := sendEmailOTP(r.Context(), pool, cache, *user.Email); err != nil {
		fail(msgSendFailed)
		return
	}
	href, err := verifyHref(app, *user.Email)
	if err != nil {
		serverError(w, err)
		return
	}
	redirect(w, href)
}

func verifyGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	identifier := strings.TrimSpace(r.URL.Query().Get("identifier"))
	if identifier == "" {
		redirectToLogin(app, w)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.FragCard, pageState{
		Title:  "Verify OTP",
		Main:   fragments.FragVerify,
		Values: map[string]string{"identifier": identifier},
	})
}

// verifyPost checks the code, optionally sets a new password, and logs the user in.
func verifyPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	identifier := strings.TrimSpace(r.URL.Query().Get("identifier"))
	if identifier == "" {
		redirectToLogin(app, w)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	otp := strings.TrimSpace(r.PostForm.Get("otp"))
	newPassword := strings.TrimSpace(r.PostForm.Get("new_password"))
	newPassword2 := strings.TrimSpace(r.PostForm.Get("new_password2"))

	errs := map[string]string{}
	if newPassword != "" || newPassword2 != "" {
		if newPassword == "" {
			errs["new_password"] = msgNewPasswordReq
		}
		if newPassword2 == "" {
			errs["new_password2"] = msgConfirmPassword
		} else if newPassword != "" && newPassword != newPassword2 {
			errs["new_password2"] = msgPasswordsDiffer
		}
	}
	if otp == "" {
		errs["otp"] = "OTP is required"
	} else if len(otp) != otpDigits {
		errs["otp"] = "OTP must be 6 digits"
	}

	rerender := func() {
		formError(app, w, r, pageState{
			Main:   fragments.FragVerify,
			Values: map[string]string{"identifier": identifier, "otp": otp},
			Errors: errs,
		})
	}
	if len(errs) > 0 {
		rerender()
		return
	}
	cache, err := cacheFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if !verifyOTP(cache, identifier, otp) {
		errs["otp"] = msgInvalidOTP
		rerender()
		return
	}
	user, found, err := findUser(r.Context(), app, identifier)
	if err != nil {
		log.Printf("otp: find user for verify: %v", err)
		errs[""] = msgInternal
		rerender()
		return
	}
	if !found {
		errs[""] = msgUserNotFound
		rerender()
		return
	}
	if newPassword != "" {
		setPassword, err := usersSetPassword(app)
		if err != nil {
			serverError(w, err)
			return
		}
		updated, err := setPassword(r.Context(), user.ID, newPassword)
		if err != nil {
			log.Printf("otp: set password for user %d: %v", user.ID, err)
			errs["new_password"] = msgPasswordUpdate
			rerender()
			return
		}
		user = updated
	}
	issue, err := usersIssueSession(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := issue(w, r, user); err != nil {
		log.Printf("otp: issue session for user %d: %v", user.ID, err)
		errs[""] = msgSessionFailed
		rerender()
		return
	}
	home, err := usersHome(app)
	if err != nil {
		serverError(w, err)
		return
	}
	redirect(w, home)
}

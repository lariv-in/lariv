package lib

import (
	"log"
	"net/http"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/otp/lib/fragments"
)

// prefsFields lists the form fields of the preferences page, in display order.
var prefsFields = []string{
	"msg91_auth_key",
	"sms_otp_template_id",
	"otp_template_id",
	"sms_otp_field_name",
	"sms_otp_extra_fields",
	"email_otp_template_string",
	"smtp_host",
	"smtp_port",
	"smtp_username",
	"smtp_password",
	"smtp_from",
}

// isSuperuser reports whether the effective user of the request is a superuser.
func isSuperuser(app *core.App, r *http.Request) (bool, error) {
	roleOf, err := usersCurrentRole(app)
	if err != nil {
		return false, err
	}
	_, superuser, ok := roleOf(r.Context())
	return ok && superuser, nil
}

func renderForbidden(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, http.StatusForbidden, fragments.FragCard, pageState{
		Title: "Unauthorized",
		Main:  fragments.FragForbidden,
	})
}

func prefsValues(prefs Preferences) map[string]string {
	return map[string]string{
		"msg91_auth_key":            prefs.MSG91AuthKey,
		"sms_otp_template_id":       prefs.SMSOTPTemplateID,
		"otp_template_id":           prefs.OTPTemplateID,
		"sms_otp_field_name":        prefs.SMSOTPFieldName,
		"sms_otp_extra_fields":      prefs.SMSOTPExtraFields,
		"email_otp_template_string": prefs.EmailOTPTemplateString,
		"smtp_host":                 prefs.SMTPHost,
		"smtp_port":                 prefs.SMTPPort,
		"smtp_username":             prefs.SMTPUsername,
		"smtp_password":             prefs.SMTPPassword,
		"smtp_from":                 prefs.SMTPFrom,
	}
}

func preferencesFromValues(values map[string]string) Preferences {
	return Preferences{
		MSG91AuthKey:           values["msg91_auth_key"],
		SMSOTPTemplateID:       values["sms_otp_template_id"],
		OTPTemplateID:          values["otp_template_id"],
		SMSOTPFieldName:        values["sms_otp_field_name"],
		SMSOTPExtraFields:      values["sms_otp_extra_fields"],
		EmailOTPTemplateString: values["email_otp_template_string"],
		SMTPHost:               values["smtp_host"],
		SMTPPort:               values["smtp_port"],
		SMTPUsername:           values["smtp_username"],
		SMTPPassword:           values["smtp_password"],
		SMTPFrom:               values["smtp_from"],
	}
}

// preferencesGet renders the singleton settings. Only a superuser may view it.
func preferencesGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	superuser, err := isSuperuser(app, r)
	if err != nil {
		serverError(w, err)
		return
	}
	if !superuser {
		renderForbidden(app, w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	prefs, err := loadPreferences(r.Context(), pool)
	if err != nil {
		serverError(w, err)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.FragDocument, pageState{
		Title:  "OTP Preferences",
		Main:   fragments.FragPreferences,
		Values: prefsValues(prefs),
	})
}

// preferencesPost saves the settings and redirects back to the page on success.
func preferencesPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	superuser, err := isSuperuser(app, r)
	if err != nil {
		serverError(w, err)
		return
	}
	if !superuser {
		renderForbidden(app, w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	values := map[string]string{}
	for _, field := range prefsFields {
		values[field] = r.PostForm.Get(field)
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := savePreferences(r.Context(), pool, preferencesFromValues(values)); err != nil {
		log.Printf("otp: save preferences: %v", err)
		formError(app, w, r, pageState{
			Main:   fragments.FragPreferences,
			Values: values,
			Errors: map[string]string{"": "could not save preferences. please try again"},
		})
		return
	}
	href, err := routePath(app, namePrefsGet)
	if err != nil {
		serverError(w, err)
		return
	}
	redirect(w, href)
}

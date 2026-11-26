package lib

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/otp/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	testPhone = "+919876543210"
	testEmail = "asha@example.com"
)

func testFakeUsers() *fakeUsers {
	email := testEmail
	user := usersLib.User{ID: 7, Name: "Asha", Phone: testPhone, Email: &email}
	return &fakeUsers{
		byPhone: map[string]usersLib.User{testPhone: user},
		byEmail: map[string]usersLib.User{testEmail: user},
	}
}

// serveFragment renders the html fragment name on app, the way the http server does.
func serveFragment(app *core.App, name string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(httplib.ContextWithApp(req.Context(), app))
	rec := httptest.NewRecorder()
	httplib.HTMLFragHandler(name).ServeHTTP(rec, req)
	return rec
}

// The OTP sidebar has one menu, for the preferences page, and it does not reuse the users sidebar.
func TestPreferencesSidebarHasOnlyPreferencesMenu(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	body := serveFragment(app, fragments.FragSidebar).Body.String()
	want := `<lariv-sidebar-menu title="OTP Preferences"><lariv-sidebar-menu-item href="` + pathOf(t, app, namePrefsGet) + `" active>Preferences</lariv-sidebar-menu-item></lariv-sidebar-menu>`
	if body != want {
		t.Fatalf("OTP sidebar = %s, want %s", body, want)
	}
}

func TestRoutesAreRegistered(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		t.Fatal("routes missing")
	}
	for _, spec := range otpRoutes {
		key, err := httplib.Key(app, routeOwner, spec.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := (*routes)[key]; !ok {
			t.Fatalf("route %s not registered", key)
		}
	}
}

func TestLoginLinkIsInstalledOnUsersLogin(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	links, _ := app.GetItem[*map[string]any]("users", "login_links")
	if (*links)[fragments.FragLoginLink] != fragments.FragLoginLink {
		t.Fatalf("login link not installed: %#v", *links)
	}
}

func TestDashboardTileIsInstalled(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	apps, _ := app.GetItem[*map[string]any]("dashboard", "apps")
	tile, ok := (*apps)["lariv.otp"].(dashboard.AppTile)
	if !ok {
		t.Fatalf("tile lariv.otp missing or wrong type: %#v", (*apps)["lariv.otp"])
	}
	if key, _ := httplib.Key(app, routeOwner, namePrefsGet); tile.Route != key || tile.Type != dashboard.PluginTypeApp {
		t.Fatalf("tile = %#v", tile)
	}
}

func TestPreferencesRedirectsAnonymousToLogin(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	rec := doRequest(handlerFor(t, app, namePrefsGet), http.MethodGet, pathOf(t, app, namePrefsGet), "", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != testLoginPath {
		t.Fatalf("anonymous preferences: status %d location %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestPreferencesForbiddenForNonSuperuser(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	rec := doRequest(handlerFor(t, app, namePrefsGet), http.MethodGet, pathOf(t, app, namePrefsGet), "admin", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("admin preferences: status %d, want 403", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "You do not have access to this page.") {
		t.Fatalf("forbidden body missing message: %s", rec.Body.String())
	}
}

func TestForgotPageLinksToRecoveryRoutes(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	rec := doRequest(handlerFor(t, app, nameForgot), http.MethodGet, pathOf(t, app, nameForgot), "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("forgot page: status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`href="/otp/login/email"`, `href="/otp/login/sms"`, `href="/users/login"`, "<lariv-layout-card"} {
		if !strings.Contains(body, want) {
			t.Fatalf("forgot page missing %s", want)
		}
	}
	assertNoSVG(t, body)
}

func TestVerifyGetWithoutIdentifierRedirects(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	rec := doRequest(handlerFor(t, app, nameVerifyGet), http.MethodGet, pathOf(t, app, nameVerifyGet), "", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != testLoginPath {
		t.Fatalf("verify without identifier: status %d location %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestVerifyGetRendersForm(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	target := pathOf(t, app, nameVerifyGet) + "?identifier=" + url.QueryEscape(testPhone)
	rec := doRequest(handlerFor(t, app, nameVerifyGet), http.MethodGet, target, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("verify page: status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`name="otp"`, `name="new_password"`, `name="new_password2"`, "/otp/verify?identifier="} {
		if !strings.Contains(body, want) {
			t.Fatalf("verify page missing %s", want)
		}
	}
	assertNoSVG(t, body)
}

func TestLoginLinkFragmentRenders(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	rec := serveFragment(app, fragments.FragLoginLink)
	body := rec.Body.String()
	if !strings.Contains(body, "<lariv-button-link") || !strings.Contains(body, `href="/otp/forgot-password"`) {
		t.Fatalf("login link markup = %s", body)
	}
	assertNoSVG(t, body)
}

func TestPhonePostRejectsUnknownNumber(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	rec := doRequest(handlerFor(t, app, namePhonePost), http.MethodPost, pathOf(t, app, namePhonePost), "", url.Values{"identifier": {"+919000000000"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown phone: status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "no user found with this phone number") {
		t.Fatalf("missing error: %s", rec.Body.String())
	}
}

func TestPhonePostRejectsEmailIdentifier(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	rec := doRequest(handlerFor(t, app, namePhonePost), http.MethodPost, pathOf(t, app, namePhonePost), "", url.Values{"identifier": {testEmail}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("email on phone form: status %d", rec.Code)
	}
}

func TestEmailPostRejectsUnknownEmail(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	rec := doRequest(handlerFor(t, app, nameEmailPost), http.MethodPost, pathOf(t, app, nameEmailPost), "", url.Values{"identifier": {"nobody@example.com"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "no user found with this email") {
		t.Fatalf("unknown email: status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestPhoneGetRedirectsSignedInUsersHome(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	rec := doRequest(handlerFor(t, app, namePhoneGet), http.MethodGet, pathOf(t, app, namePhoneGet), "admin", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/users" {
		t.Fatalf("signed-in phone page: status %d location %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestVerifyPostLogsInWithValidCode(t *testing.T) {
	fake := testFakeUsers()
	app := newTestApp(t, fake)
	cache, _ := cacheFrom(app)
	storeOTPPhone(cache, testPhone, "123456")

	target := pathOf(t, app, nameVerifyGet) + "?identifier=" + url.QueryEscape(testPhone)
	rec := doRequest(handlerFor(t, app, nameVerifyPost), http.MethodPost, target, "", url.Values{"otp": {"123456"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/users" {
		t.Fatalf("valid code: status %d location %q body %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if len(fake.sessionsFor) != 1 || fake.sessionsFor[0] != 7 {
		t.Fatalf("session issued for %v", fake.sessionsFor)
	}
	if len(rec.Result().Cookies()) == 0 {
		t.Fatal("auth cookie not set")
	}
}

func TestVerifyPostRejectsWrongCode(t *testing.T) {
	fake := testFakeUsers()
	app := newTestApp(t, fake)
	cache, _ := cacheFrom(app)
	storeOTPPhone(cache, testPhone, "123456")

	target := pathOf(t, app, nameVerifyGet) + "?identifier=" + url.QueryEscape(testPhone)
	rec := doRequest(handlerFor(t, app, nameVerifyPost), http.MethodPost, target, "", url.Values{"otp": {"000000"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "invalid OTP") {
		t.Fatalf("wrong code: status %d body %s", rec.Code, rec.Body.String())
	}
	if len(fake.sessionsFor) != 0 {
		t.Fatal("session issued for wrong code")
	}
}

func TestVerifyPostValidatesOTPLength(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	target := pathOf(t, app, nameVerifyGet) + "?identifier=" + url.QueryEscape(testPhone)
	rec := doRequest(handlerFor(t, app, nameVerifyPost), http.MethodPost, target, "", url.Values{"otp": {"12345"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "OTP must be 6 digits") {
		t.Fatalf("short code: status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestVerifyPostRejectsMismatchedPasswords(t *testing.T) {
	fake := testFakeUsers()
	app := newTestApp(t, fake)
	cache, _ := cacheFrom(app)
	storeOTPPhone(cache, testPhone, "123456")

	target := pathOf(t, app, nameVerifyGet) + "?identifier=" + url.QueryEscape(testPhone)
	rec := doRequest(handlerFor(t, app, nameVerifyPost), http.MethodPost, target, "", url.Values{
		"otp":           {"123456"},
		"new_password":  {"one-password"},
		"new_password2": {"two-password"},
	})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "passwords do not match") {
		t.Fatalf("mismatch: status %d body %s", rec.Code, rec.Body.String())
	}
	if len(fake.passwordSet) != 0 || len(fake.sessionsFor) != 0 {
		t.Fatal("password changed or session issued on validation failure")
	}
}

func TestVerifyPostSetsPasswordBeforeLogin(t *testing.T) {
	fake := testFakeUsers()
	app := newTestApp(t, fake)
	cache, _ := cacheFrom(app)
	storeOTPPhone(cache, testPhone, "123456")

	target := pathOf(t, app, nameVerifyGet) + "?identifier=" + url.QueryEscape(testPhone)
	rec := doRequest(handlerFor(t, app, nameVerifyPost), http.MethodPost, target, "", url.Values{
		"otp":           {"123456"},
		"new_password":  {"fresh-secret"},
		"new_password2": {"fresh-secret"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("reset: status %d body %s", rec.Code, rec.Body.String())
	}
	if len(fake.passwordSet) != 1 || fake.passwordSet[0] != "fresh-secret" {
		t.Fatalf("passwords set = %v", fake.passwordSet)
	}
	if len(fake.sessionsFor) != 1 {
		t.Fatalf("sessions issued = %v", fake.sessionsFor)
	}
}

func TestVerifyCodeCannotBeReplayed(t *testing.T) {
	app := newTestApp(t, testFakeUsers())
	cache, _ := cacheFrom(app)
	storeOTPPhone(cache, testPhone, "123456")
	target := pathOf(t, app, nameVerifyGet) + "?identifier=" + url.QueryEscape(testPhone)
	handler := handlerFor(t, app, nameVerifyPost)
	first := doRequest(handler, http.MethodPost, target, "", url.Values{"otp": {"123456"}})
	if first.Code != http.StatusSeeOther {
		t.Fatalf("first use: status %d", first.Code)
	}
	second := doRequest(handler, http.MethodPost, target, "", url.Values{"otp": {"123456"}})
	if second.Code != http.StatusUnprocessableEntity || !strings.Contains(second.Body.String(), "invalid OTP") {
		t.Fatalf("replay: status %d body %s", second.Code, second.Body.String())
	}
}

func assertNoSVG(t *testing.T, body string) {
	t.Helper()
	if strings.Contains(strings.ToLower(body), "<svg") {
		t.Fatal("rendered markup contains inline <svg>; use <lariv-icon>")
	}
}

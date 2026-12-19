package lib

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	"github.com/lariv-in/lariv/plugins/users/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func listUsersPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	query, err := readListQuery(r)
	if err != nil {
		serverError(w, err)
		return
	}
	session, ok := sessionFrom(r.Context())
	if !ok {
		redirectToLogin(app, w)
		return
	}
	links, err := resolveLinks(app, 0)
	if err != nil {
		serverError(w, err)
		return
	}
	pool, err := database(app)
	if err != nil {
		serverError(w, err)
		return
	}
	showLast := IsSuperuser(app, session.Effective.Role)
	users, total, err := listUsers(r.Context(), pool, app, query.filter(showLast))
	if errors.Is(err, errInvalidSearch) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	view := listView{
		Query:         query,
		Users:         users,
		Total:         total,
		ShowLastLogin: showLast,
		Timezone:      session.Effective.Timezone,
		Path:          links.Users,
	}
	state := pageState{Title: "Users", Crumbs: listCrumbs(links), Main: fragments.FragListForm, List: view}
	switch {
	case r.Method == httplib.MethodQuery:
		renderPage(app, w, r, http.StatusOK, fragments.FragListForm, state)
	case !wantsDocument(r):
		renderPage(app, w, r, http.StatusOK, fragments.FragListTable, state)
	default:
		renderPage(app, w, r, http.StatusOK, fragments.FragDocument, state)
	}
}

func selectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPicker(app, w, r, nameSelect, false)
}

func createUserPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	session, ok := sessionFrom(r.Context())
	if !ok {
		redirectToLogin(app, w)
		return
	}
	links, err := resolveLinks(app, 0)
	if err != nil {
		serverError(w, err)
		return
	}
	form := userForm{Timezone: DefaultTimezone(app), Role: RoleUnassigned}
	// A create opened from a picker keeps its for query, to hand the new user back to the picker.
	action := webcomponents.WithFor(links.Users, r)
	if r.Method == http.MethodGet {
		state := userFormState(form, "POST", action, "New user", "Create", "").withCrumbs(newUserCrumbs(links))
		if wantsDocument(r) {
			state.Title = "New user"
			renderPage(app, w, r, http.StatusOK, fragments.FragDocument, state)
			return
		}
		state.Inner = fragments.FragUserForm
		renderPage(app, w, r, http.StatusOK, fragments.FragModal, state)
		return
	}
	parsed, err := readUserForm(r)
	if err != nil {
		serverError(w, err)
		return
	}
	form = parsed
	email := validateUserForm(app, &form, false, session.Actual.Role, "")
	if !form.ok() {
		formResponse(app, w, r, http.StatusUnprocessableEntity, "New user", userFormState(form, "POST", action, "New user", "Create", "").withCrumbs(newUserCrumbs(links)))
		return
	}
	pool, err := database(app)
	if err != nil {
		serverError(w, err)
		return
	}
	id, err := insertUser(r.Context(), pool, app, newUser{
		Name:     form.Name,
		Email:    email,
		Phone:    pgdb.PhoneNumber(form.Phone),
		Role:     form.Role,
		Timezone: form.Timezone,
	})
	if writeConflict(app, w, r, &form, err, userFormState(form, "POST", action, "New user", "Create", "").withCrumbs(newUserCrumbs(links))) {
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	if webcomponents.RespondFkeyCreatedRequest(w, r, strconv.FormatInt(id, 10), form.Name, nil) {
		return
	}
	created, err := userHref(app, id)
	if err != nil {
		serverError(w, err)
		return
	}
	redirect(w, created)
}

func userDetail(app *core.App, w http.ResponseWriter, r *http.Request) {
	session, user, ok := loadOwnedPage(app, w, r)
	if !ok {
		return
	}
	links, err := resolveLinks(app, user.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	showLast := IsSuperuser(app, session.Effective.Role)
	state := detailState(user, showLast, session.Effective.Timezone, links.UserEdit, links.UserPassword, user.Name, fragments.FragDetailNav, links.User).withCrumbs(userCrumbs(links, user))
	if wantsDocument(r) {
		renderPage(app, w, r, http.StatusOK, fragments.FragDocument, state)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.FragUserDetail, state)
}

func editUserPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	session, user, ok := loadOwnedPage(app, w, r)
	if !ok {
		return
	}
	links, err := resolveLinks(app, user.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	form := formFromUser(user)
	action := links.User
	if r.Method == http.MethodGet {
		if wantsDocument(r) {
			redirect(w, action)
			return
		}
		state := userFormState(form, "PUT", action, "Edit", "Save", action)
		state.Inner = fragments.FragUserForm
		renderPage(app, w, r, http.StatusOK, fragments.FragModal, state)
		return
	}
	parsed, err := readUserForm(r)
	if err != nil {
		serverError(w, err)
		return
	}
	form = parsed
	email := validateUserForm(app, &form, false, session.Actual.Role, user.Role)
	if !form.ok() {
		formResponse(app, w, r, http.StatusUnprocessableEntity, "Edit", userFormState(form, "PUT", action, "Edit", "Save", action).withCrumbs(editUserCrumbs(links, user)))
		return
	}
	pool, err := database(app)
	if err != nil {
		serverError(w, err)
		return
	}
	err = updateUser(r.Context(), pool, app, user.ID, userPatch{
		Name: form.Name, Email: email, Phone: pgdb.PhoneNumber(form.Phone), Timezone: form.Timezone, Role: form.Role, SetRole: true,
	})
	if writeConflict(app, w, r, &form, err, userFormState(form, "PUT", action, "Edit", "Save", action).withCrumbs(editUserCrumbs(links, user))) {
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	redirect(w, action)
}

func deleteUserPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	_, user, ok := loadOwnedPage(app, w, r)
	if !ok {
		return
	}
	pool, err := database(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := deleteUser(r.Context(), pool, app, user.ID); err != nil {
		if errors.Is(err, errNotFound) {
			http.NotFound(w, r)
			return
		}
		serverError(w, err)
		return
	}
	links, err := resolveLinks(app, 0)
	if err != nil {
		serverError(w, err)
		return
	}
	redirect(w, links.Users)
}

func userUsername(u User) string {
	if u.Email != nil && *u.Email != "" {
		return *u.Email
	}
	return ""
}

func passwordPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	changePassword(app, w, r, false)
}

func selfPasswordPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	changePassword(app, w, r, true)
}

func changePassword(app *core.App, w http.ResponseWriter, r *http.Request, self bool) {
	session, ok := sessionFrom(r.Context())
	if !ok {
		redirectToLogin(app, w)
		return
	}
	target := session.Effective
	if !self {
		id, err := pathID(r)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !canChangePassword(app, session, id) {
			writeDenied(app, w, r)
			return
		}
		pool, err := database(app)
		if err != nil {
			serverError(w, err)
			return
		}
		target, err = getUser(r.Context(), pool, app, id)
		if errors.Is(err, errNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
	}
	links, err := resolveLinks(app, target.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	action, back, crumbs := links.SelfPassword, links.Self, selfPasswordCrumbs(links)
	if !self {
		action, back, crumbs = links.UserPassword, links.User, userPasswordCrumbs(links, target)
	}
	if r.Method == http.MethodGet {
		if wantsDocument(r) {
			redirect(w, back)
			return
		}
		state := passwordState(action, userUsername(target), nil)
		state.Inner = fragments.FragPasswordForm
		renderPage(app, w, r, http.StatusOK, fragments.FragModal, state)
		return
	}
	values, err := requestValues(r)
	if err != nil {
		serverError(w, err)
		return
	}
	errs := validatePasswordForm(values.Get("new_password"), values.Get("confirm_password"))
	if len(errs) > 0 {
		formResponse(app, w, r, http.StatusUnprocessableEntity, "Change password", passwordState(action, userUsername(target), errs).withCrumbs(crumbs))
		return
	}
	hash, salt, err := newPassword(values.Get("new_password"))
	if err != nil {
		serverError(w, err)
		return
	}
	pool, err := database(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := setPassword(r.Context(), pool, app, target.ID, hash, salt); err != nil {
		serverError(w, err)
		return
	}
	redirect(w, back)
}

func selfPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	session, ok := sessionFrom(r.Context())
	if !ok {
		redirectToLogin(app, w)
		return
	}
	user := session.Effective
	links, err := resolveLinks(app, user.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	if (r.URL.Path == links.SelfEdit || r.URL.Path == "/partials"+links.SelfEdit) && r.Method == http.MethodGet {
		form := formFromUser(user)
		form.Self = true
		if wantsDocument(r) {
			redirect(w, links.Self)
			return
		}
		state := userFormState(form, "PUT", links.Self, "Edit", "Save", "")
		state.Inner = fragments.FragUserForm
		renderPage(app, w, r, http.StatusOK, fragments.FragModal, state)
		return
	}
	if r.Method == http.MethodPut {
		parsed, err := readUserForm(r)
		if err != nil {
			serverError(w, err)
			return
		}
		form := parsed
		email := validateUserForm(app, &form, true, session.Actual.Role, user.Role)
		if !form.ok() {
			formResponse(app, w, r, http.StatusUnprocessableEntity, "Profile", userFormState(form, "PUT", links.Self, "Edit", "Save", "").withCrumbs(profileEditCrumbs(links)))
			return
		}
		pool, err := database(app)
		if err != nil {
			serverError(w, err)
			return
		}
		err = updateUser(r.Context(), pool, app, user.ID, userPatch{
			Name: form.Name, Email: email, Phone: pgdb.PhoneNumber(form.Phone), Timezone: form.Timezone,
		})
		if writeConflict(app, w, r, &form, err, userFormState(form, "PUT", links.Self, "Edit", "Save", "").withCrumbs(profileEditCrumbs(links))) {
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		redirect(w, links.Self)
		return
	}
	showLast := IsSuperuser(app, session.Effective.Role)
	state := detailState(user, showLast, session.Effective.Timezone, links.SelfEdit, links.SelfPassword, "Profile", fragments.FragSelfNav, links.Self).withCrumbs(profileCrumbs(links))
	if wantsDocument(r) {
		renderPage(app, w, r, http.StatusOK, fragments.FragDocument, state)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.FragUserDetail, state)
}

func loginPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		renderPage(app, w, r, http.StatusOK, fragments.FragCard, pageState{Title: "Log in", Main: fragments.FragLoginForm})
		return
	}
	values, err := requestValues(r)
	if err != nil {
		serverError(w, err)
		return
	}
	errs := map[string]string{}
	email, emailErr := normalizeEmail(values.Get("email"))
	if emailErr != nil || email == nil {
		errs["email"] = "Enter a valid email."
	}
	password := values.Get("password")
	if password == "" {
		errs["password"] = "Password is required."
	}
	if len(errs) > 0 {
		shown := ""
		if email != nil {
			shown = *email
		} else {
			shown = strings.TrimSpace(values.Get("email"))
		}
		formResponse(app, w, r, http.StatusUnprocessableEntity, "Log in", pageState{
			Main: fragments.FragLoginForm,
			Form: userForm{Email: shown, Errors: errs},
		})
		return
	}
	pool, err := database(app)
	if err != nil {
		serverError(w, err)
		return
	}
	user, err := findByEmail(r.Context(), pool, app, *email)
	if errors.Is(err, errNotFound) || (err == nil && !checkPassword(user.Password, user.PasswordSalt, password)) {
		formResponse(app, w, r, http.StatusUnprocessableEntity, "Log in", pageState{
			Main: fragments.FragLoginForm,
			Form: userForm{Email: *email, Errors: map[string]string{"": "Invalid email or password."}},
		})
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	if err := touchLogin(r.Context(), pool, app, user.ID); err != nil {
		log.Printf("users: last login: %v", err)
	}
	raw, expires, err := signToken(app, &user, time.Now())
	if err != nil {
		serverError(w, err)
		return
	}
	setCookie(w, r, authCookie, raw, expires)
	redirectHome(app, w)
}

func logoutPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	clearCookie(w, r, authCookie)
	clearCookie(w, r, effectiveCookie)
	redirectToLogin(app, w)
}

func unauthenticatedPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	state := pageState{Title: "Log in", Main: fragments.FragUnauthenticated}
	if wantsDocument(r) {
		renderPage(app, w, r, http.StatusOK, fragments.FragDocument, state)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.FragUnauthenticated, state)
}

func effectivePage(app *core.App, w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		setEffective(app, w, r)
	case http.MethodDelete:
		clearCookie(w, r, effectiveCookie)
		redirectHome(app, w)
	default:
		renderPicker(app, w, r, nameEffective, true)
	}
}

// setEffective sets or clears the effective-user impersonation cookie. Only an
// actual superuser may call it, and superuser accounts cannot be targeted.
func setEffective(app *core.App, w http.ResponseWriter, r *http.Request) {
	session, ok := sessionFrom(r.Context())
	if !ok || !IsSuperuser(app, session.Actual.Role) {
		writeDenied(app, w, r)
		return
	}
	values, err := requestValues(r)
	if err != nil {
		serverError(w, err)
		return
	}
	raw := strings.TrimSpace(values.Get("effective_user"))
	if raw == "" || raw == strconv.FormatInt(session.Actual.ID, 10) {
		clearCookie(w, r, effectiveCookie)
		redirectHome(app, w)
		return
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	pool, err := database(app)
	if err != nil {
		serverError(w, err)
		return
	}
	user, err := getUser(r.Context(), pool, app, id)
	if errors.Is(err, errNotFound) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	if IsSuperuser(app, user.Role) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	setCookie(w, r, effectiveCookie, strconv.FormatInt(id, 10), time.Now().Add(tokenTTL))
	redirectHome(app, w)
}

// renderPicker renders the user list as a picker. name is the route the picker posts to.
func renderPicker(app *core.App, w http.ResponseWriter, r *http.Request, name string, effective bool) {
	query, err := readListQuery(r)
	if err != nil {
		serverError(w, err)
		return
	}
	session, ok := sessionFrom(r.Context())
	if !ok {
		redirectToLogin(app, w)
		return
	}
	path, err := httplib.Path(app, routeOwner, name)
	if err != nil {
		serverError(w, err)
		return
	}
	links, err := resolveLinks(app, 0)
	if err != nil {
		serverError(w, err)
		return
	}
	pool, err := database(app)
	if err != nil {
		serverError(w, err)
		return
	}
	filter := query.filter(false)
	filter.Phone = ""
	filter.ExcludeSuperuser = effective
	users, total, err := listUsers(r.Context(), pool, app, filter)
	if errors.Is(err, errInvalidSearch) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	view := listView{
		Query:  query,
		Users:  users,
		Total:  total,
		Path:   path,
		Picker: true,
		// The Myself shortcut belongs to the first page only.
		ShowMyself: effective && query.Page <= 1,
		MyselfID:   session.Actual.ID,
	}
	state := pageState{Title: "Users", Crumbs: listCrumbs(links), Main: fragments.FragListForm, List: view}
	switch {
	case r.Method == httplib.MethodQuery:
		renderPage(app, w, r, http.StatusOK, fragments.FragListForm, state)
	case !wantsDocument(r):
		renderPage(app, w, r, http.StatusOK, fragments.FragPicker, state)
	default:
		renderPage(app, w, r, http.StatusOK, fragments.FragDocument, state)
	}
}

func loadOwnedPage(app *core.App, w http.ResponseWriter, r *http.Request) (Session, User, bool) {
	session, ok := sessionFrom(r.Context())
	if !ok {
		redirectToLogin(app, w)
		return Session{}, User{}, false
	}
	id, err := pathID(r)
	if err != nil {
		http.NotFound(w, r)
		return Session{}, User{}, false
	}
	pool, err := database(app)
	if err != nil {
		serverError(w, err)
		return Session{}, User{}, false
	}
	user, err := getUser(r.Context(), pool, app, id)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return Session{}, User{}, false
	}
	if err != nil {
		serverError(w, err)
		return Session{}, User{}, false
	}
	return session, user, true
}

func formFromUser(user User) userForm {
	return userForm{
		Name:     user.Name,
		Email:    emailText(user.Email),
		Phone:    string(user.Phone),
		Timezone: user.Timezone,
		Role:     user.Role,
		Errors:   map[string]string{},
	}
}

// writeConflict maps a database unique-constraint error to a 422 form response
// attached to the offending field ("phone" or "email"). Returns true if handled.
func writeConflict(app *core.App, w http.ResponseWriter, r *http.Request, form *userForm, err error, state pageState) bool {
	var conflict *conflictError
	if !errors.As(err, &conflict) {
		return false
	}
	if form.Errors == nil {
		form.Errors = map[string]string{}
	}
	form.Errors[conflictField(conflict)] = "That value is already in use."
	state.Form = *form
	formResponse(app, w, r, http.StatusUnprocessableEntity, state.FormTitle, state)
	return true
}

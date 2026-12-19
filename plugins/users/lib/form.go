package lib

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const maxFormBytes = 10 << 20

type listQuery struct {
	// Q is the Lucene expression from the table filter input.
	Q string
	// Name, Email, and Phone are plain contains filters used by the picker.
	Name    string
	Email   string
	Phone   string
	Sort    string
	For     string
	Multi   bool
	Columns string
	Page    int
	// PageSize is the rows per page, always one of the table control's choices.
	PageSize int
}

func (q listQuery) filter(showLastLogin bool) listFilter {
	_, enabled, _ := webcomponents.ParseColumns(q.Columns, userColumnSpecs(showLastLogin))
	return listFilter{
		Query:          q.Q,
		Name:           q.Name,
		Email:          q.Email,
		Phone:          q.Phone,
		Sort:           q.Sort,
		Page:           q.Page,
		PageSize:       q.PageSize,
		ShowLastLogin:  showLastLogin,
		EnabledColumns: enabled,
	}
}

func (q listQuery) values(sort string, page int) url.Values {
	values := url.Values{}
	if q.Q != "" {
		values.Set("q", q.Q)
	}
	if q.Name != "" {
		values.Set("name", q.Name)
	}
	if q.Email != "" {
		values.Set("email", q.Email)
	}
	if q.Phone != "" {
		values.Set("phone", q.Phone)
	}
	if sort != "" {
		values.Set("sort", sort)
	}
	if q.For != "" {
		values.Set("for", q.For)
	}
	if q.Multi {
		values.Set("multi", "1")
	}
	if q.Columns != "" {
		values.Set("columns", q.Columns)
	}
	if q.PageSize > 0 && q.PageSize != webcomponents.ParsePageSize("") {
		values.Set("page_size", strconv.Itoa(q.PageSize))
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	return values
}

func listHref(path string, q listQuery, sort string, page int) string {
	values := q.values(sort, page)
	if len(values) == 0 {
		return path
	}
	return path + "?" + values.Encode()
}

type userForm struct {
	Name     string
	Email    string
	Phone    string
	Timezone string
	Role     string
	Errors   map[string]string
	Self     bool
}

func (f userForm) ok() bool {
	return len(f.Errors) == 0
}

func readListQuery(r *http.Request) (listQuery, error) {
	values, err := requestValues(r)
	if err != nil {
		return listQuery{}, err
	}
	page := webcomponents.ParsePage(values.Get("page"))
	return listQuery{
		Q:        strings.TrimSpace(values.Get("q")),
		Name:     strings.TrimSpace(values.Get("name")),
		Email:    strings.TrimSpace(values.Get("email")),
		Phone:    strings.TrimSpace(values.Get("phone")),
		Sort:     strings.TrimSpace(values.Get("sort")),
		For:      strings.TrimSpace(values.Get("for")),
		Multi:    strings.TrimSpace(values.Get("multi")) == "1",
		Columns:  strings.TrimSpace(values.Get("columns")),
		Page:     page,
		PageSize: webcomponents.ParsePageSize(values.Get("page_size")),
	}, nil
}

func readUserForm(r *http.Request) (userForm, error) {
	values, err := requestValues(r)
	if err != nil {
		return userForm{}, err
	}
	return userForm{
		Name:     values.Get("name"),
		Email:    values.Get("email"),
		Phone:    values.Get("phone"),
		Timezone: values.Get("timezone"),
		Role:     values.Get("role"),
		Errors:   map[string]string{},
	}, nil
}

// requestValues extracts form values according to the HTTP method:
// QUERY reads only the request body via queryBody, GET/HEAD read URL query
// parameters, and mutating methods parse multipart or urlencoded form data.
func requestValues(r *http.Request) (url.Values, error) {
	if r.Method == httplib.MethodQuery {
		return queryBody(r)
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return r.URL.Query(), nil
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil && r.Header.Get("Content-Type") != "" {
		return nil, err
	}
	if media == "multipart/form-data" {
		if err := r.ParseMultipartForm(maxFormBytes); err != nil {
			return nil, err
		}
		if r.MultipartForm == nil {
			return url.Values{}, nil
		}
		return r.MultipartForm.Value, nil
	}
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	return r.PostForm, nil
}

// queryBody parses a bounded (maxFormBytes) urlencoded or multipart QUERY body,
// returning empty values when Content-Type is absent or unrecognized.
func queryBody(r *http.Request) (url.Values, error) {
	contentType := r.Header.Get("Content-Type")
	if contentType == "" {
		return url.Values{}, nil
	}
	media, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, err
	}
	switch media {
	case "multipart/form-data":
		boundary := params["boundary"]
		if boundary == "" {
			return nil, http.ErrMissingBoundary
		}
		reader := multipart.NewReader(io.LimitReader(r.Body, maxFormBytes+1), boundary)
		form, err := reader.ReadForm(maxFormBytes)
		if err != nil {
			return nil, err
		}
		return form.Value, nil
	case "application/x-www-form-urlencoded":
		body, err := io.ReadAll(io.LimitReader(r.Body, maxFormBytes+1))
		if err != nil {
			return nil, err
		}
		if len(body) > maxFormBytes {
			return nil, errors.New("query body is too large")
		}
		return url.ParseQuery(string(body))
	default:
		return url.Values{}, nil
	}
}

// validateUserForm normalizes and validates form fields in place, returning the
// normalized optional email pointer. When self is true, role validation is skipped.
func validateUserForm(app *core.App, form *userForm, self bool, actualRole, currentRole string) *string {
	form.Self = self
	if form.Errors == nil {
		form.Errors = map[string]string{}
	}
	form.Name = strings.TrimSpace(form.Name)
	if form.Name == "" {
		form.Errors["name"] = "Name is required."
	}
	email, err := normalizeEmail(form.Email)
	if err != nil {
		form.Errors["email"] = "Enter a valid email."
	} else if email != nil {
		form.Email = *email
	} else {
		form.Email = ""
	}
	phone, err := normalizePhone(form.Phone)
	if err != nil || phone == "" {
		form.Errors["phone"] = "Enter a valid phone number."
	} else {
		form.Phone = string(phone)
	}
	form.Timezone = strings.TrimSpace(form.Timezone)
	if form.Timezone == "" {
		form.Timezone = DefaultTimezone(app)
	}
	if !self {
		form.Role = strings.TrimSpace(form.Role)
		if err := knownRole(app, form.Role); err != nil {
			form.Errors["role"] = "Choose a role."
		} else if err := assignableRole(app, actualRole, form.Role, currentRole); err != nil {
			form.Errors["role"] = err.Error()
		}
	}
	return email
}

func validatePasswordForm(password, confirm string) map[string]string {
	errs := map[string]string{}
	if password == "" {
		errs["new_password"] = "Password is required."
	}
	if password != confirm {
		errs["confirm_password"] = "Passwords do not match."
	}
	return errs
}

func conflictField(err *conflictError) string {
	if strings.Contains(err.Constraint, "phone") {
		return "phone"
	}
	return "email"
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errNotFound
	}
	return id, nil
}

func wantsDocument(r *http.Request) bool {
	return !httplib.IsPartial(r)
}

package lib

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	syncLib "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
	"github.com/lariv-in/lariv/plugins/filesystem_sync_archive/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type validationError struct {
	message string
}

func (e validationError) Error() string { return e.message }

func validationf(format string, args ...any) error {
	return validationError{message: fmt.Sprintf(format, args...)}
}

var (
	errForbidden = errors.New("you do not have access to this item")
	errNotFound  = errors.New("item not found")
)

func installFragments(app *core.App) error {
	if err := httplib.Register(app, fragments.FragDocument, httplib.HTMLFragFunc(renderDocument)); err != nil {
		return err
	}
	if err := httplib.Register(app, fragments.FragNav, httplib.HTMLFragFunc(renderNav)); err != nil {
		return err
	}
	return httplib.Register(app, fragments.FragBody, httplib.HTMLFragFunc(renderBody))
}

func renderDocument(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Shell(app, ctx, fragments.PageFrom(ctx)))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Nav(fragments.PageFrom(ctx)))
}

func renderBody(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Body(fragments.PageFrom(ctx)))
}

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, status int, page fragments.Page) {
	isPartial := httplib.IsPartial(r)
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if isPartial {
		name = fragments.FragBody
	}
	// A modal form is only wrapped in <lariv-modal> on partial GET. A 422 re-render on POST replaces
	// <lariv-form> in place and must not add a second dialog.
	page.Modal = page.Modal && r.Method == http.MethodGet && isPartial
	req := r.WithContext(httplib.ContextWithApp(fragments.WithPage(r.Context(), page), app))
	if status == http.StatusOK {
		httplib.HTMLFragHandler(name).ServeHTTP(w, req)
		return
	}
	reg, err := httplib.FromApp(app)
	if err != nil {
		serverError(w, err)
		return
	}
	frag, ok := reg[name]
	if !ok || frag == nil {
		serverError(w, fmt.Errorf("html fragment %q is not registered", name))
		return
	}
	component := frag.Render(app, req.Context())
	if component == nil {
		serverError(w, fmt.Errorf("html fragment %q rendered a nil component", name))
		return
	}
	var buf bytes.Buffer
	if err := component.Render(req.Context(), &buf); err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("filesystem_sync_archive: %v", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

func statusFor(err error) int {
	var val validationError
	var se *syncLib.SyncError
	switch {
	case errors.As(err, &val):
		return http.StatusUnprocessableEntity
	case errors.As(err, &se):
		switch se.Code {
		case syncLib.ErrCodeValidation:
			return http.StatusUnprocessableEntity
		case syncLib.ErrCodeForbidden:
			return http.StatusForbidden
		case syncLib.ErrCodeConflict:
			return http.StatusConflict
		case syncLib.ErrCodeNotFound:
			return http.StatusNotFound
		}
	case errors.Is(err, errForbidden):
		return http.StatusForbidden
	case errors.Is(err, errNotFound):
		return http.StatusNotFound
	}
	return http.StatusInternalServerError
}

func messageFor(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func reportError(action string, err error) string {
	if err == nil {
		return ""
	}
	if statusFor(err) == http.StatusInternalServerError {
		log.Printf("filesystem_sync_archive: %s: %v", action, err)
	}
	return messageFor(err)
}

func formStatus(errMsg string) int {
	if errMsg != "" {
		return http.StatusUnprocessableEntity
	}
	return http.StatusOK
}

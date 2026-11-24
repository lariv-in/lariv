package lib

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
)

type markerKey struct{}

func TestRegisterStoresHTMLFrag(t *testing.T) {
	t.Parallel()
	app := newHTMLFragApp()
	frag := HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return html("ok")
	})
	if err := Register(app, "home", frag); err != nil {
		t.Fatalf("Register: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	if _, ok := reg["home"]; !ok {
		t.Fatal("expected home in registry")
	}
}

func TestRegisterRejectsEmptyNilDuplicateAndMissingRegistry(t *testing.T) {
	t.Parallel()
	app := newHTMLFragApp()
	frag := HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return html("ok")
	})

	if err := Register(app, "", frag); err == nil {
		t.Fatal("expected error for empty name")
	}
	if err := Register(app, "home", nil); err == nil {
		t.Fatal("expected error for nil html fragment")
	}
	if err := Register(app, "home", frag); err != nil {
		t.Fatalf("first Register: %v", err)
	}
	if err := Register(app, "home", frag); err == nil {
		t.Fatal("expected duplicate error")
	}

	bare := &core.App{}
	if err := Register(bare, "home", frag); err == nil {
		t.Fatal("expected error for missing registry")
	}
}

func TestHTMLFragHandlerRendersRegisteredHTMLFrag(t *testing.T) {
	t.Parallel()
	app := newHTMLFragApp()
	app.SetItem("from-bus", "marker")
	frag := HTMLFragFunc(func(app *core.App, ctx context.Context) templ.Component {
		marker, _ := app.GetItem[string]("marker")
		fromCtx, _ := ctx.Value(markerKey{}).(string)
		return html(marker + " " + fromCtx)
	})
	if err := Register(app, "home", frag); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(ContextWithApp(req.Context(), app), markerKey{}, "from-ctx"))
	rec := httptest.NewRecorder()
	HTMLFragHandler("home").ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	if body := rec.Body.String(); body != "from-bus from-ctx" {
		t.Fatalf("body = %q", body)
	}
}

func TestHTMLFragHandlerErrorsWhenHTMLFragOrAppIsMissing(t *testing.T) {
	t.Parallel()
	app := newHTMLFragApp()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(ContextWithApp(req.Context(), app))
	rec := httptest.NewRecorder()
	HTMLFragHandler("missing").ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("missing html fragment status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "missing") {
		t.Fatalf("body leaked the html fragment name: %q", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	HTMLFragHandler("home").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("missing app status = %d", rec.Code)
	}
}

func TestHTMLFragHandlerErrorsWhenRenderFails(t *testing.T) {
	t.Parallel()
	app := newHTMLFragApp()
	frag := HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.ComponentFunc(func(context.Context, io.Writer) error {
			return io.ErrClosedPipe
		})
	})
	if err := Register(app, "home", frag); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(ContextWithApp(req.Context(), app))
	rec := httptest.NewRecorder()
	HTMLFragHandler("home").ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Body.Len() == 0 {
		t.Fatal("expected an error body")
	}
}

func newHTMLFragApp() *core.App {
	app := &core.App{}
	app.SetItem(&map[string]HTMLFrag{}, "html_frags")
	return app
}

func html(markup string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, markup)
		return err
	})
}

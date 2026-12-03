package lib

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestSanitizeForID(t *testing.T) {
	t.Parallel()
	if got := SanitizeForID(" invoice-lines_prod_1 "); got != "invoice-lines_prod_1" {
		t.Fatalf("got %q", got)
	}
	if got := SanitizeForID("bad id"); got != "" {
		t.Fatalf("space accepted: %q", got)
	}
	if got := SanitizeForID(strings.Repeat("a", 129)); got != "" {
		t.Fatal("overlong id accepted")
	}
}

func TestForIDReadsAlias(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodPost, "/create?target_input=company", nil)
	if got := ForID(req); got != "company" {
		t.Fatalf("alias = %q", got)
	}
	req = httptest.NewRequest(http.MethodPost, "/create?for=contact&target_input=other", nil)
	if got := ForID(req); got != "contact" {
		t.Fatalf("for wins = %q", got)
	}
}

func TestAppendQueryAndWithFor(t *testing.T) {
	t.Parallel()
	got := AppendQuery("/accounts/create?parent_id=9", "for", "account")
	if !strings.Contains(got, "parent_id=9") || !strings.Contains(got, "for=account") {
		t.Fatalf("query = %q", got)
	}
	req := httptest.NewRequest(http.MethodGet, "/create?for=vendor", nil)
	if got := WithFor("/vendors/create", req); !strings.Contains(got, "for=vendor") {
		t.Fatalf("with for = %q", got)
	}
	if got := WithFor("/vendors/create", httptest.NewRequest(http.MethodGet, "/create", nil)); got != "/vendors/create" {
		t.Fatalf("empty for changed url: %q", got)
	}
}

func TestRespondFkeyCreated(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	if !RespondFkeyCreated(rec, "customer", "12", "Ada", map[string]string{"remarks": "note", "color": "#abcdef"}) {
		t.Fatal("expected write")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<lariv-fk-created`,
		`for="customer"`,
		`value="12"`,
		`display="Ada"`,
		`&#34;color&#34;:&#34;#abcdef&#34;`,
		`&#34;remarks&#34;:&#34;note&#34;`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %s: %s", want, body)
		}
	}
	if strings.Contains(body, "http") && strings.Contains(rec.Header().Get("Location"), "/") {
		t.Fatal("success response redirected")
	}

	rec = httptest.NewRecorder()
	if RespondFkeyCreated(rec, "bad id", "1", "A", nil) {
		t.Fatal("invalid id wrote a response")
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("invalid id body = %q", rec.Body.String())
	}
}

func TestRespondFkeyCreatedEmptyValueStillCloses(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	if !RespondFkeyCreated(rec, "company", "", "", nil) {
		t.Fatal("expected write")
	}
	body := rec.Body.String()
	if !strings.Contains(body, `value=""`) || strings.Contains(body, "extras=") {
		t.Fatalf("body = %s", body)
	}
}

func TestFinishFkeyOrRedirect(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/create?for=company", nil)
	FinishFkeyOrRedirect(rec, req, "4", "Acme", "/companies/4", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `for="company"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/create", nil)
	FinishFkeyOrRedirect(rec, req, "4", "Acme", "/companies/4", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/companies/4" {
		t.Fatalf("location = %q", loc)
	}
}

func TestPrefilledName(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodGet, "/create?Name=Ada", nil)
	if got := PrefilledName("", req); got != "Ada" {
		t.Fatalf("prefill = %q", got)
	}
	if got := PrefilledName("Kept", req); got != "Kept" {
		t.Fatalf("kept = %q", got)
	}
}

func TestFinishFkeyOrRedirectIncludesScriptImport(t *testing.T) {
	t.Parallel()
	app := routedApp(t)
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/create?for=transacting_party_id", nil)
	req = req.WithContext(httplib.ContextWithApp(req.Context(), app))
	FinishFkeyOrRedirect(rec, req, "4", "Acme", "/parties/4", nil)
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, body)
	}
	for _, want := range []string{
		`<script type="module" src="/web-components/lariv-fk-created.js?v=`,
		`<lariv-fk-created`,
		`for="transacting_party_id"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %s: %s", want, body)
		}
	}
}

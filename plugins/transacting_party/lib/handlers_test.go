package lib

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSuperuserOnlyAccess(t *testing.T) {
	app := newTestApp(t)

	for _, tc := range []struct {
		name      string
		routeName string
		method    string
		path      string
		header    string
		want      int
	}{
		{"unauthenticated pick", nameSelect, http.MethodGet, "/dashboard/transacting-parties/pick", "", http.StatusUnauthorized},
		{"unassigned pick forbidden", nameSelect, http.MethodGet, "/dashboard/transacting-parties/pick", "2:unassigned:0", http.StatusForbidden},
		{"admin pick forbidden", nameSelect, http.MethodGet, "/dashboard/transacting-parties/pick", "3:admin:0", http.StatusForbidden},
		{"admin create get forbidden", nameCreate, http.MethodGet, "/dashboard/transacting-parties/create", "3:admin:0", http.StatusForbidden},
		{"admin create post forbidden", nameCreateSubmit, http.MethodPost, "/dashboard/transacting-parties/create", "3:admin:0", http.StatusForbidden},
		{"superuser create get ok", nameCreate, http.MethodGet, "/dashboard/transacting-parties/create", "1:admin:1", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.header != "" {
				req.Header.Set("X-Test-User", tc.header)
			}
			rec := httptest.NewRecorder()
			routeHandler(t, app, tc.routeName).ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Errorf("%s %s = %d, want %d; body=%s", tc.method, tc.path, rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestCreateFormModalAndValidation422(t *testing.T) {
	app := newTestApp(t)

	// Partial GET wraps form in <lariv-modal>.
	req := httptest.NewRequest(http.MethodGet, "/partials/dashboard/transacting-parties/create", nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	rec := httptest.NewRecorder()
	routeHandler(t, app, nameCreate+"_partial").ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /dashboard/transacting-parties/create = %d", rec.Code)
	}
	getHTML := rec.Body.String()
	if !strings.Contains(getHTML, "<lariv-modal>") {
		t.Errorf("expected <lariv-modal> on partial GET:\n%s", getHTML)
	}
	if !strings.Contains(getHTML, "lariv-input-foreign-key") {
		t.Errorf("expected foreign key inputs:\n%s", getHTML)
	}

	// Full document GET does not wrap in <lariv-modal> and puts scripts in <head>.
	docReq := httptest.NewRequest(http.MethodGet, "/dashboard/transacting-parties/create", nil)
	docReq.Header.Set("X-Test-User", "1:admin:1")
	docRec := httptest.NewRecorder()
	routeHandler(t, app, nameCreate).ServeHTTP(docRec, docReq)
	if docRec.Code != http.StatusOK {
		t.Fatalf("document GET /dashboard/transacting-parties/create = %d", docRec.Code)
	}
	docHTML := docRec.Body.String()
	if strings.Contains(docHTML, "<lariv-modal>") {
		t.Errorf("did not expect <lariv-modal> on full document GET")
	}
	if !strings.Contains(docHTML, `<head>`) || !strings.Contains(docHTML, `data-lariv-routes`) {
		t.Errorf("expected head scripts in full document GET")
	}
	if strings.Contains(docHTML, "<svg") {
		t.Errorf("unexpected inline <svg> in full document GET")
	}

	// POST with neither company nor contact returns 422 without <lariv-modal>.
	form := url.Values{}
	postReq := httptest.NewRequest(http.MethodPost, "/dashboard/transacting-parties/create?for=transacting_party_id", strings.NewReader(form.Encode()))
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postReq.Header.Set("X-Test-User", "1:admin:1")
	postReq.Header.Set("Sec-Fetch-Dest", "empty")
	postRec := httptest.NewRecorder()
	routeHandler(t, app, nameCreateSubmit).ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST empty = %d, want 422", postRec.Code)
	}
	postHTML := postRec.Body.String()
	if strings.Contains(postHTML, "<lariv-modal>") {
		t.Errorf("422 POST must not wrap in <lariv-modal>:\n%s", postHTML)
	}
	if !strings.Contains(postHTML, "select a company or a contact") {
		t.Errorf("expected validation error message in 422 POST:\n%s", postHTML)
	}
	if !strings.Contains(postHTML, "for=transacting_party_id") {
		t.Errorf("422 form dropped the picker target:\n%s", postHTML)
	}

	// POST with both company and contact returns 422.
	both := url.Values{"company_id": {"1"}, "individual_id": {"1"}}
	bothReq := httptest.NewRequest(http.MethodPost, "/dashboard/transacting-parties/create", strings.NewReader(both.Encode()))
	bothReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	bothReq.Header.Set("X-Test-User", "1:admin:1")
	bothReq.Header.Set("Sec-Fetch-Dest", "empty")
	bothRec := httptest.NewRecorder()
	routeHandler(t, app, nameCreateSubmit).ServeHTTP(bothRec, bothReq)
	if bothRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST both = %d, want 422", bothRec.Code)
	}
	bothHTML := bothRec.Body.String()
	if !strings.Contains(bothHTML, "select a company or a contact") {
		t.Errorf("expected validation error for both parties:\n%s", bothHTML)
	}
	if !strings.Contains(bothHTML, `display="Acme Corp"`) || !strings.Contains(bothHTML, `display="Ada Lovelace"`) {
		t.Errorf("expected preserved party display labels on 422:\n%s", bothHTML)
	}
}

func TestParsePageSizeUsesTableChoices(t *testing.T) {
	if got := ParsePageSize(""); got != defaultPageSize {
		t.Errorf("empty page_size = %d, want %d", got, defaultPageSize)
	}
	if got := ParsePageSize("25"); got != 25 {
		t.Errorf("page_size 25 = %d", got)
	}
	if got := ParsePageSize("13"); got != defaultPageSize {
		t.Errorf("page_size 13 = %d, want default %d", got, defaultPageSize)
	}
}

func TestPickerPageURLKeepsPageSize(t *testing.T) {
	got := pickerPageURL("/dashboard/transacting-parties/pick", "party", false, "ada", "Name ASC", 2, 25, "name", true)
	for _, want := range []string{"page=2", "page_size=25", "q=ada", "for=party"} {
		if !strings.Contains(got, want) {
			t.Errorf("picker URL %q missing %q", got, want)
		}
	}
	def := pickerPageURL("/dashboard/transacting-parties/pick", "", false, "", "", 2, defaultPageSize, "", true)
	if strings.Contains(def, "page_size=") {
		t.Errorf("default page size should stay off the URL, got %q", def)
	}
}

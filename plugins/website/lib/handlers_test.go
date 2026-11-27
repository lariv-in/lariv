package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicHomeFallbackOverrideCatchAllAndMedia(t *testing.T) {
	app, fs := newTestApp(t)
	cache := CacheFromApp(app)
	cache.SeedTestRoutes()
	mux := buildTestMux(t, app)

	// 1. No active "/" DB route -> falls back to dashboard/login redirect
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/users/login" {
		t.Fatalf("GET / without DB route = (%d, %q), want (303, /users/login)", rec.Code, rec.Header().Get("Location"))
	}

	// 2. Active "/" DB route takes over GET /{$} and injects theme + navbar logo
	homeFile := fs.putFile("/pages/home.html", `<!DOCTYPE html><html><head></head><body><nav data-gjs-type="p_website.navbar" data-logo-src="/media/1" data-logo-alt="Brand"><img class="gjs-navbar-logo"></nav><h1>Welcome</h1></body></html>`)
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:       1,
		Path:     "/",
		PageID:   homeFile.ID,
		IsActive: true,
		Theme:    "p_website.default",
	}, nil)

	recHome := httptest.NewRecorder()
	mux.ServeHTTP(recHome, httptest.NewRequest(http.MethodGet, "/", nil))
	if recHome.Code != http.StatusOK {
		t.Fatalf("GET / with DB route = %d", recHome.Code)
	}
	homeBody := recHome.Body.String()
	if !strings.Contains(homeBody, "<h1>Welcome</h1>") || !strings.Contains(homeBody, `src="/media/1"`) || !strings.Contains(homeBody, "data-lariv-theme=\"p_website.default\"") {
		t.Fatalf("unexpected rendered home HTML: %s", homeBody)
	}

	// 3. Raw stream route skips html/template execution
	rawFile := fs.putFile("/book/style.css", "body { content: '{{ keep_literal }}'; }")
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:       2,
		Path:     "/book/style.css",
		PageID:   rawFile.ID,
		IsActive: true,
		Theme:    RawFileTheme,
	}, nil)
	recRaw := httptest.NewRecorder()
	mux.ServeHTTP(recRaw, httptest.NewRequest(http.MethodGet, "/book/style.css", nil))
	if recRaw.Code != http.StatusOK || !strings.Contains(recRaw.Body.String(), "{{ keep_literal }}") {
		t.Fatalf("expected raw stream to preserve literal template markers, got code=%d body=%s", recRaw.Code, recRaw.Body.String())
	}

	// 4. Unknown path -> 404
	rec404 := httptest.NewRecorder()
	mux.ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/nonexistent-page", nil))
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("GET /nonexistent-page = %d, want 404", rec404.Code)
	}

	// 5. Public /media/{id} serves file and returns 404 for directories
	imgFile := fs.putFile("/assets/hero.svg", `<svg xmlns="http://www.w3.org/2000/svg"></svg>`)
	dirNode := fs.putDir("/assets/folder")
	recMedia := httptest.NewRecorder()
	mux.ServeHTTP(recMedia, httptest.NewRequest(http.MethodGet, "/media/"+itoa64(imgFile.ID), nil))
	if recMedia.Code != http.StatusOK || !strings.Contains(recMedia.Header().Get("Content-Type"), "image/svg+xml") {
		t.Fatalf("GET /media/%d = (%d, %s)", imgFile.ID, recMedia.Code, recMedia.Header().Get("Content-Type"))
	}
	recMediaDir := httptest.NewRecorder()
	mux.ServeHTTP(recMediaDir, httptest.NewRequest(http.MethodGet, "/media/"+itoa64(dirNode.ID), nil))
	if recMediaDir.Code != http.StatusNotFound {
		t.Fatalf("GET /media/%d (directory) = %d, want 404", dirNode.ID, recMediaDir.Code)
	}
}

func TestAdminRBACAndBuilderUploadAndParseRefIDs(t *testing.T) {
	app, _ := newTestApp(t)
	mux := buildTestMux(t, app)

	// Unauthenticated admin request redirects to login
	recUnauth := httptest.NewRecorder()
	mux.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodGet, "/dashboard/website", nil))
	if recUnauth.Code != http.StatusSeeOther {
		t.Fatalf("unauthenticated /dashboard/website = %d, want 303", recUnauth.Code)
	}

	// Non-admin user gets 403 Forbidden
	reqUser := httptest.NewRequest(http.MethodGet, "/dashboard/website", nil)
	reqUser.Header.Set("X-Test-User", "2:member:0")
	recForbidden := httptest.NewRecorder()
	mux.ServeHTTP(recForbidden, reqUser)
	if recForbidden.Code != http.StatusForbidden {
		t.Fatalf("member /dashboard/website = %d, want 403", recForbidden.Code)
	}

	// Admin GET /dashboard/website/create returns modal HTML fragment when Sec-Fetch-Dest=empty
	reqModal := httptest.NewRequest(http.MethodGet, "/dashboard/website/create", nil)
	reqModal.Header.Set("X-Test-User", "1:admin:0")
	reqModal.Header.Set("Sec-Fetch-Dest", "empty")
	recModal := httptest.NewRecorder()
	mux.ServeHTTP(recModal, reqModal)
	if recModal.Code != http.StatusOK || !strings.Contains(recModal.Body.String(), "<lariv-modal>") || !strings.Contains(recModal.Body.String(), "lariv-website-page-source") {
		t.Fatalf("admin GET /dashboard/website/create = code=%d body=%s", recModal.Code, recModal.Body.String())
	}

	// Builder asset multipart upload creates VNode and returns /media/<id>
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("files[]", "banner.png")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = fw.Write([]byte("PNGDATA"))
	_ = mw.Close()

	reqUpload := httptest.NewRequest(http.MethodPost, "/dashboard/website/builder/assets", &body)
	reqUpload.Header.Set("Content-Type", mw.FormDataContentType())
	reqUpload.Header.Set("X-Test-User", "1:admin:0")
	recUpload := httptest.NewRecorder()
	mux.ServeHTTP(recUpload, reqUpload)
	if recUpload.Code != http.StatusOK {
		t.Fatalf("upload failed: %d %s", recUpload.Code, recUpload.Body.String())
	}
	var uploadResp struct {
		Data []struct {
			Src  string `json:"src"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recUpload.Body.Bytes(), &uploadResp); err != nil {
		t.Fatalf("decode upload JSON: %v", err)
	}
	if len(uploadResp.Data) != 1 || !strings.HasPrefix(uploadResp.Data[0].Src, "/media/") || uploadResp.Data[0].Name != "banner.png" {
		t.Fatalf("unexpected upload response: %+v", uploadResp)
	}

	// parseRefIDs handles both repeated keys and comma-separated lariv-form submissions
	ids := parseRefIDs([]string{"12, 5", "12", "0", "-3", "8,9"})
	want := []int64{12, 5, 8, 9}
	if len(ids) != len(want) {
		t.Fatalf("parseRefIDs = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("parseRefIDs[%d] = %d, want %d", i, ids[i], want[i])
		}
	}
}

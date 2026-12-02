package lib

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
)

func TestParsePublicKey(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(pub)
	got, err := parsePublicKey(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, pub) {
		t.Fatalf("decoded key = %x, want %x", got, pub)
	}

	if _, err := parsePublicKey(""); err == nil {
		t.Fatal("empty key accepted")
	}
	if _, err := parsePublicKey("not base64!!!"); err == nil {
		t.Fatal("invalid base64 accepted")
	}
	short := base64.StdEncoding.EncodeToString([]byte("too-short"))
	if _, err := parsePublicKey(short); err == nil {
		t.Fatal("short key accepted")
	}

	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	fromDER, err := parsePublicKey(base64.StdEncoding.EncodeToString(der))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fromDER, pub) {
		t.Fatalf("DER key = %x, want %x", fromDER, pub)
	}
	block := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	fromPEM, err := parsePublicKey(string(block))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fromPEM, pub) {
		t.Fatalf("PEM key = %x, want %x", fromPEM, pub)
	}

	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecDER, err := x509.MarshalPKIXPublicKey(&ec.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parsePublicKey(base64.StdEncoding.EncodeToString(ecDER)); err == nil {
		t.Fatal("non-Ed25519 key accepted")
	}
}

func TestVerifySignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	binary := []byte("replacement-binary")
	sig := ed25519.Sign(priv, binary)

	if err := verifySignature(pub, binary, sig); err != nil {
		t.Fatal(err)
	}
	if err := verifySignature(pub, binary, sig[:len(sig)-1]); !errors.Is(err, errBadSignatureSize) {
		t.Fatalf("short signature: got %v", err)
	}
	sig[0] ^= 0xff
	if err := verifySignature(pub, binary, sig); !errors.Is(err, errBadSignature) {
		t.Fatalf("tampered signature: got %v", err)
	}
	other, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	good := ed25519.Sign(priv, binary)
	if err := verifySignature(other, binary, good); !errors.Is(err, errBadSignature) {
		t.Fatalf("wrong key: got %v", err)
	}
}

func TestReplaceExecutable(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "lariv")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	next := []byte("new-binary-bytes")
	if err := replaceExecutable(exe, next); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, next) {
		t.Fatalf("exe contents = %q", got)
	}
	if _, err := os.Stat(exe + ".new"); !os.IsNotExist(err) {
		t.Fatalf("staging file still present: %v", err)
	}
	info, err := os.Stat(exe)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %o, want 755", info.Mode().Perm())
	}
}

func TestUpdateHandler(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "lariv")
	if err := os.WriteFile(exe, []byte("running"), 0o755); err != nil {
		t.Fatal(err)
	}

	origPath := executablePath
	origExec := execProcess
	origSchedule := scheduleRestart
	t.Cleanup(func() {
		executablePath = origPath
		execProcess = origExec
		scheduleRestart = origSchedule
	})
	executablePath = func() (string, error) { return exe, nil }
	scheduleRestart = func(fn func()) { fn() }
	var execed string
	execProcess = func(path string) error {
		execed = path
		return nil
	}

	app := &core.App{}
	app.SetItem(&Config{PublicKey: base64.StdEncoding.EncodeToString(pub)}, "config", busNamespace)
	handler := updateHandler(app)

	binary := []byte("signed-replacement")
	sig := ed25519.Sign(priv, binary)
	rec := postUpdate(t, handler, binary, sig)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if rec.Body.String() != string(updateOK) {
		t.Fatalf("body = %q", rec.Body.String())
	}
	if rec.Header().Get("Content-Length") != "3" {
		t.Fatalf("Content-Length = %q", rec.Header().Get("Content-Length"))
	}
	if execed != exe {
		t.Fatalf("exec path = %q, want %q", execed, exe)
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, binary) {
		t.Fatalf("replaced contents = %q", got)
	}

	execed = ""
	bad := postUpdate(t, handler, binary, bytes.Repeat([]byte{1}, ed25519.SignatureSize))
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("bad signature status = %d", bad.Code)
	}
	if execed != "" {
		t.Fatal("exec ran after a bad signature")
	}

	missing := &core.App{}
	missing.SetItem(&Config{}, "config", busNamespace)
	unconfigured := postUpdate(t, updateHandler(missing), binary, sig)
	if unconfigured.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing key status = %d", unconfigured.Code)
	}

	noFile := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/self_updater", bytes.NewReader(nil))
	handler.ServeHTTP(noFile, req)
	if noFile.Code != http.StatusBadRequest {
		t.Fatalf("missing form status = %d", noFile.Code)
	}
}

func TestUpdateResponseFinishesBeforeRestart(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "lariv")
	if err := os.WriteFile(exe, []byte("running"), 0o755); err != nil {
		t.Fatal(err)
	}

	origPath := executablePath
	origExec := execProcess
	execStarted := make(chan struct{})
	var releaseOnce sync.Once
	releaseCh := make(chan struct{})
	release := func() { releaseOnce.Do(func() { close(releaseCh) }) }
	executablePath = func() (string, error) { return exe, nil }
	// Block inside the replacement. If it runs before the response is
	// finished, the client times out below.
	execProcess = func(string) error {
		close(execStarted)
		<-releaseCh
		return nil
	}
	t.Cleanup(func() {
		release()
		select {
		case <-execStarted:
		case <-time.After(2 * time.Second):
		}
		executablePath = origPath
		execProcess = origExec
	})

	binary := []byte("signed-replacement")
	sig := ed25519.Sign(priv, binary)
	app := &core.App{}
	app.SetItem(&Config{PublicKey: base64.StdEncoding.EncodeToString(pub)}, "config", busNamespace)
	srv := httptest.NewServer(updateHandler(app))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	resp := postUpdateServer(t, ctx, srv.URL+"/self_updater", binary, sig)
	defer resp.Body.Close()
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %q", resp.StatusCode, got)
	}
	if string(got) != string(updateOK) {
		t.Fatalf("body = %q", got)
	}
	if resp.Header.Get("Content-Length") != "3" {
		t.Fatalf("Content-Length = %q", resp.Header.Get("Content-Length"))
	}
	select {
	case <-execStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("process was not replaced after the response")
	}
	release()
}

func postUpdateServer(t *testing.T, ctx context.Context, url string, binary, sig []byte) *http.Response {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writeFile(writer, fieldBinary, "lariv", binary); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(writer, fieldSignature, "sig", sig); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func postUpdate(t *testing.T, handler http.Handler, binary, sig []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writeFile(writer, fieldBinary, "lariv", binary); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(writer, fieldSignature, "sig", sig); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/self_updater", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func writeFile(w *multipart.Writer, field, filename string, data []byte) error {
	part, err := w.CreateFormFile(field, filename)
	if err != nil {
		return err
	}
	_, err = io.Copy(part, bytes.NewReader(data))
	return err
}

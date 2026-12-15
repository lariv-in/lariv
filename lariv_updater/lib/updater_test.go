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
	"strings"
	"testing"
	"time"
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

func TestValidateConfig(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)

	deps, err := validateConfig(&Config{Deployments: map[string]DeploymentConfig{
		"app1": {BinaryPath: "/opt/app1/bin", RestartCommand: "systemctl restart app1", PublicKey: pubB64},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(deps["app1"].parsedKey, pub) {
		t.Fatal("parsedKey mismatch")
	}

	bad := map[string]*Config{
		"nil":                     nil,
		"empty deployments":       {},
		"missing binary_path":     {Deployments: map[string]DeploymentConfig{"a": {RestartCommand: "r", PublicKey: pubB64}}},
		"missing restart_command": {Deployments: map[string]DeploymentConfig{"a": {BinaryPath: "/b", PublicKey: pubB64}}},
		"invalid public_key":      {Deployments: map[string]DeploymentConfig{"a": {BinaryPath: "/b", RestartCommand: "r", PublicKey: "bad"}}},
	}
	for name, cfg := range bad {
		if _, err := validateConfig(cfg); err == nil {
			t.Fatalf("%s: expected error", name)
		}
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
	info, err := os.Stat(exe)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %o, want 755", info.Mode().Perm())
	}
}

func newTestDeployments(t *testing.T) (deps map[string]DeploymentConfig, priv1 ed25519.PrivateKey, bin1, bin2 string) {
	t.Helper()
	pub1, priv1, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	pub2, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bin1 = filepath.Join(dir, "app1")
	bin2 = filepath.Join(dir, "app2")
	for _, p := range []string{bin1, bin2} {
		if err := os.WriteFile(p, []byte("old"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	deps, err = validateConfig(&Config{Deployments: map[string]DeploymentConfig{
		"app1": {BinaryPath: bin1, RestartCommand: "restart-app1", PublicKey: base64.StdEncoding.EncodeToString(pub1)},
		"app2": {BinaryPath: bin2, RestartCommand: "restart-app2", PublicKey: base64.StdEncoding.EncodeToString(pub2)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return deps, priv1, bin1, bin2
}

func stubRestart(t *testing.T, fn func(command string) ([]byte, error)) {
	t.Helper()
	orig := restartFn
	t.Cleanup(func() { restartFn = orig })
	restartFn = func(_ context.Context, command string) ([]byte, error) { return fn(command) }
}

func TestUpdateHandler(t *testing.T) {
	deps, priv1, bin1, bin2 := newTestDeployments(t)
	handler := updateHandler(deps)
	binary := []byte("new-app1-binary")
	sig := ed25519.Sign(priv1, binary)

	var ran []string
	stubRestart(t, func(command string) ([]byte, error) {
		ran = append(ran, command)
		data, _ := os.ReadFile(bin1)
		if string(data) != string(binary) {
			t.Errorf("binary not written before restart: %q", data)
		}
		return []byte("restarted\n"), nil
	})

	// success: 200 with command output, binary written
	rec := postUpdate(t, handler, "app1", binary, sig)
	if rec.Code != http.StatusOK || rec.Body.String() != "restarted\n" {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body)
	}
	if len(ran) != 1 || ran[0] != "restart-app1" {
		t.Fatalf("ran = %v", ran)
	}

	// invalid payload cases: 400, nothing written or run
	ran = nil
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"tampered binary": postUpdate(t, handler, "app1", []byte("tampered"), sig),
		"wrong key":       postUpdate(t, handler, "app2", binary, sig),
		"short signature": postUpdate(t, handler, "app1", binary, sig[:10]),
		"no deployment":   postUpdate(t, handler, "", binary, sig),
		"no multipart":    postRaw(handler),
	} {
		if rec.Code != http.StatusBadRequest || !strings.HasPrefix(rec.Body.String(), "Invalid payload") {
			t.Errorf("%s: status = %d, body = %q", name, rec.Code, rec.Body)
		}
	}
	if len(ran) != 0 {
		t.Fatalf("command ran on invalid payload: %v", ran)
	}
	if got, _ := os.ReadFile(bin2); string(got) != "old" {
		t.Fatalf("app2 binary modified: %q", got)
	}

	// unknown deployment: 404
	if rec := postUpdate(t, handler, "nope", binary, sig); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown deployment status = %d", rec.Code)
	}
}

func TestUpdateHandlerCommandFailure(t *testing.T) {
	deps, priv1, _, _ := newTestDeployments(t)
	stubRestart(t, func(string) ([]byte, error) {
		return []byte("boom output\n"), errors.New("exit status 3")
	})
	binary := []byte("bin")
	rec := postUpdate(t, updateHandler(deps), "app1", binary, ed25519.Sign(priv1, binary))
	body := rec.Body.String()
	if rec.Code != http.StatusInternalServerError || !strings.Contains(body, "exit status 3") || !strings.Contains(body, "boom output") {
		t.Fatalf("status = %d, body = %q", rec.Code, body)
	}
}

func TestUpdateHandlerWriteFailure(t *testing.T) {
	_, priv, _, _ := newTestDeployments(t)
	pub := priv.Public().(ed25519.PublicKey)
	deps, err := validateConfig(&Config{Deployments: map[string]DeploymentConfig{
		"x": {BinaryPath: "/nonexistent-dir/bin", RestartCommand: "true", PublicKey: base64.StdEncoding.EncodeToString(pub)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	stubRestart(t, func(string) ([]byte, error) {
		t.Error("command ran after write failure")
		return nil, nil
	})
	binary := []byte("bin")
	rec := postUpdate(t, updateHandler(deps), "x", binary, ed25519.Sign(priv, binary))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body)
	}
}

func TestRealCommand(t *testing.T) {
	deps, priv1, _, _ := newTestDeployments(t)
	dep := deps["app1"]
	dep.RestartCommand = "echo out; echo err >&2"
	deps["app1"] = dep
	srv := httptest.NewServer(updateHandler(deps))
	t.Cleanup(srv.Close)

	binary := []byte("real")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp := postUpdateServer(t, ctx, srv.URL, "app1", binary, ed25519.Sign(priv1, binary))
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "out") || !strings.Contains(string(body), "err") {
		t.Fatalf("status = %d, body = %q", resp.StatusCode, body)
	}

	dep.RestartCommand = "echo partial; exit 7"
	deps["app1"] = dep
	resp2 := postUpdateServer(t, ctx, srv.URL, "app1", binary, ed25519.Sign(priv1, binary))
	defer resp2.Body.Close()
	body, _ = io.ReadAll(resp2.Body)
	if resp2.StatusCode != http.StatusInternalServerError || !strings.Contains(string(body), "partial") {
		t.Fatalf("status = %d, body = %q", resp2.StatusCode, body)
	}
}

func postRaw(handler http.Handler) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/update", bytes.NewReader(nil)))
	return rec
}

func postUpdateServer(t *testing.T, ctx context.Context, url, deploymentName string, binary, sig []byte) *http.Response {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if deploymentName != "" {
		if err := writer.WriteField(fieldDeploymentName, deploymentName); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeFile(writer, fieldBinary, "binary", binary); err != nil {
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

func postUpdate(t *testing.T, handler http.Handler, deploymentName string, binary, sig []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if deploymentName != "" {
		if err := writer.WriteField(fieldDeploymentName, deploymentName); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeFile(writer, fieldBinary, "binary", binary); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(writer, fieldSignature, "sig", sig); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/update", &body)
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

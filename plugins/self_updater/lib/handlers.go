package lib

import (
	"errors"
	"log"
	"net/http"

	"github.com/lariv-in/lariv/core"
)

const (
	fieldBinary    = "binary"
	fieldSignature = "signature"
)

func updateHandler(app *core.App) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg, ok := app.GetItem[*Config]("config", busNamespace)
		if !ok || cfg == nil || cfg.PublicKey == "" {
			http.Error(w, "self_updater public key is not configured", http.StatusServiceUnavailable)
			return
		}
		pub, err := parsePublicKey(cfg.PublicKey)
		if err != nil {
			http.Error(w, "self_updater public key is invalid", http.StatusServiceUnavailable)
			return
		}

		if err := r.ParseMultipartForm(maxBinaryBytes); err != nil {
			http.Error(w, "invalid multipart form", http.StatusBadRequest)
			return
		}
		binary, err := formFile(r, fieldBinary, maxBinaryBytes)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		sig, err := formFile(r, fieldSignature, ed25519SignatureLimit)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := verifySignature(pub, binary, sig); err != nil {
			if errors.Is(err, errBadSignatureSize) {
				http.Error(w, "invalid signature", http.StatusBadRequest)
				return
			}
			http.Error(w, "signature verification failed", http.StatusUnauthorized)
			return
		}

		exe, err := executablePath()
		if err != nil {
			log.Printf("self_updater: resolve executable: %v", err)
			http.Error(w, "could not resolve current binary", http.StatusInternalServerError)
			return
		}
		if err := replaceExecutable(exe, binary); err != nil {
			log.Printf("self_updater: replace %s: %v", exe, err)
			http.Error(w, "could not replace current binary", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		if err := execProcess(exe); err != nil {
			log.Printf("self_updater: exec %s: %v", exe, err)
			http.Error(w, "could not start new binary", http.StatusInternalServerError)
		}
	})
}

// ed25519SignatureLimit allows one extra byte so an oversized signature is rejected
// instead of silently truncated to SignatureSize.
const ed25519SignatureLimit = 64 + 1

func formFile(r *http.Request, name string, limit int64) ([]byte, error) {
	file, _, err := r.FormFile(name)
	if err != nil {
		return nil, errors.New("missing form file " + name)
	}
	defer file.Close()
	data, err := readLimited(file, limit)
	if err != nil {
		return nil, errors.New("could not read form file " + name)
	}
	if len(data) == 0 {
		return nil, errors.New("empty form file " + name)
	}
	return data, nil
}

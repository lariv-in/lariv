package lib

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
)

const (
	fieldDeploymentName = "deployment_name"
	fieldBinary         = "binary"
	fieldSignature      = "signature"
)

// ed25519SignatureLimit allows one extra byte so an oversized signature is rejected
// instead of silently truncated to SignatureSize.
const ed25519SignatureLimit = 64 + 1

// maxMultipartMemory is the amount of file data kept in memory before spilling
// to temporary files on disk. 0 avoids buffering large binaries in RAM.
const maxMultipartMemory = 0

// maxMultipartBodyBytes bounds the total request body size for a multipart
// upload containing a replacement binary, signature, and form framing overhead.
const maxMultipartBodyBytes = maxBinaryBytes + ed25519SignatureLimit + (1 << 20)

// deployFn replaces the running deployment process and streams its startup
// phase events to w. Tests replace it.
var deployFn = defaultDeploy

var errInvalidPayload = errors.New("invalid payload")

// updateHandler responds with:
//
//	200  NDJSON stream of core.PhaseEvent lines (and optional trailing {"error": ...} on mid-stream failure)
//	400  "Invalid payload: ..." for a missing/malformed field or a signature that does not match
//	404  the deployment does not exist
//	500  anything else (write failure or pre-stream startup/socket failure)
func updateHandler(deployments map[string]DeploymentConfig) http.Handler {
	locks := make(map[string]*sync.Mutex, len(deployments))
	for name := range deployments {
		locks[name] = &sync.Mutex{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := reqInfo(r)
		multipartCleaned := false
		cleanupMultipart := func() {
			if multipartCleaned || r.MultipartForm == nil {
				return
			}
			multipartCleaned = true
			if err := r.MultipartForm.RemoveAll(); err != nil {
				log.Printf("lariv_updater: warning: remove multipart temp files (%s): %v", info, err)
			}
		}
		defer cleanupMultipart()

		r.Body = http.MaxBytesReader(w, r.Body, maxMultipartBodyBytes)
		if err := r.ParseMultipartForm(maxMultipartMemory); err != nil {
			log.Printf("lariv_updater: error: parse multipart form (%s): %v", info, err)
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) {
				invalidPayload(w, "multipart form exceeds maximum allowed size")
				return
			}
			invalidPayload(w, "invalid multipart form")
			return
		}

		name := strings.TrimSpace(r.FormValue(fieldDeploymentName))
		if name == "" {
			log.Printf("lariv_updater: warning: missing deployment_name (%s)", info)
			invalidPayload(w, "missing deployment_name")
			return
		}
		dep, ok := deployments[name]
		if !ok {
			log.Printf("lariv_updater: warning: deployment %q not found (%s)", name, info)
			http.Error(w, fmt.Sprintf("Deployment %q not found", name), http.StatusNotFound)
			return
		}

		binary, err := formFile(r, fieldBinary, maxBinaryBytes)
		if err != nil {
			log.Printf("lariv_updater: error: deployment %q: %v (%s)", name, err, info)
			invalidPayload(w, err.Error())
			return
		}
		sig, err := formFile(r, fieldSignature, ed25519SignatureLimit)
		if err != nil {
			log.Printf("lariv_updater: error: deployment %q: %v (%s)", name, err, info)
			invalidPayload(w, err.Error())
			return
		}
		// Release multipart temp files (which may live on tmpfs) before verifying and deploying.
		cleanupMultipart()
		if err := verifySignature(dep.parsedKey, binary, sig); err != nil {
			log.Printf("lariv_updater: warning: deployment %q: signature verification failed (binary_bytes=%d sig_bytes=%d, %s): %v", name, len(binary), len(sig), info, err)
			invalidPayload(w, err.Error())
			return
		}

		mu := locks[name]
		mu.Lock()
		defer mu.Unlock()

		if err := replaceExecutable(dep.BinaryPath, binary); err != nil {
			log.Printf("lariv_updater: error: deployment %q: replace binary %s (bytes=%d, %s): %v", name, dep.BinaryPath, len(binary), info, err)
			http.Error(w, fmt.Sprintf("Could not write binary to %s: %v", dep.BinaryPath, err), http.StatusInternalServerError)
			return
		}
		binary = nil
		sig = nil
		debug.FreeOSMemory()

		if err := deployFn(r.Context(), w, dep); err != nil {
			log.Printf("lariv_updater: error: deployment %q: deploy (%s): %v", name, info, err)
			http.Error(w, fmt.Sprintf("Deployment failed: %v", err), http.StatusInternalServerError)
			return
		}
	})
}

func reqInfo(r *http.Request) string {
	return fmt.Sprintf("method=%s path=%s remote=%s content_length=%d", r.Method, r.URL.Path, r.RemoteAddr, r.ContentLength)
}

func invalidPayload(w http.ResponseWriter, detail string) {
	http.Error(w, "Invalid payload: "+detail, http.StatusBadRequest)
}

func formFile(r *http.Request, name string, limit int64) ([]byte, error) {
	file, fh, err := r.FormFile(name)
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			return nil, fmt.Errorf("missing form file %s: %w", name, err)
		}
		return nil, fmt.Errorf("open form file %s: %w", name, err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			log.Printf("lariv_updater: warning: close form file %s: %v", name, err)
		}
	}()
	if fh.Size > limit {
		return nil, fmt.Errorf("could not read form file %s: payload exceeds %d bytes", name, limit)
	}
	var data []byte
	if fh.Size == 0 {
		return nil, fmt.Errorf("empty form file %s", name)
	}
	if fh.Size > 0 {
		data = make([]byte, fh.Size)
		if _, err := io.ReadFull(file, data); err != nil {
			return nil, fmt.Errorf("could not read form file %s: %w", name, err)
		}
		var extra [1]byte
		if n, err := file.Read(extra[:]); n > 0 {
			return nil, fmt.Errorf("could not read form file %s: size exceeds header size %d", name, fh.Size)
		} else if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("could not read form file %s: %w", name, err)
		}
	} else {
		data, err = readLimited(file, limit)
		if err != nil {
			return nil, fmt.Errorf("could not read form file %s: %w", name, err)
		}
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("empty form file %s", name)
	}
	return data, nil
}

package lib

import (
	"errors"
	"fmt"
	"log"
	"net/http"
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
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			invalidPayload(w, "invalid multipart form")
			return
		}

		name := strings.TrimSpace(r.FormValue(fieldDeploymentName))
		if name == "" {
			invalidPayload(w, "missing deployment_name")
			return
		}
		dep, ok := deployments[name]
		if !ok {
			http.Error(w, fmt.Sprintf("Deployment %q not found", name), http.StatusNotFound)
			return
		}

		binary, err := formFile(r, fieldBinary, maxBinaryBytes)
		if err != nil {
			invalidPayload(w, err.Error())
			return
		}
		sig, err := formFile(r, fieldSignature, ed25519SignatureLimit)
		if err != nil {
			invalidPayload(w, err.Error())
			return
		}
		if err := verifySignature(dep.parsedKey, binary, sig); err != nil {
			invalidPayload(w, err.Error())
			return
		}

		mu := locks[name]
		mu.Lock()
		defer mu.Unlock()

		if err := replaceExecutable(dep.BinaryPath, binary); err != nil {
			log.Printf("lariv_updater: deployment %s: %v", name, err)
			http.Error(w, fmt.Sprintf("Could not write binary to %s: %v", dep.BinaryPath, err), http.StatusInternalServerError)
			return
		}

		if err := deployFn(r.Context(), w, dep); err != nil {
			log.Printf("lariv_updater: deployment %s: deploy: %v", name, err)
			http.Error(w, fmt.Sprintf("Deployment failed: %v", err), http.StatusInternalServerError)
			return
		}
	})
}

func invalidPayload(w http.ResponseWriter, detail string) {
	http.Error(w, "Invalid payload: "+detail, http.StatusBadRequest)
}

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

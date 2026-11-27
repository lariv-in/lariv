package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
)

func handlePublicMedia(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	streamVNodeFile(r.Context(), app, id, w, r)
}

func streamVNodeFile(ctx context.Context, app *core.App, nodeID int64, w http.ResponseWriter, r *http.Request) {
	node, rc, err := fsOpenNode(ctx, app, nodeID)
	if err != nil || node.IsDirectory {
		if rc != nil {
			_ = rc.Close()
		}
		http.NotFound(w, r)
		return
	}
	defer rc.Close()

	ct := contentTypeForFilename(node.Name)
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=3600")

	if rs, ok := rc.(io.ReadSeeker); ok {
		http.ServeContent(w, r, node.Name, time.Time{}, rs)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}

func handleBuilderAssetsUpload(app *core.App, w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, "invalid multipart upload", http.StatusBadRequest)
		return
	}

	cfg := Config(app)
	dirSegs := cfg.AssetsDirSegments()

	type uploadedAsset struct {
		Src  string `json:"src"`
		Name string `json:"name"`
	}
	var uploaded []uploadedAsset

	if r.MultipartForm != nil {
		for _, files := range r.MultipartForm.File {
			for _, fh := range files {
				filename := strings.TrimSpace(fh.Filename)
				if filename == "" {
					filename = "asset"
				}
				f, err := fh.Open()
				if err != nil {
					http.Error(w, "failed to read upload", http.StatusBadRequest)
					return
				}
				node, err := fsCreateFileAt(r.Context(), app, dirSegs, filename, f)
				_ = f.Close()
				if err != nil {
					http.Error(w, fmt.Sprintf("failed to save upload: %v", err), http.StatusInternalServerError)
					return
				}
				uploaded = append(uploaded, uploadedAsset{
					Src:  fmt.Sprintf("/media/%d", node.ID),
					Name: node.Name,
				})
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": uploaded})
}

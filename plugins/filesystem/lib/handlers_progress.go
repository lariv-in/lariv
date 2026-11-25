package lib

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/lariv-in/lariv/core"
)

// progressIDFrom reads the progress_id the upload form carries. It returns "" when the field is
// missing or not a UUID, and the import then runs without progress.
func progressIDFrom(r *http.Request) string {
	id := strings.TrimSpace(r.FormValue("progress_id"))
	if !validProgressID(id) {
		return ""
	}
	return id
}

// zipProgressURL is the event stream for one import, filled into the progress route.
func zipProgressURL(app *core.App, id string) (string, error) {
	return routePathValue(app, nameZipProgress, id)
}

// zipProgressStream streams the progress of one archive import as server-sent events. Only the
// user who started the import can read it. Other users get a 404.
func zipProgressStream(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	id := r.PathValue("progress_id")
	if d.progress == nil || !validProgressID(id) {
		http.NotFound(w, r)
		return
	}
	sub, unsubscribe, ok := d.progress.subscribe(id, d.actor.UserID)
	if !ok {
		http.NotFound(w, r)
		return
	}
	defer unsubscribe()

	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flush := http.NewResponseController(w)
	if err := flush.Flush(); err != nil {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-sub.wake:
			ev, changed, finished := sub.next()
			if !changed {
				continue
			}
			if err := writeProgressEvent(w, ev); err != nil {
				return
			}
			if err := flush.Flush(); err != nil {
				return
			}
			if finished {
				return
			}
		}
	}
}

// writeProgressEvent writes one progress event in server-sent event format.
func writeProgressEvent(w http.ResponseWriter, ev archiveProgress) error {
	data, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: progress\ndata: %s\n\n", data)
	return err
}

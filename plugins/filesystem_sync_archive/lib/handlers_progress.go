package lib

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// progressIDFrom returns the form's progress_id only if it parses as a valid UUID.
func progressIDFrom(r *http.Request) string {
	id := strings.TrimSpace(r.FormValue("progress_id"))
	if !validProgressID(id) {
		return ""
	}
	return id
}

func progressURL(app *core.App, id string) (string, error) {
	return httplib.Path(app, routeOwner, nameProgress, id)
}

// progressStream streams Server-Sent Events for the UUID progress_id belonging to the caller.
func progressStream(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	hub, _ := app.GetItem[*progressHub](busNamespace, busProgress)
	id := r.PathValue("progress_id")
	if hub == nil || !validProgressID(id) {
		http.NotFound(w, r)
		return
	}
	sub, unsubscribe, ok := hub.subscribe(id, actor.UserID)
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

func writeProgressEvent(w http.ResponseWriter, ev archiveProgress) error {
	data, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: progress\ndata: %s\n\n", data)
	return err
}

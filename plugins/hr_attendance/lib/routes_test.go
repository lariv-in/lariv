package lib

import (
	"net/http"
	"testing"

	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestRoutesRegisterWithoutServeMuxConflict(t *testing.T) {
	mux := http.NewServeMux()
	noop := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	for _, spec := range routes {
		mux.Handle(spec.method+" "+spec.path, noop)
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			mux.Handle(spec.method+" "+httplib.PartialPath(spec.path), noop)
		}
		if spec.method == http.MethodGet {
			mux.Handle(http.MethodGet+" "+httplib.NavPath(spec.path), noop)
		}
	}
}

package lib_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	milkdown "github.com/lariv-in/lariv/plugins/lariv_milkdown/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleRegisterMilkdownComponentPhase() {
	app := &core.App{}
	_ = httplib.ProvideRoutesPhase{}.Begin(app)
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")

	_ = (milkdown.RegisterMilkdownRoutePhase{}).Begin(app)
	_ = (milkdown.RegisterMilkdownComponentPhase{}).Begin(app)

	reg, _ := webcomponents.FromApp(app)
	fmt.Println("milkdown registered:", reg[milkdown.Tag].Version != "")
	fmt.Println("crepe registered:", reg[milkdown.CrepeTag].Version != "")
	fmt.Println("has prosemirror css:", strings.Contains(reg[milkdown.Tag].Source, "/milkdown/css/prosemirror.css?v="))
	fmt.Println("has crepe css:", strings.Contains(reg[milkdown.CrepeTag].Source, "/milkdown/css/crepe.css?v="))
	// Output:
	// milkdown registered: true
	// crepe registered: true
	// has prosemirror css: true
	// has crepe css: true
}

func ExampleAssetHandler() {
	handler, _ := milkdown.AssetHandler()
	mux := http.NewServeMux()
	mux.Handle("GET /milkdown/{file...}", handler)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/milkdown/css/theme-nord.css", nil))
	fmt.Println("status:", rec.Code)
	fmt.Println("content-type:", rec.Header().Get("Content-Type"))
	fmt.Println("cache:", rec.Header().Get("Cache-Control"))
	fmt.Println("has etag:", rec.Header().Get("ETag") != "")

	stale := httptest.NewRecorder()
	mux.ServeHTTP(stale, httptest.NewRequest(http.MethodGet, "/milkdown/css/theme-nord.css?v=stale", nil))
	fmt.Println("stale status:", stale.Code)
	// Output:
	// status: 200
	// content-type: text/css; charset=utf-8
	// cache: no-cache
	// has etag: true
	// stale status: 404
}

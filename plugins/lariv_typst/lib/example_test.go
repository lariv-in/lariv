package lib_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	typst "github.com/lariv-in/lariv/plugins/lariv_typst/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleRegisterTypstComponentPhase() {
	app := &core.App{}
	_ = httplib.ProvideRoutesPhase{}.Begin(app)
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")

	_ = (typst.RegisterTypstRoutePhase{}).Begin(app)
	_ = (typst.RegisterTypstComponentPhase{}).Begin(app)

	reg, _ := webcomponents.FromApp(app)
	src := reg[typst.Tag].Source
	_, hasCfg := app.GetItem[*typst.Config]("config", "lariv_typst")
	fmt.Println("component registered:", reg[typst.Tag].Version != "")
	fmt.Println("config slot ready:", hasCfg)
	fmt.Println("has compiler wasm:", strings.Contains(src, "/typst/typst_ts_web_compiler_bg.wasm?v="))
	fmt.Println("has renderer wasm:", strings.Contains(src, "/typst/typst_ts_renderer_bg.wasm?v="))
	fmt.Println("has embedded font:", strings.Contains(src, "/typst/fonts/LibertinusSerif-Regular.otf?v="))
	// Output:
	// component registered: true
	// config slot ready: true
	// has compiler wasm: true
	// has renderer wasm: true
	// has embedded font: true
}

func ExampleAssetHandler() {
	handler, _ := typst.AssetHandler()
	mux := http.NewServeMux()
	mux.Handle("GET /typst/{file...}", handler)

	wasmRec := httptest.NewRecorder()
	mux.ServeHTTP(wasmRec, httptest.NewRequest(http.MethodGet, "/typst/typst_ts_web_compiler_bg.wasm", nil))
	fmt.Println("wasm status:", wasmRec.Code)
	fmt.Println("wasm type:", wasmRec.Header().Get("Content-Type"))
	fmt.Println("wasm encoding:", wasmRec.Header().Get("Content-Encoding"))
	fmt.Println("wasm cache:", wasmRec.Header().Get("Cache-Control"))

	fontRec := httptest.NewRecorder()
	mux.ServeHTTP(fontRec, httptest.NewRequest(http.MethodGet, "/typst/fonts/LibertinusSerif-Regular.otf", nil))
	fmt.Println("font status:", fontRec.Code)
	fmt.Println("font type:", fontRec.Header().Get("Content-Type"))
	fmt.Println("font encoding:", fmt.Sprintf("%q", fontRec.Header().Get("Content-Encoding")))

	stale := httptest.NewRecorder()
	mux.ServeHTTP(stale, httptest.NewRequest(http.MethodGet, "/typst/typst_ts_web_compiler_bg.wasm?v=stale", nil))
	fmt.Println("stale status:", stale.Code)
	// Output:
	// wasm status: 200
	// wasm type: application/wasm
	// wasm encoding: br
	// wasm cache: no-cache
	// font status: 200
	// font type: font/otf
	// font encoding: "br"
	// stale status: 404
}

package lib

// Regenerates the component bundle, the WASM binaries, and the pinned fonts from web/.
// All generated assets are stored brotli-compressed (*.br).
// The bundler lives in web_components; -root is relative to that tool's directory (cmd/bundle).
//go:generate go run -C ../../web_components/cmd/bundle . -root ../../../lariv_typst -brotli -entry web/src/lariv-typst.js=lib/js/lariv-typst.js.br -copy @myriaddreamin/typst-ts-web-compiler/pkg/typst_ts_web_compiler_bg.wasm=lib/wasm/typst_ts_web_compiler_bg.wasm.br -copy @myriaddreamin/typst-ts-renderer/pkg/typst_ts_renderer_bg.wasm=lib/wasm/typst_ts_renderer_bg.wasm.br

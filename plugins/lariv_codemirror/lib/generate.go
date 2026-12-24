package lib

// Regenerate the bundles from web/. The bundler lives in web_components because lariv_typst uses it
// too. -root is relative to that tool's directory (cmd/bundle).
//
// The editor bundle inlines CodeMirror. Language modules and the singleline element are built with
// -shared, so their @codemirror/* and @lezer/* imports resolve to the editor bundle's single copy.
//go:generate go run -C ../../web_components/cmd/bundle . -root ../../../lariv_codemirror -entry web/src/code-textarea.js=lib/js/lariv-input-code-textarea.js.br
//go:generate go run -C ../../web_components/cmd/bundle . -root ../../../lariv_codemirror -shared -entry web/src/singleline.js=lib/js/lariv-codemirror-singleline.js.br -entry web/src/languages/css.js=lib/languages/css.js.br -entry web/src/languages/html.js=lib/languages/html.js.br -entry web/src/languages/js.js=lib/languages/js.js.br -entry web/src/languages/json.js=lib/languages/json.js.br -entry web/src/languages/lua.js=lib/languages/lua.js.br -entry web/src/languages/markdown.js=lib/languages/markdown.js.br -entry web/src/languages/svg.js=lib/languages/svg.js.br -entry web/src/languages/typst.js=lib/languages/typst.js.br -entry web/src/languages/lucene.js=lib/languages/lucene.js.br

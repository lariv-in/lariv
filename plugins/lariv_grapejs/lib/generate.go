package lib

// Regenerate the GrapesJS component bundle and pinned CSS/JS assets from web/. The bundler
// lives in web_components; -root is relative to that tool's directory (cmd/bundle).
//go:generate go run -C ../../web_components/cmd/bundle . -root ../../../lariv_grapejs -entry web/src/lariv-grapejs.js=lib/js/lariv-grapejs.js

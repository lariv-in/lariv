package lib

// Regenerate the jsondiff bundle from web/. The bundler lives in web_components;
// -root is relative to that tool's directory (cmd/bundle).
//go:generate go run -C ../../web_components/cmd/bundle . -root ../../../lariv_jsondiff -entry web/src/lariv-json-diff.js=lib/js/lariv-json-diff.js

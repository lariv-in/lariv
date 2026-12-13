package lib

// The bundler lives in cmd/bundle; -root is relative to that tool's directory.
//go:generate go run -C ../cmd/bundle . -root ../.. -entry web/src/lariv-phone.js=lib/js/lariv-phone.js

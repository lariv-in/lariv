package lib

// Regenerate the component bundle and CSS assets from web/.
// The bundler lives in web_components; -root is relative to that tool's directory (cmd/bundle).
//go:generate go run -C ../../web_components/cmd/bundle . -root ../../../lariv_milkdown -entry web/src/lariv-milkdown.js=lib/js/lariv-milkdown.js -entry web/src/lariv-milkdown-crepe.js=lib/js/lariv-milkdown-crepe.js -entry web/src/crepe.css=lib/css/crepe.css -copy @milkdown/theme-nord/lib/style.css=lib/css/theme-nord.css -copy prosemirror-view/style/prosemirror.css=lib/css/prosemirror.css -copy prosemirror-tables/style/tables.css=lib/css/tables.css

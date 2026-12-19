// Package lib is the lariv.codemirror plugin. It provides the CodeMirror 6 editor elements
// (<lariv-input-code-textarea> and <lariv-codemirror-singleline>) and the language modules
// they dynamically load.
//
// Bus keys published by this plugin:
//
//	codemirror.languages  *map[string]any: language name -> JS module source (string).
//	                      Seeded in Provide with the 9 default languages (css, html, js, json,
//	                      lua, lucene, markdown, svg, typst). A plugin that depends on
//	                      lariv.codemirror adds its own languages in its Provide phase:
//	                      app.SetItem(source, "codemirror", "languages", name)
//	                      RegisterLanguages serves each entry at
//	                      /web-components/lariv-code-language-<name>.js in the Register phase
//	                      and calls webcomponents.RepinVersions so shared imports stay pinned.
//	                      ProvideCodemirrorPhase.End deletes the "codemirror" bus namespace.
package lib

const (
	// BusNamespace is the top-level bus key this plugin owns.
	BusNamespace = "codemirror"
	// LanguagesKey is the collection of language module sources under BusNamespace.
	LanguagesKey = "languages"
)

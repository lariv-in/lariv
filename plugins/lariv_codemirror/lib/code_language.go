package lib

import (
	"fmt"
	"regexp"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// codeLanguageTagPrefix is the component tag prefix that <lariv-input-code-textarea> loads languages from.
const codeLanguageTagPrefix = "lariv-code-language-"

// codeLanguagePattern matches the names registerCodeLanguage accepts in web/src/code/registry.js.
// The name is part of a URL, so it stays a lowercase slug.
var codeLanguagePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// RegisterCodeLanguage serves a language module for <lariv-input-code-textarea language="name">.
// The source is a JavaScript module. When it is evaluated it must call
// registerCodeLanguage(name, factory), imported from "./lariv-input-code-textarea.js".
// The textarea fetches the module the first time a field asks for the language.
func RegisterCodeLanguage(app *core.App, name, source string) error {
	if !codeLanguagePattern.MatchString(name) {
		return fmt.Errorf("code language name %q must match %s", name, codeLanguagePattern)
	}
	return webcomponents.Register(app, webcomponents.Component{Tag: codeLanguageTagPrefix + name, Source: source})
}

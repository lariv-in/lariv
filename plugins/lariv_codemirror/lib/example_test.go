package lib_test

import (
	"fmt"
	"sort"

	"github.com/lariv-in/lariv/core"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleDefaultLanguages() {
	langs, _ := codemirror.DefaultLanguages()
	names := make([]string, 0, len(langs))
	for name := range langs {
		names = append(names, name)
	}
	sort.Strings(names)
	fmt.Println(names)
	// Output:
	// [css html js json lua lucene markdown svg typst]
}

func ExampleRegisterLanguages() {
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")

	_ = (codemirror.ProvideCodemirrorPhase{}).Begin(app)
	// Simulate another plugin contributing a custom language during its Provide phase.
	app.SetItem(
		`import { registerCodeLanguage } from "./lariv-input-code-textarea.js"; registerCodeLanguage("python", () => []);`,
		codemirror.BusNamespace, codemirror.LanguagesKey, "python",
	)
	_ = (codemirror.RegisterCodemirrorPhase{}).Begin(app)

	reg, _ := webcomponents.FromApp(app)
	fmt.Println("textarea:", reg["lariv-input-code-textarea"].Version != "")
	fmt.Println("singleline:", reg["lariv-codemirror-singleline"].Version != "")
	fmt.Println("python:", reg["lariv-code-language-python"].Version != "")
	fmt.Println("typst:", reg["lariv-code-language-typst"].Version != "")
	// Output:
	// textarea: true
	// singleline: true
	// python: true
	// typst: true
}

func ExampleRegisterCodeLanguage() {
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")

	src := `import { registerCodeLanguage } from "./lariv-input-code-textarea.js"; registerCodeLanguage("sql", () => []);`
	fmt.Println("valid slug:", codemirror.RegisterCodeLanguage(app, "sql", src) == nil)
	fmt.Println("uppercase rejected:", codemirror.RegisterCodeLanguage(app, "SQL", src) != nil)
	fmt.Println("underscore rejected:", codemirror.RegisterCodeLanguage(app, "my_sql", src) != nil)
	// Output:
	// valid slug: true
	// uppercase rejected: true
	// underscore rejected: true
}

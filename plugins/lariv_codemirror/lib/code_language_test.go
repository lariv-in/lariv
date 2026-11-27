package lib

import (
	"strings"
	"testing"
)

func TestRegisterCodeLanguage(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	reg := registry(t, app)
	textarea := reg["lariv-input-code-textarea"]

	source := `import { registerCodeLanguage } from "./lariv-input-code-textarea.js";
registerCodeLanguage("python", () => []);`
	if err := RegisterCodeLanguage(app, "python", source); err != nil {
		t.Fatalf("RegisterCodeLanguage: %v", err)
	}
	module, ok := reg["lariv-code-language-python"]
	if !ok {
		t.Fatal("expected lariv-code-language-python")
	}

	for _, bad := range []string{"", "Python", "1py", "my_lang", "a b", "-py"} {
		if err := RegisterCodeLanguage(app, bad, source); err == nil {
			t.Fatalf("RegisterCodeLanguage(%q) succeeded, want an error", bad)
		}
	}
	if err := RegisterCodeLanguage(app, "python", source); err == nil {
		t.Fatal("duplicate RegisterCodeLanguage succeeded, want an error")
	}

	// The loader requests the module without ?v=, and the module imports the textarea by
	// relative path. Serving must pin that import to the textarea's versioned URL, or the page
	// would evaluate a second copy of the bundle.
	body := serve(t, app, "lariv-code-language-python")
	want := "./lariv-input-code-textarea.js?v=" + textarea.Version
	if !strings.Contains(body, want) {
		t.Fatalf("served module does not import %q", want)
	}
	if module.Version == "" {
		t.Fatal("module has no version")
	}
}

func TestDefaultLanguagesServed(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	if err := SeedDefaultLanguages(app); err != nil {
		t.Fatalf("SeedDefaultLanguages: %v", err)
	}
	if err := RegisterLanguages(app); err != nil {
		t.Fatalf("RegisterLanguages: %v", err)
	}
	reg := registry(t, app)
	for _, name := range []string{"css", "html", "js", "markdown", "svg", "typst", "lucene"} {
		tag := "lariv-code-language-" + name
		if _, ok := reg[tag]; !ok {
			t.Fatalf("expected %s in the registry", tag)
		}
		body := serve(t, app, tag)
		// The minifier renames registerCodeLanguage, so check for the language name literal.
		if !strings.Contains(body, `"`+name+`"`) {
			t.Fatalf("%s module does not name its language", name)
		}
	}
}

func TestRegisterLanguagesPinsImportVersions(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	reg := registry(t, app)
	before := reg["lariv-input-code-textarea"].Version

	source := `import { registerCodeLanguage } from "./lariv-input-code-textarea.js";
registerCodeLanguage("python", () => []);`
	app.SetItem(source, BusNamespace, LanguagesKey, "python")
	if err := RegisterLanguages(app); err != nil {
		t.Fatalf("RegisterLanguages: %v", err)
	}
	if reg["lariv-input-code-textarea"].Version != before {
		t.Fatal("the textarea version changed without its source changing")
	}
	if reg["lariv-codemirror-singleline"].Version == "" {
		t.Fatal("singleline has no pinned version")
	}
}

func TestRegisterLanguagesRejectsNonStringSource(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	app.SetItem(42, BusNamespace, LanguagesKey, "python")
	if err := RegisterLanguages(app); err == nil {
		t.Fatal("RegisterLanguages accepted a non-string source")
	}
}

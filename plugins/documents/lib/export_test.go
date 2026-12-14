package lib

import (
	"context"
	"errors"
	"html/template"
	"strings"
	"testing"
	texttemplate "text/template"
	"time"

	"github.com/lariv-in/lariv/core"
	lua "github.com/yuin/gopher-lua"
)

func TestRenderDocumentHTMLDefaultTemplate(t *testing.T) {
	issued := time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC)
	doc := Document{
		ID:             1,
		DocumentNumber: "DOC-2026-001",
		IssuedDate:     &issued,
		Content:        "# Hello World\n\nThis is **bold** and <script>alert(1)</script>.",
	}
	out, err := RenderDocumentHTML(context.Background(), nil, doc, "")
	if err != nil {
		t.Fatalf("RenderDocumentHTML: %v", err)
	}
	if !strings.Contains(out, "<title>DOC-2026-001</title>") {
		t.Errorf("missing document number in title: %s", out)
	}
	if !strings.Contains(out, `<div class="doc-number">DOC-2026-001</div>`) {
		t.Errorf("missing document number in header: %s", out)
	}
	if !strings.Contains(out, `<div class="issued-date">Issued: 2026-12-07</div>`) {
		t.Errorf("missing issued date in header: %s", out)
	}
	if !strings.Contains(out, "<h1") || !strings.Contains(out, "<strong>bold</strong>") {
		t.Errorf("missing rendered markdown HTML: %s", out)
	}
	if strings.Contains(out, "<script>") {
		t.Errorf("unsafe script tag was not stripped: %s", out)
	}
}

func TestRenderDocumentHTMLCustomTemplate(t *testing.T) {
	doc := Document{
		DocumentNumber: "INV-42",
		RevisionNumber: "3",
		Content:        "- Item A\n- Item B",
	}
	tmpl := `<article data-num="{{.DocumentNumber}}" data-rev="{{.RevisionNumber}}">{{.Content}}</article>`
	out, err := RenderDocumentHTML(context.Background(), nil, doc, tmpl)
	if err != nil {
		t.Fatalf("RenderDocumentHTML: %v", err)
	}
	if !strings.Contains(out, `<article data-num="INV-42" data-rev="3">`) {
		t.Errorf("missing custom template wrapper: %s", out)
	}
	if !strings.Contains(out, "<li>Item A") || !strings.Contains(out, "<li>Item B</li>") {
		t.Errorf("missing rendered list item: %s", out)
	}
}

func TestRenderDocumentHTMLDefaultTemplateWithRevision(t *testing.T) {
	doc := Document{
		ID:             2,
		DocumentNumber: "DOC-2026-002",
		RevisionNumber: "2",
		Content:        "Body",
	}
	out, err := RenderDocumentHTML(context.Background(), nil, doc, "")
	if err != nil {
		t.Fatalf("RenderDocumentHTML: %v", err)
	}
	if !strings.Contains(out, `<div class="doc-number">DOC-2026-002 <span class="revision-number">(Rev 2)</span></div>`) {
		t.Errorf("missing revision number in default template header: %s", out)
	}
}

func TestRenderDocumentHTMLInvalidTemplate(t *testing.T) {
	_, err := RenderDocumentHTML(context.Background(), nil, Document{DocumentNumber: "DOC-1"}, "{{.DocumentNumber")
	if err == nil {
		t.Fatal("expected error for invalid template syntax")
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := []struct {
		in   string
		ext  string
		want string
	}{
		{"DOC-001", "html", "DOC-001.html"},
		{"DOC / 2026 #1", ".html", "DOC-2026-1.html"},
		{"   ", "html", "document.html"},
	}
	for _, tc := range cases {
		if got := sanitizeFilename(tc.in, tc.ext); got != tc.want {
			t.Errorf("sanitizeFilename(%q, %q) = %q, want %q", tc.in, tc.ext, got, tc.want)
		}
	}
}

func TestRenderDocumentHTMLLuaMapsAndLists(t *testing.T) {
	doc := Document{
		DocumentNumber: "INV-99",
		LuaScript: `
			local total = 0
			local items = {
				{ name = "Widget", qty = 2, price = 15 },
				{ name = "Gadget", qty = 1, price = 30 },
			}
			for _, it in ipairs(items) do
				total = total + it.qty * it.price
			end
			return {
				customer = { name = "Acme Corp" },
				items = items,
				total = total,
			}
		`,
		Content: "# Invoice for {{.customer.name}}\n\n{{range .items}}- {{.name}}: {{.qty}} x {{.price}}\n{{end}}\nTotal: **{{.total}}**",
	}
	out, err := RenderDocumentHTML(context.Background(), nil, doc, "")
	if err != nil {
		t.Fatalf("RenderDocumentHTML: %v", err)
	}
	for _, want := range []string{"Invoice for Acme Corp", "Widget: 2 x 15", "Gadget: 1 x 30", "<strong>60</strong>"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestLuaSandboxAndLimits(t *testing.T) {
	cases := []struct {
		name   string
		script string
	}{
		{"os blocked", `return { x = os.getenv("PATH") }`},
		{"io blocked", `return { x = io.open("/etc/passwd") }`},
		{"require blocked", `return { x = require("os") }`},
		{"load blocked", `return { x = load("return 1")() }`},
		{"infinite loop", `while true do end; return {}`},
		{"non-table return", `return "hello"`},
		{"syntax error", `return {`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := evalDocumentLua(context.Background(), nil, newLuaCache(), 10*time.Minute, 128, tc.script)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestLuaCacheTTLEvictionAndMaxEntries(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	cache := &luaCompileCache{
		entries: make(map[string]compiledLuaEntry),
		now:     func() time.Time { return now },
	}

	if _, err := cache.getOrCompile(`return { a = 1 }`, 10*time.Minute, 2); err != nil {
		t.Fatalf("compile 1: %v", err)
	}
	now = now.Add(1 * time.Minute)
	if _, err := cache.getOrCompile(`return { a = 2 }`, 10*time.Minute, 2); err != nil {
		t.Fatalf("compile 2: %v", err)
	}
	// Touch entry 1 so entry 2 becomes least recently used.
	now = now.Add(1 * time.Minute)
	if _, err := cache.getOrCompile(`return { a = 1 }`, 10*time.Minute, 2); err != nil {
		t.Fatalf("hit 1: %v", err)
	}
	// Adding entry 3 should evict entry 2 (maxEntries = 2).
	now = now.Add(1 * time.Minute)
	if _, err := cache.getOrCompile(`return { a = 3 }`, 10*time.Minute, 2); err != nil {
		t.Fatalf("compile 3: %v", err)
	}
	if len(cache.entries) != 2 {
		t.Fatalf("cache len = %d, want 2", len(cache.entries))
	}
	if _, ok := cache.entries[`return { a = 2 }`]; ok {
		t.Fatalf("expected entry 2 to be evicted by maxEntries")
	}

	// Advance past 10m TTL from entry 1 and entry 3 creation; both should be evicted.
	now = now.Add(11 * time.Minute)
	if _, err := cache.getOrCompile(`return { a = 4 }`, 10*time.Minute, 2); err != nil {
		t.Fatalf("compile 4: %v", err)
	}
	if len(cache.entries) != 1 {
		t.Fatalf("cache len after TTL eviction = %d, want 1", len(cache.entries))
	}
}

func TestDocumentsLuaCacheSettingsFromConfig(t *testing.T) {
	app := &core.App{}
	app.SetItem(&Config{
		LuaCacheTTL:        "5m",
		LuaCacheMaxEntries: 64,
	}, "config", BusNamespace)
	ttl, maxEntries := documentsLuaCacheSettings(app)
	if ttl != 5*time.Minute || maxEntries != 64 {
		t.Fatalf("got (%v, %d), want (5m, 64)", ttl, maxEntries)
	}

	// Verify renderDocumentHTMLWithCache respects custom template + Lua.
	tmpl, err := template.New("document").Parse(`<div>{{.Content}}</div>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	out, err := renderDocumentHTMLWithCache(context.Background(), nil, newLuaCache(), ttl, maxEntries, Document{
		LuaScript: `return { msg = "configured" }`,
		Content:   `Hello {{.msg}}`,
	}, tmpl)
	if err != nil || !strings.Contains(out, "Hello configured") {
		t.Fatalf("renderDocumentHTMLWithCache = (%q, %v)", out, err)
	}
}

func TestLuaEnvAndTooltipPatching(t *testing.T) {
	app := &core.App{}
	if err := (ProvidePhase{}).Begin(app); err != nil {
		t.Fatalf("ProvidePhase.Begin: %v", err)
	}

	if err := RegisterLuaEnvPatch(app, "a_greeting", func(_ context.Context, _ *core.App, l *lua.LState) error {
		l.SetGlobal("greeting", lua.LString("hello"))
		return nil
	}); err != nil {
		t.Fatalf("RegisterLuaEnvPatch: %v", err)
	}
	if err := RegisterLuaEnvPatch(app, "b_override", func(_ context.Context, _ *core.App, l *lua.LState) error {
		prev := l.GetGlobal("greeting").String()
		l.SetGlobal("greeting", lua.LString(prev+" world"))
		return nil
	}); err != nil {
		t.Fatalf("RegisterLuaEnvPatch: %v", err)
	}

	out, err := RenderDocumentHTML(context.Background(), app, Document{
		LuaScript: `return { msg = greeting }`,
		Content:   `{{.msg}}`,
	}, `<div>{{.Content}}</div>`)
	if err != nil {
		t.Fatalf("RenderDocumentHTML: %v", err)
	}
	if !strings.Contains(out, "hello world") {
		t.Fatalf("expected patched lua global in output, got %q", out)
	}

	if err := RegisterLuaTooltipPatch(app, "custom", func(_ context.Context, _ *core.App, current string) string {
		return current + "\n\nCustom: greeting"
	}); err != nil {
		t.Fatalf("RegisterLuaTooltipPatch: %v", err)
	}
	tooltip := BuildLuaTooltip(context.Background(), app)
	if !strings.Contains(tooltip, DefaultLuaTooltip) || !strings.Contains(tooltip, "Custom: greeting") {
		t.Fatalf("unexpected tooltip: %q", tooltip)
	}

	if err := RegisterLuaEnvPatch(app, "c_fail", func(context.Context, *core.App, *lua.LState) error {
		return errors.New("boom")
	}); err != nil {
		t.Fatalf("RegisterLuaEnvPatch fail: %v", err)
	}
	if _, err := RenderDocumentHTML(context.Background(), app, Document{
		LuaScript: `return { msg = "x" }`,
		Content:   `{{.msg}}`,
	}, `<div>{{.Content}}</div>`); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected patch error, got %v", err)
	}
}

func TestTemplatePatching(t *testing.T) {
	app := &core.App{}
	if err := (ProvidePhase{}).Begin(app); err != nil {
		t.Fatalf("ProvidePhase.Begin: %v", err)
	}
	if err := RegisterTextTemplatePatch(app, "partial", func(_ context.Context, _ *core.App, tmpl *texttemplate.Template) error {
		if tmpl.Lookup("hello") == nil {
			_, err := tmpl.New("hello").Parse(`Hello **{{.name}}**`)
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("RegisterTextTemplatePatch: %v", err)
	}
	if err := RegisterHTMLTemplatePatch(app, "wrapper", func(_ context.Context, _ *core.App, tmpl *template.Template) error {
		if tmpl.Lookup("footer") == nil {
			_, err := tmpl.New("footer").Parse(`<footer>{{.DocumentNumber}}</footer>`)
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("RegisterHTMLTemplatePatch: %v", err)
	}

	out, err := RenderDocumentHTML(context.Background(), app, Document{
		DocumentNumber: "DOC-42",
		LuaScript:      `return { name = "World" }`,
		Content:        `{{template "hello" .}}`,
	}, `<article>{{.Content}}{{template "footer" .}}</article>`)
	if err != nil {
		t.Fatalf("RenderDocumentHTML: %v", err)
	}
	if !strings.Contains(out, "<strong>World</strong>") || !strings.Contains(out, "<footer>DOC-42</footer>") {
		t.Fatalf("unexpected rendered output: %q", out)
	}
}

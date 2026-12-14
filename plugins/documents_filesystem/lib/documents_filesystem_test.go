package lib

import (
	"context"
	"html/template"
	"strings"
	"testing"
	texttemplate "text/template"

	"github.com/lariv-in/lariv/core"
	documents "github.com/lariv-in/lariv/plugins/documents/lib"
	filesystem "github.com/lariv-in/lariv/plugins/filesystem/lib"
	users "github.com/lariv-in/lariv/plugins/users/lib"
	lua "github.com/yuin/gopher-lua"
)

func TestInstallRegistersLuaEnvAndTooltipPatches(t *testing.T) {
	app := &core.App{}
	if err := (documents.ProvidePhase{}).Begin(app); err != nil {
		t.Fatalf("documents ProvidePhase.Begin: %v", err)
	}
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	tooltip := documents.BuildLuaTooltip(context.Background(), app)
	if !strings.Contains(tooltip, "fs.read(path_or_id)") || !strings.Contains(tooltip, "fs.list(path_or_id?)") || !strings.Contains(tooltip, "require(module)") || !strings.Contains(tooltip, `{{ template "/path/or/id" . }}`) {
		t.Fatalf("tooltip missing fs/require/template docs: %q", tooltip)
	}

	out, err := documents.RenderDocumentHTML(context.Background(), app, documents.Document{
		LuaScript: `return { has_fs = (type(fs) == "table" and type(fs.read) == "function" and type(fs.list) == "function" and type(fs.stat) == "function" and type(fs.exists) == "function" and type(require) == "function") }`,
		Content:   `{{.has_fs}}`,
	}, `<div>{{.Content}}</div>`)
	if err != nil {
		t.Fatalf("RenderDocumentHTML: %v", err)
	}
	if !strings.Contains(out, "true") {
		t.Fatalf("expected fs table in lua sandbox, got %q", out)
	}
}

func TestActorFromBus(t *testing.T) {
	app := &core.App{}
	if got := actorFromBus(app, context.Background()); got != (users.Actor{}) {
		t.Fatalf("expected anonymous actor, got %+v", got)
	}

	type actorKey struct{}
	app.SetItem(currentUserFunc(func(ctx context.Context) (int64, string, bool, bool) {
		a, ok := ctx.Value(actorKey{}).(users.Actor)
		if !ok || a.UserID == 0 {
			return 0, "", false, false
		}
		return a.UserID, a.Role, a.Superuser, true
	}), "users", "current_user")

	if got := actorFromBus(app, context.Background()); got != (users.Actor{}) {
		t.Fatalf("expected anonymous actor when context has no user, got %+v", got)
	}

	ctx := context.WithValue(context.Background(), actorKey{}, users.Actor{UserID: 7, Role: "editor", Superuser: false})
	got := actorFromBus(app, ctx)
	if got.UserID != 7 || got.Role != "editor" || got.Superuser {
		t.Fatalf("unexpected actor: %+v", got)
	}
}

func TestSlashPathRoundTrip(t *testing.T) {
	ltree, err := encodeSlashPath("reports/2026/q1-summary.txt")
	if err != nil {
		t.Fatalf("encodeSlashPath: %v", err)
	}
	got := decodeSlashPath(ltree)
	if got != "/reports/2026/q1-summary.txt" {
		t.Fatalf("decodeSlashPath(%q) = %q", ltree, got)
	}
}

func TestNodeToLuaTable(t *testing.T) {
	ltree, err := encodeSlashPath("docs/readme.md")
	if err != nil {
		t.Fatalf("encodeSlashPath: %v", err)
	}
	size := int64(42)
	n := filesystem.Node{
		ID:          12,
		Path:        ltree,
		IsDirectory: false,
		SizeBytes:   &size,
	}
	l := lua.NewState()
	defer l.Close()

	tbl := nodeToLuaTable(l, n)
	if got := tbl.RawGetString("id").(lua.LNumber); got != 12 {
		t.Fatalf("id = %v, want 12", got)
	}
	if got := tbl.RawGetString("name").String(); got != "readme.md" {
		t.Fatalf("name = %q, want readme.md", got)
	}
	if got := tbl.RawGetString("path").String(); got != "/docs/readme.md" {
		t.Fatalf("path = %q, want /docs/readme.md", got)
	}
	if got := tbl.RawGetString("is_dir").(lua.LBool); bool(got) {
		t.Fatalf("is_dir = true, want false")
	}
	if got := tbl.RawGetString("size").(lua.LNumber); got != 42 {
		t.Fatalf("size = %v, want 42", got)
	}
}

func TestRequireCandidates(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"utils", []string{"/utils.lua", "/utils"}},
		{"lib.utils", []string{"/lib/utils.lua", "/lib.utils.lua", "/lib.utils"}},
		{"lib/utils.lua", []string{"/lib/utils.lua"}},
		{"/lib/utils", []string{"/lib/utils", "/lib/utils.lua"}},
		{"/lib/utils.lua", []string{"/lib/utils.lua"}},
	}
	for _, tc := range cases {
		got := requireCandidates(tc.in)
		if len(got) != len(tc.want) {
			t.Fatalf("requireCandidates(%q) = %v, want %v", tc.in, got, tc.want)
		}
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Fatalf("requireCandidates(%q)[%d] = %q, want %q", tc.in, i, got[i], tc.want[i])
			}
		}
	}
}

func TestCollectTemplateRefsAndDefinedSkip(t *testing.T) {
	tmpl, err := texttemplate.New("main").Parse(`
		{{define "local"}}ok{{end}}
		{{template "local" .}}
		{{if true}}{{template "/partials/header.md" .}}{{else}}{{template "42" .}}{{end}}
	`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	refs := collectTemplateRefs(tmpl.Tree.Root)
	if len(refs) != 3 || refs[0] != "local" || refs[1] != "/partials/header.md" || refs[2] != "42" {
		t.Fatalf("unexpected refs: %v", refs)
	}

	// Inline-only templates should succeed without a DB pool.
	inlineText, err := texttemplate.New("inline").Parse(`{{define "a"}}hi{{end}}{{template "a" .}}`)
	if err != nil {
		t.Fatalf("parse inlineText: %v", err)
	}
	if err := patchTextTemplate(context.Background(), &core.App{}, inlineText); err != nil {
		t.Fatalf("patchTextTemplate inline: %v", err)
	}

	inlineHTML, err := template.New("inline").Parse(`{{define "a"}}hi{{end}}{{template "a" .}}`)
	if err != nil {
		t.Fatalf("parse inlineHTML: %v", err)
	}
	if err := patchHTMLTemplate(context.Background(), &core.App{}, inlineHTML); err != nil {
		t.Fatalf("patchHTMLTemplate inline: %v", err)
	}
}

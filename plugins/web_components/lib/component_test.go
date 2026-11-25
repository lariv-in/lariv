package lib

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
)

func TestRegisterAcceptsValidTag(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := Register(app, Component{Tag: "user-card", Source: "export {}"}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	c, ok := reg["user-card"]
	if !ok {
		t.Fatal("expected user-card in registry")
	}
	sum := sha256.Sum256([]byte("export {}"))
	want := hex.EncodeToString(sum[:])
	if c.Version != want {
		t.Fatalf("Version = %q, want %q", c.Version, want)
	}
	path := mustScriptPath(t, routedApp(t), c)
	if !strings.HasPrefix(path, "/web-components/user-card.js?v=") {
		t.Fatalf("ScriptPath = %q", path)
	}
	if !strings.HasSuffix(path, want) {
		t.Fatalf("ScriptPath missing version: %q", path)
	}
}

func TestRegisterRejectsDuplicatesEmptyAndIllegal(t *testing.T) {
	t.Parallel()
	app := newTestApp()

	if err := Register(app, Component{Tag: "user-card", Source: ""}); err == nil {
		t.Fatal("expected error for empty source")
	}
	if err := Register(app, Component{Tag: "UserCard", Source: "x"}); err == nil {
		t.Fatal("expected error for uppercase tag")
	}
	if err := Register(app, Component{Tag: "usercard", Source: "x"}); err == nil {
		t.Fatal("expected error for tag without hyphen")
	}
	if err := Register(app, Component{Tag: "font-face", Source: "x"}); err == nil {
		t.Fatal("expected error for reserved tag")
	}
	if err := Register(app, Component{Tag: "user-card", Source: "x"}); err != nil {
		t.Fatalf("first Register: %v", err)
	}
	if err := Register(app, Component{Tag: "user-card", Source: "y"}); err == nil {
		t.Fatal("expected duplicate error")
	}
}

func newTestApp() *core.App {
	app := &core.App{}
	app.SetItem(&map[string]Component{}, "web_components")
	return app
}

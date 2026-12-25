package lib

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestGetCurrentUserToolAndScriptBinding(t *testing.T) {
	app := newTestApp(t)
	if err := scriptenv.Install(app); err != nil {
		t.Fatal(err)
	}
	installScriptBindings(app)

	def, ok := GetTool(app, "get_current_user")
	if !ok {
		t.Fatal("get_current_user tool not registered")
	}

	// Unauthenticated call fails cleanly.
	if _, err := def.Execute(context.Background(), app, ToolContext{}, nil); err == nil {
		t.Fatal("expected error without authenticated user")
	}

	// Authenticated tool call falls back to ToolContext when DB pool is nil.
	res, err := def.Execute(context.Background(), app, ToolContext{
		UserID:    42,
		Role:      "admin",
		Superuser: true,
	}, nil)
	if err != nil {
		t.Fatalf("get_current_user execute: %v", err)
	}
	m := res.(map[string]any)
	if m["id"] != int64(42) || m["role"] != "admin" || m["is_superuser"] != true {
		t.Fatalf("unexpected user result: %#v", m)
	}

	// Script env binding is discoverable and executable with actor context.
	listDef, _ := GetTool(app, "list_script_env")
	listRes, err := listDef.Execute(context.Background(), app, ToolContext{}, nil)
	if err != nil {
		t.Fatalf("list_script_env: %v", err)
	}
	found := false
	for _, n := range listRes.(map[string]any)["names"].([]string) {
		if n == "lariv.get_current_user" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected lariv.get_current_user in list_script_env: %v", listRes)
	}

	runDef, _ := GetTool(app, "run_script")
	scriptRes, err := runDef.Execute(context.Background(), app, ToolContext{
		UserID: 7,
		Role:   "staff",
	}, json.RawMessage(`{"source":"return lariv.get_current_user()"}`))
	if err != nil {
		t.Fatalf("run_script lariv.get_current_user: %v", err)
	}
	sr := scriptRes.(map[string]any)["result"].(map[string]any)
	if sr["id"] != int64(7) || sr["role"] != "staff" || sr["is_superuser"] != false {
		t.Fatalf("unexpected script result: %#v", sr)
	}

	// Custom HTML formatter renders user details cleanly.
	html := renderToolHTML(context.Background(), app, "get_current_user", true, json.RawMessage(`{"id":42,"name":"Alice","email":"alice@example.com","phone":"+919876543210","role":"admin","is_superuser":true,"timezone":"Asia/Kolkata","last_login_time":"2026-12-25T07:00:00Z"}`))
	for _, want := range []string{
		"Alice",
		"#42",
		"alice@example.com",
		"+919876543210",
		"admin",
		"(superuser)",
		"Asia/Kolkata",
		"Last Login:",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("formatter missing %q in:\n%s", want, html)
		}
	}
}

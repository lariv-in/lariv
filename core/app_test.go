package core

import "testing"

func TestPopItem(t *testing.T) {
	app := &App{}

	if v, ok := app.PopItem[string](); ok || v != "" {
		t.Fatalf("PopItem with no keys = (%q, %v), want (\"\", false)", v, ok)
	}

	if v, ok := app.PopItem[string]("missing", "nested", "key"); ok || v != "" {
		t.Fatalf("PopItem missing = (%q, %v), want (\"\", false)", v, ok)
	}
	if len(*app) != 0 {
		t.Fatalf("PopItem on missing path mutated app: %#v", *app)
	}

	app.SetItem("hello", "ns", "key")
	if v, ok := app.PopItem[int]("ns", "key"); ok || v != 0 {
		t.Fatalf("PopItem type mismatch = (%d, %v), want (0, false)", v, ok)
	}
	if v, ok := app.GetItem[string]("ns", "key"); !ok || v != "hello" {
		t.Fatalf("PopItem type mismatch deleted value: (%q, %v)", v, ok)
	}

	if v, ok := app.PopItem[string]("ns", "key"); !ok || v != "hello" {
		t.Fatalf("PopItem existing = (%q, %v), want (\"hello\", true)", v, ok)
	}
	if _, ok := app.GetItem[string]("ns", "key"); ok {
		t.Fatal("PopItem did not delete key")
	}
}

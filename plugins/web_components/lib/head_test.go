package lib

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestHeadNodesValidationAndOrdering(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	if err := AddHeadNode(app, HeadNode{Key: "a", Fragment: "f"}); err == nil {
		t.Fatal("expected error when head_nodes not seeded")
	}
	SeedHeadNodes(app)
	if err := AddHeadNode(app, HeadNode{Key: "", Fragment: "f"}); err == nil {
		t.Fatal("expected error for empty key")
	}
	if err := AddHeadNode(app, HeadNode{Key: "a", Fragment: ""}); err == nil {
		t.Fatal("expected error for empty fragment")
	}
	if err := AddHeadNode(app, HeadNode{Key: "b", Order: 20, Fragment: "frag.b"}); err != nil {
		t.Fatalf("AddHeadNode b: %v", err)
	}
	if err := AddHeadNode(app, HeadNode{Key: "b", Order: 10, Fragment: "frag.b2"}); err == nil {
		t.Fatal("expected duplicate key error")
	}
	if err := AddHeadNode(app, HeadNode{Key: "a2", Order: 10, Fragment: "frag.a2"}); err != nil {
		t.Fatalf("AddHeadNode a2: %v", err)
	}
	if err := AddHeadNode(app, HeadNode{Key: "a1", Order: 10, Fragment: "frag.a1"}); err != nil {
		t.Fatalf("AddHeadNode a1: %v", err)
	}
	if err := AddHeadNode(app, HeadNode{Key: "nil", Order: 5, Fragment: "frag.nil"}); err != nil {
		t.Fatalf("AddHeadNode nil: %v", err)
	}

	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	for name, out := range map[string]string{
		"frag.a1": `<meta name="a1">`,
		"frag.a2": `<meta name="a2">`,
		"frag.b":  `<meta name="b">`,
	} {
		text := out
		if err := httplib.Register(app, name, httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
			return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
				_, err := io.WriteString(w, text)
				return err
			})
		})); err != nil {
			t.Fatalf("Register %s: %v", name, err)
		}
	}
	if err := httplib.Register(app, "frag.nil", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return nil
	})); err != nil {
		t.Fatalf("Register frag.nil: %v", err)
	}

	got, err := RenderHeadNodes(app, context.Background())
	if err != nil {
		t.Fatalf("RenderHeadNodes: %v", err)
	}
	want := `<meta name="a1"><meta name="a2"><meta name="b">`
	if got != want {
		t.Fatalf("RenderHeadNodes = %q, want %q", got, want)
	}
}

func TestSlotInjectsHeadNodes(t *testing.T) {
	t.Parallel()
	app := routedApp(t)
	SeedHeadNodes(app)
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	if err := httplib.Register(app, "test.head", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, `<link rel="manifest" href="/app.webmanifest">`)
			return err
		})
	})); err != nil {
		t.Fatalf("Register frag: %v", err)
	}
	if err := AddHeadNode(app, HeadNode{Key: "test", Order: 1, Fragment: "test.head"}); err != nil {
		t.Fatalf("AddHeadNode: %v", err)
	}

	ctx := httplib.ContextWithApp(context.Background(), app)
	var withSlot bytes.Buffer
	err := templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if _, err := io.WriteString(w, `<!DOCTYPE html><html><head><title>App</title>`); err != nil {
			return err
		}
		if err := Slot().Render(ctx, w); err != nil {
			return err
		}
		_, err := io.WriteString(w, `</head><body><user-card></user-card></body></html>`)
		return err
	}).Render(ctx, &withSlot)
	if err != nil {
		t.Fatalf("Slot render: %v", err)
	}
	if !strings.Contains(withSlot.String(), `<link rel="manifest" href="/app.webmanifest">`) {
		t.Fatalf("missing head node in full doc with Slot: %s", withSlot.String())
	}
}

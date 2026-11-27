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

func TestDocumentInjectsHeadNodesOnlyOnFullDocuments(t *testing.T) {
	t.Parallel()
	app := routedApp(t)
	SeedHeadNodes(app)
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	if err := Register(app, Component{Tag: "user-card", Source: "export class UserCard extends HTMLElement {}"}); err != nil {
		t.Fatalf("Register: %v", err)
	}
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
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	// 1. Full document with Slot() inside <head>.
	var withSlot bytes.Buffer
	err = Document(app, reg, templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if _, err := io.WriteString(w, `<!DOCTYPE html><html><head><title>App</title>`); err != nil {
			return err
		}
		if err := Slot().Render(ctx, w); err != nil {
			return err
		}
		_, err := io.WriteString(w, `</head><body><user-card></user-card></body></html>`)
		return err
	})).Render(context.Background(), &withSlot)
	if err != nil {
		t.Fatalf("Document withSlot: %v", err)
	}
	if !strings.Contains(withSlot.String(), `<link rel="manifest" href="/app.webmanifest">`) {
		t.Fatalf("missing head node in full doc with Slot: %s", withSlot.String())
	}

	// 2. Full document without Slot().
	var noSlot bytes.Buffer
	err = Document(app, reg, templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, `<!DOCTYPE html><html><head><title>App</title></head><body><p>ok</p></body></html>`)
		return err
	})).Render(context.Background(), &noSlot)
	if err != nil {
		t.Fatalf("Document noSlot: %v", err)
	}
	if !strings.Contains(noSlot.String(), `<link rel="manifest" href="/app.webmanifest">`) {
		t.Fatalf("missing head node in full doc without Slot: %s", noSlot.String())
	}

	// 3. Partial fragment: must NOT inject head nodes.
	var partial bytes.Buffer
	err = Document(app, reg, templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, `<user-card></user-card>`)
		return err
	})).Render(context.Background(), &partial)
	if err != nil {
		t.Fatalf("Document partial: %v", err)
	}
	if strings.Contains(partial.String(), `rel="manifest"`) {
		t.Fatalf("head node leaked into partial fragment: %s", partial.String())
	}
}

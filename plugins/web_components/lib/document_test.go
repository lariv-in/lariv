package lib

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

func TestDocumentFillsSlot(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := Register(app, Component{Tag: "user-card", Source: "export class UserCard extends HTMLElement {}"}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	page := templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		_, err := io.WriteString(w, `<html><head>`)
		if err != nil {
			return err
		}
		if err := Slot().Render(ctx, w); err != nil {
			return err
		}
		_, err = io.WriteString(w, `</head><body><user-card></user-card></body></html>`)
		return err
	})

	var buf bytes.Buffer
	ctx := templ.WithNonce(context.Background(), "n1")
	if err := Document(routedApp(t), reg, page).Render(ctx, &buf); err != nil {
		t.Fatalf("Document: %v", err)
	}
	out := buf.String()
	if strings.Contains(out, slotMarker) {
		t.Fatal("slot marker still present")
	}
	c := reg["user-card"]
	if !strings.Contains(out, mustScriptPath(t, routedApp(t), c)) {
		t.Fatalf("missing script path in %s", out)
	}
	if !strings.Contains(out, `nonce="n1"`) {
		t.Fatalf("missing nonce in %s", out)
	}
}

func TestDocumentNotFoundWritesNothing(t *testing.T) {
	t.Parallel()
	page := templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		_, err := io.WriteString(w, slotMarker+`<missing-thing></missing-thing>`)
		return err
	})
	var buf bytes.Buffer
	err := Document(routedApp(t), Registry{}, page).Render(context.Background(), &buf)
	var notFound *NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("error = %v, want NotFoundError", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("wrote %q, want empty", buf.String())
	}
}

func TestDocumentInjectsHeadAndFragmentWithoutSlot(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := Register(app, Component{Tag: "user-card", Source: "export class UserCard extends HTMLElement {}"}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	rApp := routedApp(t)
	scriptPath := mustScriptPath(t, rApp, reg["user-card"])

	fullPage := templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		_, err := io.WriteString(w, `<!DOCTYPE html><html><head><title>T</title></head><body><user-card></user-card></body></html>`)
		return err
	})
	var fullBuf bytes.Buffer
	if err := Document(rApp, reg, fullPage).Render(context.Background(), &fullBuf); err != nil {
		t.Fatalf("Document fullPage: %v", err)
	}
	fullOut := fullBuf.String()
	if idx, headClose := strings.Index(fullOut, scriptPath), strings.Index(fullOut, `</head>`); idx < 0 || headClose < 0 || idx > headClose {
		t.Fatalf("expected script in <head>, got %s", fullOut)
	}

	frag := templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		_, err := io.WriteString(w, `<user-card></user-card>`)
		return err
	})
	var fragBuf bytes.Buffer
	if err := Document(rApp, reg, frag).Render(context.Background(), &fragBuf); err != nil {
		t.Fatalf("Document frag: %v", err)
	}
	fragOut := fragBuf.String()
	if idx, cardIdx := strings.Index(fragOut, scriptPath), strings.Index(fragOut, `<user-card>`); idx < 0 || cardIdx < 0 || idx > cardIdx {
		t.Fatalf("expected script at top of fragment, got %s", fragOut)
	}
}

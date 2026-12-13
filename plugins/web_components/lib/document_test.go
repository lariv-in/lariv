package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/a-h/templ"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestSlotRendersRoutesVersionsAndRuntime(t *testing.T) {
	t.Parallel()
	app := routedApp(t)
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := Register(app, Component{Tag: "user-card", Source: "export class UserCard extends HTMLElement {}"}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	ctx := httplib.ContextWithApp(templ.WithNonce(context.Background(), "n1"), app)
	var buf bytes.Buffer
	if err := Slot().Render(ctx, &buf); err != nil {
		t.Fatalf("Slot: %v", err)
	}
	out := buf.String()

	rtPath := mustScriptPath(t, app, reg["lariv-runtime"])
	for _, want := range []string{
		`data-lariv-routes`,
		`data-lariv-versions`,
		`<script type="module" src="` + rtPath + `" nonce="n1"></script>`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("Slot output missing %q:\n%s", want, out)
		}
	}

	// Extract and verify versions JSON block.
	startMarker := `<script type="application/json" data-lariv-versions>`
	start := strings.Index(out, startMarker)
	end := strings.Index(out[start:], `</script>`)
	var versions map[string]string
	if err := json.Unmarshal([]byte(out[start+len(startMarker):start+end]), &versions); err != nil {
		t.Fatalf("unmarshal versions: %v", err)
	}
	if versions["user-card"] != reg["user-card"].Version {
		t.Fatalf("versions[user-card] = %q, want %q", versions["user-card"], reg["user-card"].Version)
	}
	if versions["lariv-runtime"] != reg["lariv-runtime"].Version {
		t.Fatalf("versions[lariv-runtime] = %q, want %q", versions["lariv-runtime"], reg["lariv-runtime"].Version)
	}
}

func TestSlotNoAppIsNoop(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	if err := Slot().Render(context.Background(), &buf); err != nil {
		t.Fatalf("Slot: %v", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("expected empty output without app in ctx, got %q", buf.String())
	}
}

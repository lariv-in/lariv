package lib

import (
	"errors"
	"strings"
	"testing"
)

func TestScanFindsCustomElements(t *testing.T) {
	t.Parallel()
	html := `
<!DOCTYPE html>
<html>
<head><!--lariv:web-components--></head>
<body>
  <div></div>
  <user-card></user-card>
  <user-card></user-card>
  <button is="fancy-button"></button>
  <script>const x = "<other-thing></other-thing>";</script>
  <font-face></font-face>
</body>
</html>`
	result, err := scanHTML([]byte(html))
	if err != nil {
		t.Fatalf("scanHTML: %v", err)
	}
	if result.slotCount != 1 {
		t.Fatalf("slotCount = %d, want 1", result.slotCount)
	}
	got := strings.Join(result.tags, ",")
	want := "user-card,fancy-button"
	if got != want {
		t.Fatalf("tags = %q, want %q", got, want)
	}
}

func TestCheckMissingComponent(t *testing.T) {
	t.Parallel()
	reg := Registry{
		"user-card": {Tag: "user-card", Source: "x", Version: "abc"},
	}
	err := Check([]byte(`<user-card></user-card><missing-thing></missing-thing>`), reg)
	var notFound *NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("error = %v, want NotFoundError", err)
	}
	if len(notFound.Tags) != 1 || notFound.Tags[0] != "missing-thing" {
		t.Fatalf("Tags = %#v", notFound.Tags)
	}
}

func TestFillSlotInjectsScripts(t *testing.T) {
	t.Parallel()
	reg := Registry{
		"user-card": {Tag: "user-card", Source: "x", Version: "abc"},
		"other-el":  {Tag: "other-el", Source: "y", Version: "def"},
	}
	in := `<html><head>` + slotMarker + `</head><body><other-el></other-el><user-card></user-card></body></html>`
	out, err := fillSlot(routedApp(t), []byte(in), reg, "nonce-1")
	if err != nil {
		t.Fatalf("fillSlot: %v", err)
	}
	s := string(out)
	if strings.Contains(s, slotMarker) {
		t.Fatal("slot marker still present")
	}
	if !strings.Contains(s, `/web-components/other-el.js?v=def`) {
		t.Fatalf("missing other-el script: %s", s)
	}
	if !strings.Contains(s, `/web-components/user-card.js?v=abc`) {
		t.Fatalf("missing user-card script: %s", s)
	}
	if !strings.Contains(s, `nonce="nonce-1"`) {
		t.Fatalf("missing nonce: %s", s)
	}
	otherIdx := strings.Index(s, "other-el.js")
	userIdx := strings.Index(s, "user-card.js")
	if otherIdx < 0 || userIdx < 0 || otherIdx > userIdx {
		t.Fatalf("expected first-seen order, got %s", s)
	}
}

func TestFillSlotErrors(t *testing.T) {
	t.Parallel()
	reg := Registry{
		"user-card": {Tag: "user-card", Source: "x", Version: "abc"},
	}

	_, err := fillSlot(routedApp(t), []byte(`<user-card></user-card>`), reg, "")
	var slotErr *SlotError
	if !errors.As(err, &slotErr) {
		t.Fatalf("missing slot: got %v", err)
	}

	_, err = fillSlot(routedApp(t), []byte(slotMarker+slotMarker+`<user-card></user-card>`), reg, "")
	if !errors.As(err, &slotErr) {
		t.Fatalf("duplicate slot: got %v", err)
	}

	_, err = fillSlot(routedApp(t), []byte(slotMarker+`<missing-thing></missing-thing>`), reg, "")
	var notFound *NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("missing component: got %v", err)
	}
}

func TestFillSlotRemovesUnusedSlot(t *testing.T) {
	t.Parallel()
	in := `<html><head>` + slotMarker + `</head><body><div></div></body></html>`
	out, err := fillSlot(routedApp(t), []byte(in), Registry{}, "")
	if err != nil {
		t.Fatalf("fillSlot: %v", err)
	}
	if strings.Contains(string(out), slotMarker) {
		t.Fatalf("slot should be removed: %s", out)
	}
	if !strings.Contains(string(out), "<div></div>") {
		t.Fatalf("body changed: %s", out)
	}
}

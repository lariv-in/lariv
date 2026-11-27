package lib

import (
	"context"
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
	out, err := fillSlot(routedApp(t), context.Background(), []byte(in), reg, "nonce-1")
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
	headCloseIdx := strings.Index(s, "</head>")
	if otherIdx < 0 || userIdx < 0 || otherIdx > userIdx {
		t.Fatalf("expected first-seen order, got %s", s)
	}
	if headCloseIdx < 0 || userIdx > headCloseIdx {
		t.Fatalf("expected scripts inside </head>, got %s", s)
	}
}

func TestFillSlotErrors(t *testing.T) {
	t.Parallel()
	reg := Registry{
		"user-card": {Tag: "user-card", Source: "x", Version: "abc"},
	}

	_, err := fillSlot(routedApp(t), context.Background(), []byte(slotMarker+slotMarker+`<user-card></user-card>`), reg, "")
	var slotErr *SlotError
	if !errors.As(err, &slotErr) {
		t.Fatalf("duplicate slot: got %v", err)
	}

	_, err = fillSlot(routedApp(t), context.Background(), []byte(slotMarker+`<missing-thing></missing-thing>`), reg, "")
	var notFound *NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("missing component: got %v", err)
	}
}

func TestFillSlotRemovesUnusedSlot(t *testing.T) {
	t.Parallel()
	in := `<html><head>` + slotMarker + `</head><body><div></div></body></html>`
	out, err := fillSlot(routedApp(t), context.Background(), []byte(in), Registry{}, "")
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

func TestFillSlotInjectsIntoHeadWithoutSlot(t *testing.T) {
	t.Parallel()
	reg := Registry{
		"user-card": {Tag: "user-card", Source: "x", Version: "abc"},
	}
	in := `<!DOCTYPE html><html><head><title>Hi</title></head><body><user-card></user-card></body></html>`
	out, err := fillSlot(routedApp(t), context.Background(), []byte(in), reg, "n1")
	if err != nil {
		t.Fatalf("fillSlot: %v", err)
	}
	s := string(out)
	routesIdx := strings.Index(s, `data-lariv-routes`)
	scriptIdx := strings.Index(s, `/web-components/user-card.js?v=abc`)
	headCloseIdx := strings.Index(s, `</head>`)
	if routesIdx < 0 || scriptIdx < 0 || headCloseIdx < 0 {
		t.Fatalf("unexpected output: %s", s)
	}
	if !(routesIdx < scriptIdx && scriptIdx < headCloseIdx) {
		t.Fatalf("expected routes and script before </head>: %s", s)
	}
}

func TestFillSlotMovesBottomSlotToHead(t *testing.T) {
	t.Parallel()
	reg := Registry{
		"user-card": {Tag: "user-card", Source: "x", Version: "abc"},
	}
	in := `<html><head><title>Hi</title></head><body><user-card></user-card>` + slotMarker + `</body></html>`
	out, err := fillSlot(routedApp(t), context.Background(), []byte(in), reg, "")
	if err != nil {
		t.Fatalf("fillSlot: %v", err)
	}
	s := string(out)
	if strings.Contains(s, slotMarker) {
		t.Fatalf("bottom slot marker left in output: %s", s)
	}
	routesIdx := strings.Index(s, `data-lariv-routes`)
	scriptIdx := strings.Index(s, `/web-components/user-card.js?v=abc`)
	headCloseIdx := strings.Index(s, `</head>`)
	if !(routesIdx >= 0 && routesIdx < scriptIdx && scriptIdx < headCloseIdx) {
		t.Fatalf("expected routes and script moved into <head>: %s", s)
	}
}

func TestFillSlotPrependsToPartialFragment(t *testing.T) {
	t.Parallel()
	reg := Registry{
		"user-card": {Tag: "user-card", Source: "x", Version: "abc"},
	}
	for _, in := range []string{
		`<user-card></user-card>`,
		`<user-card></user-card>` + slotMarker,
	} {
		out, err := fillSlot(routedApp(t), context.Background(), []byte(in), reg, "")
		if err != nil {
			t.Fatalf("fillSlot(%q): %v", in, err)
		}
		s := string(out)
		if strings.Contains(s, slotMarker) {
			t.Fatalf("slot marker left in output: %s", s)
		}
		routesIdx := strings.Index(s, `data-lariv-routes`)
		scriptIdx := strings.Index(s, `/web-components/user-card.js?v=abc`)
		cardIdx := strings.Index(s, `<user-card>`)
		if !strings.HasPrefix(s, `<script `) || !(routesIdx >= 0 && routesIdx < scriptIdx && scriptIdx < cardIdx) {
			t.Fatalf("expected routes and script prepended before <user-card>: %s", s)
		}
	}
}

func TestFillSlotCreatesHeadAfterHTMLTag(t *testing.T) {
	t.Parallel()
	reg := Registry{
		"user-card": {Tag: "user-card", Source: "x", Version: "abc"},
	}
	in := `<!DOCTYPE html><html><body><user-card></user-card></body></html>`
	out, err := fillSlot(routedApp(t), context.Background(), []byte(in), reg, "")
	if err != nil {
		t.Fatalf("fillSlot: %v", err)
	}
	s := string(out)
	if !strings.HasPrefix(s, `<!DOCTYPE html><html><head>`) {
		t.Fatalf("expected <head> created right after <html>, got: %s", s)
	}
	headCloseIdx := strings.Index(s, `</head>`)
	bodyIdx := strings.Index(s, `<body>`)
	scriptIdx := strings.Index(s, `/web-components/user-card.js?v=abc`)
	if !(scriptIdx > 0 && scriptIdx < headCloseIdx && headCloseIdx < bodyIdx) {
		t.Fatalf("expected script inside created <head>: %s", s)
	}
}

func TestFillSlotIgnoresHeadCloseInScriptOrComment(t *testing.T) {
	t.Parallel()
	reg := Registry{
		"user-card": {Tag: "user-card", Source: "x", Version: "abc"},
	}
	in := `<html><head><script>const s = "</head>";</script><!-- </head> --></head><body><user-card></user-card></body></html>`
	out, err := fillSlot(routedApp(t), context.Background(), []byte(in), reg, "")
	if err != nil {
		t.Fatalf("fillSlot: %v", err)
	}
	s := string(out)
	scriptIdx := strings.Index(s, `/web-components/user-card.js?v=abc`)
	realHeadClose := strings.Index(s, `</head><body>`)
	if scriptIdx < 0 || realHeadClose < 0 || scriptIdx > realHeadClose {
		t.Fatalf("expected script before real </head>, got: %s", s)
	}
	commentIdx := strings.Index(s, `<!-- </head> -->`)
	if scriptIdx < commentIdx {
		t.Fatalf("injected before fake </head> in comment: %s", s)
	}
}

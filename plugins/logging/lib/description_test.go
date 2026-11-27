package lib

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestLogDescriptionSides(t *testing.T) {
	row := json.RawMessage(`{"name":"a"}`)

	left, right := LogDescriptionSides("Create", row)
	if left != "null" || right != `{"name":"a"}` {
		t.Fatalf("Create got (%q, %q)", left, right)
	}

	left, right = LogDescriptionSides("Delete", row)
	if left != `{"name":"a"}` || right != "null" {
		t.Fatalf("Delete got (%q, %q)", left, right)
	}

	update := json.RawMessage(`{"before":{"name":"a","n":1},"after":{"name":"b","n":1}}`)
	left, right = LogDescriptionSides("Update", update)
	var lv, rv map[string]any
	if err := json.Unmarshal([]byte(left), &lv); err != nil {
		t.Fatalf("unmarshal left: %v", err)
	}
	if err := json.Unmarshal([]byte(right), &rv); err != nil {
		t.Fatalf("unmarshal right: %v", err)
	}
	if !reflect.DeepEqual(lv, map[string]any{"name": "a", "n": float64(1)}) {
		t.Fatalf("unexpected left: %#v", lv)
	}
	if !reflect.DeepEqual(rv, map[string]any{"name": "b", "n": float64(1)}) {
		t.Fatalf("unexpected right: %#v", rv)
	}

	legacy := json.RawMessage(`{"name":{"from":"a","to":"b"}}`)
	left, right = LogDescriptionSides("Update", legacy)
	if left != `{"name":"a"}` || right != `{"name":"b"}` {
		t.Fatalf("legacy Update got (%q, %q)", left, right)
	}

	// Verify script tags inside JSON are escaped as \u003c.
	xss := json.RawMessage(`{"note":"</script>"}`)
	_, right = LogDescriptionSides("Create", xss)
	if strings.Contains(right, "</script>") {
		t.Fatalf("expected escaped script tag, got %s", right)
	}
	if !strings.Contains(right, `\u003c/script\u003e`) {
		t.Fatalf("expected \\u003c escaping, got %s", right)
	}

	// Malformed JSON falls back safely.
	left, right = LogDescriptionSides("Create", json.RawMessage(`{bad`))
	if left != "null" || right != "null" {
		t.Fatalf("malformed got (%q, %q)", left, right)
	}
}

package lib

import (
	"strings"
	"testing"
)

func TestDefaultTemplatesRenderSampleFields(t *testing.T) {
	in, err := renderTypst(defaultInTemplate, sampleDoc(kindIn, preferences{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"SM-2026-1", "Sample customer", "Cement", "Acme", "Goods received in good condition.", "MH12AB1234"} {
		if !strings.Contains(in, want) {
			t.Fatalf("in template missing %q\n%s", want, in)
		}
	}
	out, err := renderTypst(defaultOutTemplate, sampleDoc(kindOut, preferences{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"DELIVERY CHALLAN", "Sample customer", "27AAAAA0000A1Z5", "Cement", "Sample driver"} {
		if !strings.Contains(out, want) {
			t.Fatalf("out template missing %q\n%s", want, out)
		}
	}
}

func TestParseMovementLinesSkipsBlanks(t *testing.T) {
	lines, err := parseMovementLinesJSON(`[{"stock_id":0,"qty":""},{"stock_id":4,"qty":"2","qty_unit":"kg","qty_type":"weight"}]`)
	if err != nil || len(lines) != 1 || lines[0].StockID != 4 || lines[0].Qty.String() != "2" {
		t.Fatalf("lines = %+v %v", lines, err)
	}
	if _, err := parseMovementLinesJSON(`[{"stock_id":0,"qty":""}]`); err == nil {
		t.Fatal("blank-only lines should fail")
	}
}

package lib

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func renderSample(t *testing.T, tmpl string, kind string) string {
	t.Helper()
	src, _, err := renderTypst(context.Background(), nil, tmpl, sampleDoc(kind, preferences{}))
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestDefaultTemplatesRenderSampleFields(t *testing.T) {
	in := renderSample(t, defaultInTemplate, kindIn)
	for _, want := range []string{"SM-2026-1", "Sample customer", "Cement", "Acme", "Goods received in good condition.", "MH12AB1234", "PO-123", "391234567890"} {
		if !strings.Contains(in, want) {
			t.Fatalf("in template missing %q\n%s", want, in)
		}
	}
	compileTypst(t, in)
	out := renderSample(t, defaultOutTemplate, kindOut)
	for _, want := range []string{"DELIVERY CHALLAN", "Sample customer", "27AAAAA0000A1Z5", "Cement", "Sample driver", "Challan No.:* SM-2026-1", "PO-123", "391234567890"} {
		if !strings.Contains(out, want) {
			t.Fatalf("out template missing %q\n%s", want, out)
		}
	}
	compileTypst(t, out)
}

func TestMovementTemplatesEscapeFreeText(t *testing.T) {
	doc := sampleDoc(kindOut, preferences{})
	doc.Customer.Name = "A <b> & #C"
	doc.Lines[0].Stock = "Rod [8mm] *steel*"
	for _, tmpl := range []string{defaultInTemplate, defaultOutTemplate} {
		src, _, err := renderTypst(context.Background(), nil, tmpl, doc)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`A \<b\> & \#C`, `Rod \[8mm\] \*steel\*`} {
			if !strings.Contains(src, want) {
				t.Fatalf("missing %q\n%s", want, src)
			}
		}
		compileTypst(t, src)
	}
}

func TestMovementTemplateRejectsJinja(t *testing.T) {
	_, _, err := renderTypst(context.Background(), nil, `{% if Number %}{{ Number }}{% endif %}`, sampleDoc(kindIn, preferences{}))
	if err == nil || !strings.Contains(err.Error(), "jinja_to_gotemplate.py") {
		t.Fatalf("expected a Jinja hint naming the converter, got %v", err)
	}
}

// TestRustTemplatesConvert runs the Python converter over both Rust movement
// templates and renders them with the sample document.
func TestRustTemplatesConvert(t *testing.T) {
	for name, kind := range map[string]string{"movement_in": kindIn, "movement_out": kindOut} {
		converted := convertRustTemplate(t, "plugins/inventory/src/templates/"+name+".typ.tmpl")
		doc := sampleDoc(kind, preferences{})
		doc.Customer.Address = "12 Market Road"
		src, _, err := renderTypst(context.Background(), nil, converted, doc)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(src, "SM-2026-1") {
			t.Fatalf("%s lost the number:\n%s", name, src)
		}
		compileTypst(t, src)
	}
}

func convertRustTemplate(t *testing.T, rustRel string) string {
	t.Helper()
	script, err := filepath.Abs("../../../scripts/jinja_to_gotemplate.py")
	if err != nil {
		t.Fatal(err)
	}
	rust, err := filepath.Abs(filepath.Join("../../../../lariv-rs", rustRel))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{script, rust} {
		if _, err := os.Stat(p); err != nil {
			t.Skipf("%s not found", p)
		}
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	out, err := exec.Command("python3", script, "convert", rust).CombinedOutput()
	if err != nil {
		t.Fatalf("converter failed: %v\n%s", err, out)
	}
	return string(out)
}

func compileTypst(t *testing.T, src string) {
	t.Helper()
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst is not installed")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.typ")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("typst", "compile", path, filepath.Join(dir, "doc.pdf")).CombinedOutput(); err != nil {
		t.Fatalf("typst compile: %v\n%s", err, out)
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

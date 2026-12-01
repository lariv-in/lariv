package lib

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sampleIDCardEmployee() Employee {
	name, mobile, email := "Asha <Rao>", "9000000000", "asha@example.com"
	joined := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	return Employee{ID: 3, UserID: 8, EmployeeCode: "202600008", Name: &name, Mobile: &mobile, Email: &email, DateOfJoining: &joined}
}

func TestRenderIDCardDefault(t *testing.T) {
	data := IDCardContext(sampleIDCardEmployee(), "", "Engineer", "")
	src, assets, err := RenderIDCard(context.Background(), nil, "", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`Asha \<Rao\>`, "Engineer", `row("ID", "202600008")`, `row("Joined", "15/01/2026")`, "PHOTO", "QR CODE"} {
		if !strings.Contains(src, want) {
			t.Fatalf("card missing %q\n%s", want, src)
		}
	}
	if !strings.Contains(assets, idCardLogoName) {
		t.Fatalf("logo missing from assets %q", assets)
	}
	compileIDCard(t, src)
}

func TestRustIDCardTemplateConverts(t *testing.T) {
	script, _ := filepath.Abs("../../../scripts/jinja_to_gotemplate.py")
	rust, _ := filepath.Abs("../../../../lariv-rs/plugins/hr/src/templates/example_id_card.typ.tmpl")
	for _, p := range []string{script, rust} {
		if _, err := os.Stat(p); err != nil {
			t.Skipf("%s not found", p)
		}
	}
	out, err := exec.Command("python3", script, "convert", rust).CombinedOutput()
	if err != nil {
		t.Fatalf("converter failed: %v\n%s", err, out)
	}
	data := IDCardContext(sampleIDCardEmployee(), "", "Engineer", "")
	src, _, err := RenderIDCard(context.Background(), nil, string(out), data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(src, `Asha \<Rao\>`) {
		t.Fatalf("converted card lost the name:\n%s", src)
	}
}

// compileIDCard compiles the card with its logo next to the source.
func compileIDCard(t *testing.T, src string) {
	t.Helper()
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst is not installed")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, idCardLogoName), idCardLogo, 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "card.typ")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("typst", "compile", path, filepath.Join(dir, "card.pdf")).CombinedOutput(); err != nil {
		t.Fatalf("typst compile: %v\n%s", err, out)
	}
}

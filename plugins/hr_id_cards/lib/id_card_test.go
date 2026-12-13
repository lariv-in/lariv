package lib

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	paseto "aidanwoods.dev/go-paseto"
	"github.com/lariv-in/lariv/core"
	filesystem "github.com/lariv-in/lariv/plugins/filesystem/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_id_cards/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func sampleIDCardEmployee() hr.Employee {
	email := "asha@example.com"
	joined := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	return hr.Employee{
		ID:            3,
		UserID:        8,
		EmployeeCode:  "202600008",
		User:          usersLib.User{ID: 8, Name: "Asha <Rao>", Phone: pgdb.PhoneNumber("9000000000"), Email: &email},
		DateOfJoining: &joined,
	}
}

func TestRenderIDCardDefault(t *testing.T) {
	data := IDCardContext(sampleIDCardEmployee(), "", "Engineer", "")
	src, _, err := RenderIDCard(context.Background(), nil, "", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`Asha \<Rao\>`, "Engineer", `row("ID", "202600008")`, `row("Joined", "15/01/2026")`, "PHOTO", "AZTEC CODE"} {
		if !strings.Contains(src, want) {
			t.Fatalf("card missing %q\n%s", want, src)
		}
	}
	compileIDCard(t, src)
}

func TestRenderIDCardAppOverride(t *testing.T) {
	app := &core.App{}
	SetDefaultCardTemplate(app, `Hello {{ typst .Name }} #image("custom-logo.png")`)
	AddDefaultCardAsset(app, "custom-logo.png", []byte("png-bytes"))

	data := IDCardContext(sampleIDCardEmployee(), "", "Engineer", "")
	src, assets, err := RenderIDCard(context.Background(), app, "", data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(src, `Hello Asha \<Rao\>`) {
		t.Fatalf("override template not used:\n%s", src)
	}
	if !strings.Contains(assets, "custom-logo.png") {
		t.Fatalf("override asset missing from assets %q", assets)
	}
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

func TestRenderLayoutTemplateDefault(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst is not installed")
	}
	dir := t.TempDir()
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="53.98mm" height="85.6mm" viewBox="0 0 53.98 85.6"><rect width="53.98" height="85.6" fill="#ffde59"/></svg>`
	var cardNames []string
	for i := range 10 {
		name := filepath.Join(dir, "card-"+string(rune('0'+i))+".svg")
		if err := os.WriteFile(name, []byte(svg), 0o644); err != nil {
			t.Fatal(err)
		}
		cardNames = append(cardNames, filepath.Base(name))
	}
	argsBytes, err := json.Marshal(map[string]any{
		"cards":       cardNames,
		"page_size":   "us-letter",
		"card_margin": "4mm",
		"page_margin": "10mm",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "args.json"), argsBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(dir, "main.typ")
	if err := os.WriteFile(mainPath, []byte(EffectiveLayoutTemplate("")), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("typst", "compile", "--root", dir, mainPath, filepath.Join(dir, "sheet.pdf")).CombinedOutput(); err != nil {
		t.Fatalf("typst compile layout: %v\n%s", err, out)
	}
}

func TestFragmentsRender(t *testing.T) {
	var buf bytes.Buffer
	if err := fragments.PreferencesSection(fragments.PreferencesSectionView{
		CardTemplate:     "= Card",
		LayoutTemplate:   "= Layout",
		SignatureVNodeID: "42",
		SignatureDisplay: "sig.png",
		SignatureHref:    "/dashboard/files/select?for=id_card_signature",
		ShowSigningKey:   false,
		SigningKey:       "secret-must-not-appear",
	}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`name="id_card_template"`, `name="id_card_layout_template"`, `name="id_card_signature_vnode_id"`, `lariv-input-foreign-key`, `display="sig.png"`, `language="typst"`} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("PreferencesSection missing %q", want)
		}
	}
	if strings.Contains(buf.String(), "secret-must-not-appear") || strings.Contains(buf.String(), "id_card_signing_key") {
		t.Fatal("non-superuser PreferencesSection must not render signing key")
	}

	buf.Reset()
	if err := fragments.PreferencesSection(fragments.PreferencesSectionView{
		CardTemplate:   "= Card",
		LayoutTemplate: "= Layout",
		ShowSigningKey: true,
		SigningKey:     "dGVzdGtleQ==",
	}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `name="id_card_signing_key"`) {
		t.Fatal("superuser PreferencesSection missing signing key input")
	}

	buf.Reset()
	if err := fragments.BulkIDCardsModal(fragments.BulkModalView{
		SelectedItemsJSON: `[{"Key":"1","Value":"Alice"}]`,
		PickerHref:        "/dashboard/hr/id-cards/employees/select",
		BulkDataHref:      "/dashboard/hr/id-cards/bulk-data",
		PageSize:          "a4",
		CardMargin:        "4mm",
		PageMargin:        "10mm",
		LayoutTemplate:    "= Layout",
	}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<lariv-input-many-to-many`, `name="page_size"`, `value="us-letter"`, `name="card_margin"`, `name="page_margin"`, `<lariv-hr-id-cards-sheet`, `<lariv-typst`} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("BulkIDCardsModal missing %q", want)
		}
	}
}

func TestInstallMountsPartialRoutes(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	hr.SeedExtensions(app)

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{nameSingleModal, []string{"1"}},
		{nameSingleModal + "_partial", []string{"1"}},
		{nameBulkModal, nil},
		{nameBulkModal + "_partial", nil},
		{nameBulkData, nil},
		{nameBulkData + "_partial", nil},
		{namePicker, nil},
		{namePicker + "_partial", nil},
		{namePublicKey, nil},
	} {
		p, err := httplib.Path(app, routeOwner, tc.name, tc.args...)
		if err != nil {
			t.Errorf("missing mounted route %q: %v", tc.name, err)
		}
		if strings.HasSuffix(tc.name, "_partial") && !strings.HasPrefix(p, "/partials/") {
			t.Errorf("partial route %q resolved to %q, want /partials/ prefix", tc.name, p)
		}
	}

	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	if err := webcomponents.Register(app, webcomponents.Component{Tag: "lariv-typst", Source: "export class LarivTypst {}\n"}); err != nil {
		t.Fatalf("Register lariv-typst: %v", err)
	}
	if err := webcomponents.Register(app, webcomponents.Component{Tag: "lariv-aztec", Source: "export class LarivAztec {}\n"}); err != nil {
		t.Fatalf("Register lariv-aztec: %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/partials/dashboard/hr/id-cards/bulk", nil)
	renderFragment(app, rec, req, fragments.BulkIDCardsModal(fragments.BulkModalView{
		SelectedItemsJSON: `[]`,
		PickerHref:        "/dashboard/hr/id-cards/employees/select",
		BulkDataHref:      "/dashboard/hr/id-cards/bulk-data",
		CardMargin:        "4mm",
		PageMargin:        "10mm",
		LayoutTemplate:    "= Layout",
	}))
	body := rec.Body.String()
	for _, want := range []string{`<lariv-hr-id-cards-sheet`, `<lariv-typst`} {
		if !strings.Contains(body, want) {
			t.Errorf("renderFragment missing element %q in:\n%s", want, body)
		}
	}
}

// compileIDCard compiles the card with Typst.
func compileIDCard(t *testing.T, src string) {
	t.Helper()
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst is not installed")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "card.typ")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("typst", "compile", path, filepath.Join(dir, "card.pdf")).CombinedOutput(); err != nil {
		t.Fatalf("typst compile: %v\n%s", err, out)
	}
}

func TestRenderIDCardMissingPhotoBlobFallsBack(t *testing.T) {
	app := &core.App{}
	app.SetItem(filesystem.OpenNodeFunc(func(context.Context, int64) (io.ReadCloser, filesystem.NodeInfo, int64, error) {
		return nil, filesystem.NodeInfo{}, 0, errors.Join(filesystem.ErrMissingBlob, errors.New("invalid blob key"))
	}), "filesystem", "services", "open_node")

	emp := sampleIDCardEmployee()
	photoID := int64(85)
	emp.PhotographVNodeID = &photoID
	data := IDCardContext(emp, "", "Engineer", "")
	src, _, err := RenderIDCard(context.Background(), app, "", data)
	if err != nil {
		t.Fatalf("expected fallback to PHOTO placeholder, got err: %v", err)
	}
	if !strings.Contains(src, "PHOTO") {
		t.Fatalf("expected PHOTO placeholder in:\n%s", src)
	}
}

func TestRenderIDCardWithQR(t *testing.T) {
	secretKey := paseto.NewV4AsymmetricSecretKey()
	b64 := base64.StdEncoding.EncodeToString(secretKey.ExportBytes())

	data := IDCardContext(sampleIDCardEmployee(), "", "Senior Engineer", "")
	data["RoleCode"] = "senior_engineer"
	src, assetsJSON, qrToken, err := RenderIDCardWithQR(context.Background(), nil, "", data, b64)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(src, "Senior Engineer") {
		t.Fatalf("expected display role in card source:\n%s", src)
	}
	if !strings.Contains(src, `image("id-card-aztec.svg"`) {
		t.Fatalf("expected Aztec image reference in:\n%s", src)
	}
	if !strings.HasPrefix(qrToken, "v4.public.") {
		t.Fatalf("expected PASETO v4.public token, got %q", qrToken)
	}
	if strings.Contains(assetsJSON, idCardAztecName) {
		t.Fatalf("did not expect backend-generated %q in assets JSON", idCardAztecName)
	}
	if strings.Contains(qrToken, b64) {
		t.Fatal("private key must not appear in PASETO token")
	}

	parser := paseto.NewParserWithoutExpiryCheck()
	parsed, err := parser.ParseV4Public(secretKey.Public(), qrToken, nil)
	if err != nil {
		t.Fatalf("ParseV4Public: %v", err)
	}
	empCode, err := parsed.GetString("Code")
	if err != nil || empCode != "202600008" {
		t.Fatalf("unexpected Code claim: %q, err=%v", empCode, err)
	}
	if _, err := parsed.GetString("EmployeeCode"); err == nil {
		t.Fatal("did not expect EmployeeCode claim")
	}
	if _, err := parsed.GetString("Gender"); err == nil {
		t.Fatal("did not expect Gender claim")
	}
	if _, err := parsed.GetString("DateOfBirth"); err == nil {
		t.Fatal("did not expect DateOfBirth claim")
	}
	roleClaim, err := parsed.GetString("Role")
	if err != nil || roleClaim != "senior_engineer" {
		t.Fatalf("expected internal Role claim 'senior_engineer', got %q, err=%v", roleClaim, err)
	}

	// Verify SignatureVnodeId renders the Authorized Signatory block on the card back.
	sigApp := &core.App{}
	sigApp.SetItem(filesystem.OpenNodeFunc(func(_ context.Context, id int64) (io.ReadCloser, filesystem.NodeInfo, int64, error) {
		if id == 99 {
			svg := "<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>"
			return io.NopCloser(strings.NewReader(svg)), filesystem.NodeInfo{ID: id, Name: "sig.svg"}, int64(len(svg)), nil
		}
		return nil, filesystem.NodeInfo{}, 0, filesystem.ErrMissingBlob
	}), "filesystem", "services", "open_node")

	dataWithSig := IDCardContext(sampleIDCardEmployee(), "", "Senior Engineer", "")
	dataWithSig["SignatureVnodeId"] = int64(99)
	srcWithSig, sigAssetsJSON, err := RenderIDCard(context.Background(), sigApp, "", dataWithSig)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(srcWithSig, "Authorized Signatory") || !strings.Contains(sigAssetsJSON, "vnode-99.svg") {
		t.Fatalf("expected Authorized Signatory block and vnode-99.svg asset:\nsrc=%s\nassets=%s", srcWithSig, sigAssetsJSON)
	}

	// Verify missing blob clears SignatureVnodeId cleanly.
	dataMissingSig := IDCardContext(sampleIDCardEmployee(), "", "Senior Engineer", "")
	dataMissingSig["SignatureVnodeId"] = int64(404)
	srcMissingSig, _, err := RenderIDCard(context.Background(), sigApp, "", dataMissingSig)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(srcMissingSig, "Authorized Signatory") {
		t.Fatalf("did not expect Authorized Signatory block when blob is missing:\n%s", srcMissingSig)
	}
}

package lib

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"
	"text/template"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	contacts "github.com/lariv-in/lariv/plugins/contacts/lib"
	filesystem "github.com/lariv-in/lariv/plugins/filesystem/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	customer "github.com/lariv-in/lariv/plugins/transacting_party/lib"
)

const defaultInTemplate = `#set page(paper: "a4", margin: 1.2cm)
#set text(font: "Liberation Sans", size: 10pt)

{{if .Logo}}#align(right)[#image("{{.Logo}}", height: 1.6cm)]{{end}}

#text(size: 14pt, weight: "bold")[{{.CompanyName}}]
{{.CompanyAddress}}

{{.CompanyPhone}}{{if .CompanyEmail}} · {{.CompanyEmail}}{{end}}{{if .CompanyGSTIN}} · GSTIN {{.CompanyGSTIN}}{{end}}

#v(10pt)
#text(size: 13pt, weight: "bold")[Stock movement in]
{{.Number}} · {{.Datetime}}

#v(6pt)
#table(
  columns: (auto, 1fr),
  inset: 6pt,
  stroke: 0.4pt,
  [Customer], [{{.Customer.Name}}],
  [Address], [{{.Customer.Address}}],
  [Vehicle], [{{.VehicleType}} {{.VehicleNumber}}],
  {{if .EwayBill}}[E-way bill], [{{.EwayBill}}],{{end}}
  [Driver], [{{.Driver.Name}}],
)

#v(8pt)
#table(
  columns: (1fr, auto, auto, auto),
  inset: 6pt,
  stroke: 0.4pt,
  [*Stock*], [*Qty*], [*Unit*], [*Type*],
  {{range .Lines}}[{{.Stock}}], [{{.Qty}}], [{{.Unit}}], [{{.QtyType}}],
  {{end}}
)

#v(12pt)
#text(size: 8.5pt)[{{.Terms}}]

{{if .Signature}}#v(8pt)
#align(right)[#image("{{.Signature}}", height: 1.6cm)]{{end}}
`

const defaultOutTemplate = `#set page(paper: "a4", margin: 1.2cm)
#set text(font: "Liberation Sans", size: 10pt)

{{if .Logo}}#align(right)[#image("{{.Logo}}", height: 1.6cm)]{{end}}

#align(center)[#text(size: 14pt, weight: "bold")[DELIVERY CHALLAN]]

#v(8pt)
#text(size: 12pt, weight: "bold")[{{.CompanyName}}]
{{.CompanyAddress}}
{{.CompanyPhone}}{{if .CompanyEmail}} · {{.CompanyEmail}}{{end}}{{if .CompanyGSTIN}} · GSTIN {{.CompanyGSTIN}}{{end}}

#v(8pt)
{{.Number}} · {{.Datetime}}

#table(
  columns: (auto, 1fr),
  inset: 6pt,
  stroke: 0.4pt,
  [Customer], [{{.Customer.Name}}],
  [Address], [{{.Customer.Address}}],
  [GSTIN], [{{.Customer.Gstin}}],
  [Vehicle], [{{.VehicleType}} {{.VehicleNumber}}],
  [E-way bill], [{{.EwayBill}}],
  [Driver], [{{.Driver.Name}}],
)

#v(8pt)
#table(
  columns: (1fr, auto, auto, auto),
  inset: 6pt,
  stroke: 0.4pt,
  [*Stock*], [*Qty*], [*Unit*], [*Type*],
  {{range .Lines}}[{{.Stock}}], [{{.Qty}}], [{{.Unit}}], [{{.QtyType}}],
  {{end}}
)

#v(12pt)
{{.Terms}}

{{if .Signature}}#align(right)[#image("{{.Signature}}", height: 1.6cm)]{{end}}
`

type pdfParty struct {
	Name    string
	Address string
	Phone   string
	Email   string
	Gstin   string
}

type pdfLine struct {
	Stock   string
	Qty     string
	Unit    string
	QtyType string
}

type pdfDoc struct {
	Number         string
	Datetime       string
	MovementType   string
	Customer       pdfParty
	Driver         pdfParty
	VehicleType    string
	VehicleNumber  string
	EwayBill       string
	Lines          []pdfLine
	CompanyName    string
	CompanyAddress string
	CompanyPhone   string
	CompanyEmail   string
	CompanyGSTIN   string
	Terms          string
	Logo           string
	Signature      string
}

type pdfView struct {
	Title    string
	Filename string
	Source   string
	Assets   string
}

func typstEscape(s string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		`#`, `\#`,
		`[`, `\[`,
		`]`, `\]`,
		`<`, `\<`,
		`>`, `\>`,
		`*`, `\*`,
		`_`, `\_`,
		`$`, `\$`,
		`@`, `\@`,
		"`", "\\`",
		"\r", "",
		"\n", `\n`,
	)
	return r.Replace(s)
}

func renderTypst(tmplSrc string, doc pdfDoc) (string, error) {
	if strings.TrimSpace(tmplSrc) == "" {
		return "", fmt.Errorf("movement PDF template is empty")
	}
	tmpl, err := template.New("movement").Option("missingkey=error").Parse(tmplSrc)
	if err != nil {
		return "", fmt.Errorf("invalid stock movement PDF template: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, doc); err != nil {
		return "", fmt.Errorf("rendering stock movement PDF template failed: %w", err)
	}
	return buf.String(), nil
}

func sampleDoc(kind string, prefs preferences) pdfDoc {
	doc := pdfDoc{
		Number:         "SM-2026-1",
		Datetime:       "09/10/2026 12:00:00",
		MovementType:   kindLabel(kind),
		VehicleType:    typstEscape("Truck"),
		VehicleNumber:  typstEscape("MH12AB1234"),
		EwayBill:       typstEscape("391234567890"),
		CompanyName:    typstEscape(firstNonEmpty(prefs.CompanyName, "Acme")),
		CompanyAddress: firstNonEmpty(prefs.CompanyAddress, "Pune"),
		CompanyPhone:   typstEscape(firstNonEmpty(prefs.CompanyPhone, "020")),
		CompanyEmail:   typstEscape(firstNonEmpty(prefs.CompanyEmail, "a@b.c")),
		CompanyGSTIN:   typstEscape(firstNonEmpty(prefs.CompanyGSTIN, "27AAAAA0000A1Z5")),
		Terms:          firstNonEmpty(prefs.Terms, "Goods received in good condition."),
		Customer: pdfParty{
			Name: "Sample customer", Address: `12 Market Road \ Pune`, Phone: "020-40000000",
			Email: "accounts@example.com", Gstin: "27AAAAA0000A1Z5",
		},
		Driver: pdfParty{Name: "Sample driver", Phone: "9000000000"},
		Lines:  []pdfLine{{Stock: "Cement", Qty: "10", Unit: "bag", QtyType: "Count"}},
	}
	return doc
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func templateFor(prefs preferences, kind, override string) string {
	if strings.TrimSpace(override) != "" {
		return override
	}
	saved := prefs.MovementInTemplate
	def := defaultInTemplate
	if kind == kindOut {
		saved = prefs.MovementOutTemplate
		def = defaultOutTemplate
	}
	if strings.TrimSpace(saved) != "" {
		return saved
	}
	return def
}

func customerParty(ctx context.Context, app *core.App, customerID int64) pdfParty {
	party := pdfParty{}
	if customerID <= 0 {
		return party
	}
	get, ok := app.GetItem[customer.GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party")
	if !ok || get == nil {
		party.Name = fmt.Sprintf("#%d", customerID)
		return party
	}
	rec, err := get(ctx, customerID)
	if err != nil {
		party.Name = fmt.Sprintf("#%d", customerID)
		return party
	}
	party.Name = rec.Name
	if rec.IsIndividual && rec.IndividualID != nil {
		fillContact(ctx, app, *rec.IndividualID, &party)
		return party
	}
	if rec.CompanyID != nil {
		fillCompany(ctx, app, *rec.CompanyID, &party)
	}
	if party.Name == "" {
		party.Name = fmt.Sprintf("#%d", customerID)
	}
	return party
}

func fillContact(ctx context.Context, app *core.App, id int64, party *pdfParty) {
	get, ok := app.GetItem[contacts.GetContactFunc]("contacts", "services", "get_contact")
	if !ok || get == nil {
		if party.Name == "" {
			party.Name = fmt.Sprintf("#%d", id)
		}
		return
	}
	contact, err := get(ctx, id)
	if err != nil {
		if party.Name == "" {
			party.Name = fmt.Sprintf("#%d", id)
		}
		return
	}
	if party.Name == "" || party.Name == contact.Name {
		party.Name = typstEscape(contact.Name)
	} else {
		party.Name = typstEscape(party.Name)
	}
	if contact.Phone != nil {
		party.Phone = typstEscape(*contact.Phone)
	}
	if contact.Email != nil {
		party.Email = typstEscape(*contact.Email)
	}
}

func fillCompany(ctx context.Context, app *core.App, id int64, party *pdfParty) {
	get, ok := app.GetItem[companies.GetCompanyFunc]("companies", "services", "get_company")
	if !ok || get == nil {
		party.Name = fmt.Sprintf("#%d", id)
		return
	}
	company, err := get(ctx, id)
	if err != nil {
		party.Name = fmt.Sprintf("#%d", id)
		return
	}
	party.Name = typstEscape(company.Name)
	if format, ok := app.GetItem[companies.FormattedAddressForTypstFunc]("companies", "services", "formatted_address_for_typst"); ok && format != nil {
		party.Address = format(company)
	}
	if company.Phone != nil {
		party.Phone = typstEscape(*company.Phone)
	}
	if company.Email != nil {
		party.Email = typstEscape(*company.Email)
	}
	if company.GSTIN != nil {
		party.Gstin = typstEscape(*company.GSTIN)
	}
}

func driverParty(ctx context.Context, app *core.App, id *int64) pdfParty {
	if id == nil || *id <= 0 {
		return pdfParty{}
	}
	party := pdfParty{}
	fillContact(ctx, app, *id, &party)
	return party
}

type vnodeAsset struct {
	Filename string
	Bytes    []byte
}

func vnodeImage(ctx context.Context, app *core.App, id *int64) (vnodeAsset, bool) {
	if id == nil || *id <= 0 {
		return vnodeAsset{}, false
	}
	open, ok := app.GetItem[filesystem.OpenNodeFunc]("filesystem", "services", "open_node")
	if !ok || open == nil {
		return vnodeAsset{}, false
	}
	rc, info, _, err := open(ctx, *id)
	if err != nil || info.IsDirectory {
		return vnodeAsset{}, false
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil || len(data) == 0 {
		return vnodeAsset{}, false
	}
	ext := path.Ext(info.Name)
	return vnodeAsset{Filename: fmt.Sprintf("vnode-%d%s", *id, ext), Bytes: data}, true
}

func assetsJSON(items ...vnodeAsset) string {
	m := map[string]string{}
	for _, item := range items {
		if item.Filename == "" || len(item.Bytes) == 0 {
			continue
		}
		m[item.Filename] = base64.StdEncoding.EncodeToString(item.Bytes)
	}
	if len(m) == 0 {
		return ""
	}
	b, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	return string(b)
}

func applyPrefs(doc *pdfDoc, prefs preferences, logo, signature vnodeAsset) {
	if strings.TrimSpace(doc.CompanyName) == "" {
		doc.CompanyName = typstEscape(prefs.CompanyName)
	}
	if doc.CompanyAddress == "" {
		doc.CompanyAddress = prefs.CompanyAddress
	}
	if doc.CompanyPhone == "" {
		doc.CompanyPhone = typstEscape(prefs.CompanyPhone)
	}
	if doc.CompanyEmail == "" {
		doc.CompanyEmail = typstEscape(prefs.CompanyEmail)
	}
	if doc.CompanyGSTIN == "" {
		doc.CompanyGSTIN = typstEscape(prefs.CompanyGSTIN)
	}
	if doc.Terms == "" {
		doc.Terms = prefs.Terms
	}
	if logo.Filename != "" {
		doc.Logo = logo.Filename
	}
	if signature.Filename != "" {
		doc.Signature = signature.Filename
	}
}

func pdfFilename(number string) string {
	if strings.TrimSpace(number) == "" {
		return "stock-movement.pdf"
	}
	var b strings.Builder
	for _, ch := range number {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			b.WriteRune(ch)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String() + ".pdf"
}

func formatPDFTime(t time.Time) string {
	return t.UTC().Format("02/01/2006 15:04:05")
}

func movementLinesForPDF(ctx context.Context, pool *pgxpool.Pool, kind string, id int64) ([]pdfLine, error) {
	table := "inventory.inventory_stock_movement_in_lines"
	if kind == kindOut {
		table = "inventory.inventory_stock_movement_out_lines"
	}
	rows, err := pool.Query(ctx, `
		SELECT s.name, l.qty, l.qty_unit, l.qty_type
		FROM `+table+` l
		JOIN inventory.inventory_stocks s ON s.id = l.stock_id
		WHERE l.movement_id = $1 ORDER BY l.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []pdfLine
	for rows.Next() {
		var name, unit, ty string
		var qty formula.Decimal
		if err := rows.Scan(&name, &qty, &unit, &ty); err != nil {
			return nil, err
		}
		lines = append(lines, pdfLine{
			Stock: typstEscape(name), Qty: typstEscape(qty.String()), Unit: typstEscape(unit), QtyType: typstEscape(typeLabel(ty)),
		})
	}
	return lines, rows.Err()
}

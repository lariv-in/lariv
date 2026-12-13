package lib

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	contacts "github.com/lariv-in/lariv/plugins/contacts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	customer "github.com/lariv-in/lariv/plugins/transacting_party/lib"
)

// The default templates are the Rust movement templates in text/template syntax.
//
//go:embed templates/movement_in.typ.tmpl
var defaultInTemplate string

//go:embed templates/movement_out.typ.tmpl
var defaultOutTemplate string

// pdfParty is a customer or driver. The json tags are the names templates use,
// matching the Rust context. Address is Typst markup; every other field is raw
// text that templates pass through `typst`.
type pdfParty struct {
	Name    string `json:"Name"`
	Address string `json:"Address"`
	Phone   string `json:"Phone"`
	Email   string `json:"Email"`
	Gstin   string `json:"Gstin"`
}

type pdfLine struct {
	Stock   string `json:"Stock"`
	Qty     string `json:"Qty"`
	Unit    string `json:"Unit"`
	QtyType string `json:"QtyType"`
}

// pdfDoc is the context a movement template renders against (the Rust `PdfRoot`).
// Logo and Signature are filesystem node ids (0 when unset) for `vnodeImage`.
type pdfDoc struct {
	Number         string    `json:"Number"`
	Datetime       string    `json:"Datetime"`
	MovementType   string    `json:"MovementType"`
	Customer       pdfParty  `json:"Customer"`
	Driver         pdfParty  `json:"Driver"`
	VehicleType    string      `json:"VehicleType"`
	VehicleNumber  string      `json:"VehicleNumber"`
	References     [][2]string `json:"References"`
	Lines          []pdfLine   `json:"Lines"`
	CompanyName    string    `json:"CompanyName"`
	CompanyAddress string    `json:"CompanyAddress"`
	CompanyPhone   string    `json:"CompanyPhone"`
	CompanyEmail   string    `json:"CompanyEmail"`
	CompanyGSTIN   string    `json:"CompanyGstin"`
	Terms          string    `json:"Terms"`
	Logo           int64     `json:"Logo"`
	Signature      int64     `json:"Signature"`
}

type pdfView struct {
	Title    string
	Filename string
	Source   string
	Assets   string
}

// renderTypst renders a movement template against doc and returns the Typst
// source plus the assets JSON collected by its vnodeImage calls.
func renderTypst(ctx context.Context, app *core.App, tmplSrc string, doc pdfDoc) (source, assets string, err error) {
	if strings.TrimSpace(tmplSrc) == "" {
		return "", "", fmt.Errorf("movement PDF template is empty")
	}
	data, err := financecommon.TemplateData(doc)
	if err != nil {
		return "", "", err
	}
	collected := &financecommon.PDFAssets{}
	funcs := financecommon.PDFFuncs(financecommon.PDFFuncOptions{
		App: app, Ctx: ctx, Assets: collected, AllowURLImages: true,
	})
	source, err = financecommon.RenderTypstTemplate("stock movement", tmplSrc, data, funcs)
	if err != nil {
		return "", "", err
	}
	return source, collected.JSON(), nil
}

func sampleDoc(kind string, prefs preferences) pdfDoc {
	doc := pdfDoc{
		Number:         "SM-2026-1",
		Datetime:       "09/10/2026 12:00:00",
		MovementType:   kindLabel(kind),
		VehicleType:    "Truck",
		VehicleNumber:  "MH12AB1234",
		References:     [][2]string{{"Reference", "PO-123"}, {"E-Way Bill No.", "391234567890"}},
		CompanyName:    firstNonEmpty(prefs.CompanyName, "Acme"),
		CompanyAddress: financecommon.TypstAddressLines(financecommon.TypstMarkup(firstNonEmpty(prefs.CompanyAddress, "Pune"))),
		CompanyPhone:   firstNonEmpty(string(prefs.CompanyPhone), "020"),
		CompanyEmail:   firstNonEmpty(prefs.CompanyEmail, "a@b.c"),
		CompanyGSTIN:   firstNonEmpty(prefs.CompanyGSTIN, "27AAAAA0000A1Z5"),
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
	if party.Name == "" {
		party.Name = contact.Name
	}
	if contact.Phone != nil {
		party.Phone = contact.Phone.String()
	}
	if contact.Email != nil {
		party.Email = *contact.Email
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
	party.Name = company.Name
	if format, ok := app.GetItem[companies.FormattedAddressForTypstFunc]("companies", "services", "formatted_address_for_typst"); ok && format != nil {
		party.Address = format(company)
	}
	if company.Phone != nil {
		party.Phone = company.Phone.String()
	}
	if company.Email != nil {
		party.Email = *company.Email
	}
	if company.GSTIN != nil {
		party.Gstin = *company.GSTIN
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

// applyPrefs fills the company block, terms and image ids from preferences
// where the document did not set them.
func applyPrefs(doc *pdfDoc, prefs preferences) {
	if strings.TrimSpace(doc.CompanyName) == "" {
		doc.CompanyName = prefs.CompanyName
	}
	if doc.CompanyAddress == "" {
		// Addresses are markup: escape, then turn newlines into Typst line breaks.
		doc.CompanyAddress = financecommon.TypstAddressLines(financecommon.TypstMarkup(strings.TrimSpace(prefs.CompanyAddress)))
	}
	if doc.CompanyPhone == "" {
		doc.CompanyPhone = string(prefs.CompanyPhone)
	}
	if doc.CompanyEmail == "" {
		doc.CompanyEmail = prefs.CompanyEmail
	}
	if doc.CompanyGSTIN == "" {
		doc.CompanyGSTIN = prefs.CompanyGSTIN
	}
	if doc.Terms == "" {
		doc.Terms = prefs.Terms
	}
	if prefs.LogoVNodeID != nil && *prefs.LogoVNodeID > 0 {
		doc.Logo = *prefs.LogoVNodeID
	}
	if prefs.SignatureVNodeID != nil && *prefs.SignatureVNodeID > 0 {
		doc.Signature = *prefs.SignatureVNodeID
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

func formatPDFTime(t time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	return t.In(loc).Format("02/01/2006 15:04:05")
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
			Stock: name, Qty: qty.String(), Unit: unit, QtyType: typeLabel(ty),
		})
	}
	return lines, rows.Err()
}

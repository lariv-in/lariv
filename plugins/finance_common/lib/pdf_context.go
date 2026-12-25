package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// The types below are the PDF template context shared by invoices and
// purchases. Their json tags are the names templates use, and they match the
// Rust `PdfRoot` serialization so a saved template keeps its field names.

// PDFDateFormat is the display format for dates and datetimes, the Go spelling
// of the Rust default `%d/%m/%Y`.
const PDFDateFormat = "02/01/2006"

// PDFTax is one tax on a document header or line.
type PDFTax struct {
	ID         int64  `json:"ID"`
	Name       string `json:"Name"`
	Percentage string `json:"Percentage"`
	TaxType    string `json:"TaxType"`
}

// PDFPaymentTermLine is one row of a payment schedule.
type PDFPaymentTermLine struct {
	DueDate string `json:"DueDate"`
	// DueDateDisplay and the two Datetime fields repeat DueDate; the aliases
	// keep templates written when due dates were timestamps working.
	DueDateDisplay     string `json:"DueDateDisplay"`
	DueDatetime        string `json:"DueDatetime"`
	DueDatetimeDisplay string `json:"DueDatetimeDisplay"`
	Amount             string `json:"Amount"`
}

// NewPDFPaymentTermLine builds a row with every due-date alias filled.
func NewPDFPaymentTermLine(due, amount string) PDFPaymentTermLine {
	return PDFPaymentTermLine{DueDate: due, DueDateDisplay: due, DueDatetime: due, DueDatetimeDisplay: due, Amount: amount}
}

// PDFPaymentTerm is a document's payment schedule.
type PDFPaymentTerm struct {
	ID      int64                `json:"ID"`
	Summary string               `json:"Summary"`
	Lines   []PDFPaymentTermLine `json:"Lines"`
}

// PDFProduct is the product snapshot stored on a document line.
type PDFProduct struct {
	ID               int64          `json:"ID"`
	Name             string         `json:"Name"`
	ProductType      string         `json:"ProductType"`
	HSNCode          int64          `json:"HSNCode"`
	Reference        string         `json:"Reference"`
	Remarks          string         `json:"Remarks"`
	VariableTypes    map[string]any `json:"VariableTypes"`
	BasePriceFormula string         `json:"BasePriceFormula"`
	// SalesPriceFormula is the formula captured when the line was saved.
	SalesPriceFormula string `json:"SalesPriceFormula"`
}

// PDFPayment is one payment applied to a posted document.
type PDFPayment struct {
	ID              int64  `json:"ID"`
	Amount          string `json:"Amount"`
	Datetime        string `json:"Datetime"`
	DatetimeDisplay string `json:"DatetimeDisplay"`
}

// PDFPartyFields are the address and tax identity fields of a customer or
// vendor. Embed it next to the party type field (`CustomerType`/`VendorType`).
type PDFPartyFields struct {
	ID           int64  `json:"ID"`
	Name         string `json:"Name"`
	Address      string `json:"Address"`
	AddressLine1 string `json:"AddressLine1"`
	AddressLine2 string `json:"AddressLine2"`
	City         string `json:"City"`
	Pincode      string `json:"Pincode"`
	State        string `json:"State"`
	GSTIN        string `json:"GSTIN"`
	CIN          string `json:"CIN"`
	PAN          string `json:"PAN"`
	Phone        string `json:"Phone"`
	Email        string `json:"Email"`
	Website      string `json:"Website"`
}

// SanitizePartyEmail escapes party["Email"] in place for Typst markup and stores
// the string-escaped address in party["EmailHref"] for quoted mailto: targets.
// Call once on the built context map, as the Rust renderer did.
func SanitizePartyEmail(data map[string]any, key string) {
	party, ok := data[key].(map[string]any)
	if !ok {
		return
	}
	email, ok := party["Email"].(string)
	if !ok {
		return
	}
	party["Email"] = TypstMarkup(email)
	party["EmailHref"] = TypstString(email)
}

// SanitizeCurrencySymbol makes CurrencySymbol safe for Typst markup (`$` would
// otherwise start math mode).
func SanitizeCurrencySymbol(data map[string]any) {
	if symbol, ok := data["CurrencySymbol"].(string); ok {
		data["CurrencySymbol"] = TypstMarkup(symbol)
	}
}

// ParseJSONObject returns a JSON object stored in a text column. Anything that
// is not an object becomes an empty map, never nil.
func ParseJSONObject(raw string) map[string]any {
	out := map[string]any{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	var parsed any
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		return out
	}
	if obj, ok := parsed.(map[string]any); ok {
		return obj
	}
	return out
}

// TypstAddressLines turns a postal address into Typst markup with real line
// breaks. A bare newline in markup is only a space, so lines are joined with
// ` \`. Continuation lines that start with `- `, `+ ` or `/ ` would become list
// items and are folded back into the previous line.
func TypstAddressLines(markup string) string {
	var logical []string
	for _, raw := range strings.Split(markup, "\n") {
		body := strings.TrimSpace(raw)
		if body == "" {
			continue
		}
		if isTypstContinuation(body) && len(logical) > 0 {
			last := &logical[len(logical)-1]
			if !strings.HasSuffix(*last, " ") {
				*last += " "
			}
			*last += body
			continue
		}
		logical = append(logical, body)
	}
	var out strings.Builder
	for i, line := range logical {
		if i > 0 {
			if !endsWithTypstBreak(logical[i-1]) {
				out.WriteString(` \`)
			}
			out.WriteByte('\n')
		}
		out.WriteString(line)
	}
	return out.String()
}

func isTypstContinuation(line string) bool {
	if line == "" || !strings.ContainsRune("-+/", rune(line[0])) {
		return false
	}
	return len(line) == 1 || line[1] == ' ' || line[1] == '\t'
}

func endsWithTypstBreak(line string) bool {
	line = strings.TrimRight(line, " \t\r\n")
	return strings.HasSuffix(line, `\`) && !strings.HasSuffix(line, `\\`)
}

// DBQuerier is the subset of pgxpool.Pool the loaders need.
type DBQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// LoadPartyFields loads the transacting party behind an invoice or purchase.
// An individual (a contact) has no address or tax identity, matching Rust. kind
// is "individual" or "business".
func LoadPartyFields(ctx context.Context, db DBQuerier, partyID int64) (fields PDFPartyFields, kind string, err error) {
	var isIndividual bool
	var companyID, contactID *int64
	err = db.QueryRow(ctx, `SELECT is_individual, company_id, individual_id
		FROM transacting_party.transacting_parties WHERE id = $1`, partyID).Scan(&isIndividual, &companyID, &contactID)
	if err != nil {
		return fields, "", fmt.Errorf("load transacting party %d: %w", partyID, err)
	}
	if isIndividual {
		var name string
		var phone, email *string
		if contactID == nil {
			return fields, "", fmt.Errorf("transacting party %d has no contact", partyID)
		}
		if err = db.QueryRow(ctx, `SELECT name, phone, email FROM contacts.contacts WHERE id = $1`, *contactID).
			Scan(&name, &phone, &email); err != nil {
			return fields, "", fmt.Errorf("load contact %d: %w", *contactID, err)
		}
		fields = PDFPartyFields{ID: *contactID, Name: name, Phone: derefTrim(phone), Email: derefTrim(email)}
		return fields, "individual", nil
	}
	if companyID == nil {
		return fields, "", fmt.Errorf("transacting party %d has no company", partyID)
	}
	var c companies.Company
	if err = db.QueryRow(ctx, `SELECT id, name, address_line_1, address_line_2, city, pincode, state, website, gstin, cin, pan, phone, email
		FROM companies.companies WHERE id = $1`, *companyID).
		Scan(&c.ID, &c.Name, &c.AddressLine1, &c.AddressLine2, &c.City, &c.Pincode, &c.State, &c.Website, &c.GSTIN, &c.CIN, &c.PAN, &c.Phone, &c.Email); err != nil {
		return fields, "", fmt.Errorf("load company %d: %w", *companyID, err)
	}
	fields = PDFPartyFields{
		ID:           c.ID,
		Name:         c.Name,
		Address:      c.FormattedAddressForTypst(),
		AddressLine1: derefTrim(c.AddressLine1),
		AddressLine2: derefTrim(c.AddressLine2),
		City:         derefTrim(c.City),
		Pincode:      derefTrim(c.Pincode),
		State:        derefTrim(c.State),
		GSTIN:        derefTrim(c.GSTIN),
		CIN:          derefTrim(c.CIN),
		PAN:          derefTrim(c.PAN),
		Phone:        derefPhoneTrim(c.Phone),
		Email:        derefTrim(c.Email),
		Website:      derefTrim(c.Website),
	}
	return fields, "business", nil
}

func derefTrim(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

func derefPhoneTrim(p *pgdb.PhoneNumber) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(string(*p))
}

// CompanyPresentation is the issuing company printed in the letterhead.
type CompanyPresentation struct {
	Name        string
	Address     string
	Phone       string
	GSTIN       string
	State       string
	LogoVNodeID *int64
	BankAccount int64
}

// LoadCompanyPresentation loads the company referenced by a preferences table's
// company_id column (table is "finance_invoices.invoice_preferences" or similar).
func LoadCompanyPresentation(ctx context.Context, db DBQuerier, prefsTable string) (CompanyPresentation, bool) {
	var c companies.Company
	err := db.QueryRow(ctx, fmt.Sprintf(`SELECT c.id, c.name, c.address_line_1, c.address_line_2, c.city, c.pincode, c.state,
			c.gstin, c.phone, c.logo_vnode_id, c.bank_account_id
		FROM %s p JOIN companies.companies c ON c.id = p.company_id WHERE p.id = 1`, prefsTable)).
		Scan(&c.ID, &c.Name, &c.AddressLine1, &c.AddressLine2, &c.City, &c.Pincode, &c.State, &c.GSTIN, &c.Phone, &c.LogoVNodeID, &c.BankAccountID)
	if err != nil {
		return CompanyPresentation{}, false
	}
	out := CompanyPresentation{
		Name:    strings.Join(strings.Fields(c.Name), " "),
		Address: c.FormattedAddressForTypst(),
		Phone:   derefPhoneTrim(c.Phone),
		GSTIN:   derefTrim(c.GSTIN),
		State:   derefTrim(c.State),
	}
	if c.LogoVNodeID != nil && *c.LogoVNodeID > 0 {
		out.LogoVNodeID = c.LogoVNodeID
	}
	if c.BankAccountID != nil {
		out.BankAccount = *c.BankAccountID
	}
	return out, true
}

// LoadHeaderTaxes loads the taxes applied to a whole document.
func LoadHeaderTaxes(ctx context.Context, db DBQuerier, table, column string, docID int64) ([]PDFTax, error) {
	rows, err := db.Query(ctx, fmt.Sprintf(`SELECT t.id, t.name, t.percentage::text, t.tax_type::text
		FROM %s ht JOIN finance_taxes.taxes t ON t.id = ht.tax_id
		WHERE ht.%s = $1 ORDER BY t.id`, table, column), docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PDFTax{}
	for rows.Next() {
		var t PDFTax
		var pct string
		if err := rows.Scan(&t.ID, &t.Name, &pct, &t.TaxType); err != nil {
			return nil, err
		}
		t.Percentage = trimDecimalText(pct)
		out = append(out, t)
	}
	return out, rows.Err()
}

// LoadLineTaxes loads the taxes applied to each line, keyed by line id.
func LoadLineTaxes(ctx context.Context, db DBQuerier, table, column string, lineIDs []int64) (map[int64][]PDFTax, error) {
	byLine := map[int64][]PDFTax{}
	if len(lineIDs) == 0 {
		return byLine, nil
	}
	rows, err := db.Query(ctx, fmt.Sprintf(`SELECT lt.%s, t.id, t.name, t.percentage::text, t.tax_type::text
		FROM %s lt JOIN finance_taxes.taxes t ON t.id = lt.tax_id
		WHERE lt.%s = ANY($1) ORDER BY t.id`, column, table, column), lineIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var lineID int64
		var t PDFTax
		var pct string
		if err := rows.Scan(&lineID, &t.ID, &t.Name, &pct, &t.TaxType); err != nil {
			return nil, err
		}
		t.Percentage = trimDecimalText(pct)
		byLine[lineID] = append(byLine[lineID], t)
	}
	return byLine, rows.Err()
}

// trimDecimalText drops trailing fractional zeros ("18.000000" -> "18").
func trimDecimalText(s string) string {
	if d, err := formula.ParseDecimal(s); err == nil {
		return d.String()
	}
	return s
}

// PaymentTermQuery says where a document's payment schedule lives.
type PaymentTermQuery struct {
	Table  string // e.g. finance_invoices.draft_payment_term_lines
	Column string // e.g. draft_payment_term_id
	TermID *int64
	// Anchor resolves relative due dates (the document datetime).
	Anchor time.Time
	// Symbol and MinorUnit format absolute amounts.
	Symbol    string
	MinorUnit int
	// Concrete is true for posted schedules, whose rows are always absolute.
	Concrete bool
}

// LoadPaymentTerm loads and formats a payment schedule. Relative dates resolve
// from Anchor; a percentage amount prints as "N%", as the Rust templates saw.
func LoadPaymentTerm(ctx context.Context, db DBQuerier, q PaymentTermQuery) PDFPaymentTerm {
	term := PDFPaymentTerm{Lines: []PDFPaymentTermLine{}}
	if q.TermID == nil || *q.TermID <= 0 || q.Table == "" || q.Column == "" {
		return term
	}
	term.ID = *q.TermID
	var query string
	if q.Concrete {
		query = fmt.Sprintf(`SELECT 'absolute', due_date, NULL::bigint, 'absolute', amount, NULL::numeric
			FROM %s WHERE %s = $1 ORDER BY line_order`, q.Table, q.Column)
	} else {
		query = fmt.Sprintf(`SELECT date_kind, due_date, due_duration, amount_kind, amount, amount_percentage
			FROM %s WHERE %s = $1 ORDER BY line_order`, q.Table, q.Column)
	}
	rows, err := db.Query(ctx, query, *q.TermID)
	if err != nil {
		return term
	}
	defer rows.Close()
	for rows.Next() {
		var dateKind, amountKind string
		var dueDate *time.Time
		var duration *int64
		var amount, pct *formula.Decimal
		if rows.Scan(&dateKind, &dueDate, &duration, &amountKind, &amount, &pct) != nil {
			continue
		}
		due := "—"
		switch {
		case dateKind == "absolute" && dueDate != nil:
			due = dueDate.Format(PDFDateFormat)
		case dateKind != "absolute" && duration != nil && !q.Anchor.IsZero():
			due = q.Anchor.Add(time.Duration(*duration)).Format(PDFDateFormat)
		}
		amountText := "—"
		switch {
		case amountKind == "absolute" && amount != nil:
			num := amount.Abs().FormatFixed(q.MinorUnit)
			prefix := ""
			if amount.Cmp(formula.Zero) < 0 {
				prefix = "-"
			}
			if q.Symbol != "" {
				amountText = prefix + q.Symbol + " " + num
			} else {
				amountText = prefix + num
			}
		case amountKind != "absolute" && pct != nil:
			amountText = pct.String() + "%"
		}
		term.Lines = append(term.Lines, NewPDFPaymentTermLine(due, amountText))
	}
	parts := make([]string, 0, len(term.Lines))
	for _, l := range term.Lines {
		parts = append(parts, l.DueDateDisplay+": "+l.Amount)
	}
	term.Summary = strings.Join(parts, "; ")
	return term
}

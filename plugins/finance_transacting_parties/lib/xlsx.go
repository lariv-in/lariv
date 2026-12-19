package lib

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	"github.com/xuri/excelize/v2"
)

const (
	excelMaxChars   = 32767
	defaultTimezone = "Asia/Kolkata"
	defaultMinor    = 2
	statementSheet  = "Statement"
)

// partyHeader is the party detail block at the top of the statement workbook.
type partyHeader struct {
	Name    string
	Kind    string
	Address string
	Phone   string
	Email   string
	GSTIN   string
	PAN     string
	CIN     string
	Website string
}

type statementTotal struct {
	Invoices formula.Decimal
	Payments formula.Decimal
	Net      formula.Decimal
}

// buildTransactingPartyStatementXLSX builds the statement workbook for one transacting party:
// posted invoices and payments with totals and the net balance.
func buildTransactingPartyStatementXLSX(ctx context.Context, app *core.App, partyName string, partyID int64) ([]byte, error) {
	header := partyHeader{Name: partyName}
	if pool, err := poolFromBus(app); err == nil {
		loaded, err := loadPartyHeader(ctx, pool, partyID)
		if err != nil {
			return nil, err
		}
		header = loaded
		if header.Name == "" {
			header.Name = partyName
		}
	}

	entries, err := loadStatementEntries(ctx, app, partyID)
	if err != nil {
		return nil, err
	}
	sortEntries(entries)

	cf := defaultCurrencyFormat(ctx, app)
	return writeStatementWorkbook(header, entries, requestLocation(ctx), time.Now(), cf.MinorUnit)
}

func loadStatementEntries(ctx context.Context, app *core.App, partyID int64) ([]StatementEntry, error) {
	var entries []StatementEntry
	for _, owner := range []string{"finance_invoices", "finance_payments"} {
		fn, ok := app.GetItem[StatementEntriesFunc](owner, "services", "statement_entries")
		if !ok || fn == nil {
			continue
		}
		rows, err := fn(ctx, partyID)
		if err != nil {
			return nil, err
		}
		entries = append(entries, rows...)
	}
	return entries, nil
}

func defaultCurrencyFormat(ctx context.Context, app *core.App) financeaccounts.CurrencyFormat {
	cf := financeaccounts.CurrencyFormat{MinorUnit: defaultMinor}
	if fn, ok := app.GetItem[financeaccounts.DefaultCurrencyFormatFunc]("finance_accounts", "services", "default_currency_format"); ok && fn != nil {
		if loaded, err := fn(ctx); err == nil {
			cf = loaded
		}
	}
	return cf
}

func requestLocation(ctx context.Context) *time.Location {
	tz, _ := ctx.Value(usersLib.CtxTZ).(string)
	if tz == "" {
		tz = defaultTimezone
	}
	if loc, err := time.LoadLocation(tz); err == nil {
		return loc
	}
	return time.UTC
}

func loadPartyHeader(ctx context.Context, pool *pgxpool.Pool, partyID int64) (partyHeader, error) {
	var (
		isIndividual                                     bool
		name                                             string
		addr1, addr2, city, pincode, state, phone, email *string
		gstin, pan, cin, website                         *string
	)
	err := pool.QueryRow(ctx, `
		SELECT c.is_individual,
		       CASE WHEN c.is_individual
		            THEN COALESCE(NULLIF(ct.name, ''), '#' || c.id::text)
		            ELSE COALESCE(NULLIF(co.name, ''), '#' || c.id::text) END,
		       co.address_line_1, co.address_line_2, co.city, co.pincode, co.state,
		       CASE WHEN c.is_individual THEN ct.phone ELSE co.phone END,
		       CASE WHEN c.is_individual THEN ct.email ELSE co.email END,
		       co.gstin, co.pan, co.cin, co.website
		FROM transacting_party.transacting_parties c
		LEFT JOIN companies.companies co ON co.id = c.company_id
		LEFT JOIN contacts.contacts ct ON ct.id = c.individual_id
		WHERE c.id = $1`, partyID).Scan(
		&isIndividual, &name, &addr1, &addr2, &city, &pincode, &state, &phone, &email,
		&gstin, &pan, &cin, &website,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return partyHeader{}, fmt.Errorf("transacting party %d not found", partyID)
	}
	if err != nil {
		return partyHeader{}, err
	}
	var parts []string
	for _, p := range []*string{addr1, addr2, city, pincode, state} {
		if t := trimPtr(p); t != "" {
			parts = append(parts, t)
		}
	}
	kind := "Company"
	if isIndividual {
		kind = "Contact"
	}
	return partyHeader{
		Name:    strings.TrimSpace(name),
		Kind:    kind,
		Address: strings.Join(parts, ", "),
		Phone:   trimPtr(phone),
		Email:   trimPtr(email),
		GSTIN:   trimPtr(gstin),
		PAN:     trimPtr(pan),
		CIN:     trimPtr(cin),
		Website: trimPtr(website),
	}, nil
}

func trimPtr(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

// headerRows lists the party detail rows, skipping empty optional values.
func headerRows(h partyHeader, generatedAt string) [][2]string {
	rows := [][2]string{{"Customer", h.Name}, {"Kind", h.Kind}}
	for _, kv := range [][2]string{
		{"Address", h.Address}, {"Phone", h.Phone}, {"Email", h.Email},
		{"GSTIN", h.GSTIN}, {"PAN", h.PAN}, {"CIN", h.CIN}, {"Website", h.Website},
	} {
		if kv[1] != "" {
			rows = append(rows, kv)
		}
	}
	return append(rows, [2]string{"Generated at", generatedAt})
}

// sortEntries orders by date, then invoices before payments, then number.
func sortEntries(entries []StatementEntry) {
	slices.SortStableFunc(entries, func(a, b StatementEntry) int {
		return cmp.Or(
			a.Date.Compare(b.Date),
			cmp.Compare(a.Kind.sortKey(), b.Kind.sortKey()),
			cmp.Compare(a.Number, b.Number),
		)
	})
}

func statementTotals(entries []StatementEntry) statementTotal {
	t := statementTotal{Invoices: formula.Zero, Payments: formula.Zero}
	for _, e := range entries {
		if e.Kind == StatementPayment {
			t.Payments = t.Payments.Add(e.Amount)
		} else {
			t.Invoices = t.Invoices.Add(e.Amount)
		}
	}
	t.Net = t.Invoices.Sub(t.Payments)
	return t
}

func amountNumFormat(minorUnit int) string {
	places := min(max(minorUnit, 0), 6)
	if places == 0 {
		return "#,##0"
	}
	return "#,##0." + strings.Repeat("0", places)
}

// sanitizeXLSXString removes characters disallowed in XML 1.0 spreadsheets and
// truncates the string to Excel's 32,767-character cell limit.
func sanitizeXLSXString(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if !(r == 0x9 || r == 0xA || r == 0xD || (r >= 0x20 && r < 0xFFFE)) {
			continue
		}
		if n >= excelMaxChars {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

func statementFilename(id int64, name string, now time.Time) string {
	var slug strings.Builder
	for _, r := range name {
		if r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			slug.WriteRune(r)
		} else {
			slug.WriteByte('_')
		}
	}
	s := strings.Trim(slug.String(), "_")
	if s == "" {
		s = "transacting_party"
	}
	return fmt.Sprintf("%s_%d_%s.xlsx", s, id, now.UTC().Format("20060102_150405"))
}

func writeStatementWorkbook(h partyHeader, entries []StatementEntry, loc *time.Location, generatedAt time.Time, minorUnit int) ([]byte, error) {
	if loc == nil {
		loc = time.UTC
	}
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", statementSheet); err != nil {
		return nil, err
	}
	sheet := statementSheet

	titleStyle, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 16}})
	if err != nil {
		return nil, err
	}
	boldStyle, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, err
	}
	dateFmt := "dd/mm/yyyy"
	dateStyle, err := f.NewStyle(&excelize.Style{CustomNumFmt: &dateFmt})
	if err != nil {
		return nil, err
	}
	amtFmt := amountNumFormat(minorUnit)
	amountStyle, err := f.NewStyle(&excelize.Style{CustomNumFmt: &amtFmt})
	if err != nil {
		return nil, err
	}
	summaryAmountStyle, err := f.NewStyle(&excelize.Style{CustomNumFmt: &amtFmt, Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, err
	}

	set := func(cell string, v any) error { return f.SetCellValue(sheet, cell, v) }
	cell := func(col, row int) string {
		c, _ := excelize.CoordinatesToCellName(col, row)
		return c
	}

	if err := set("A1", "Statement"); err != nil {
		return nil, err
	}
	if err := f.MergeCell(sheet, "A1", "F1"); err != nil {
		return nil, err
	}
	if err := f.SetCellStyle(sheet, "A1", "A1", titleStyle); err != nil {
		return nil, err
	}

	details := headerRows(h, generatedAt.In(loc).Format("02/01/2006 15:04:05"))
	for i, kv := range details {
		row := i + 2
		if err := set(cell(1, row), kv[0]); err != nil {
			return nil, err
		}
		if err := f.SetCellStyle(sheet, cell(1, row), cell(1, row), boldStyle); err != nil {
			return nil, err
		}
		if err := set(cell(2, row), sanitizeXLSXString(kv[1])); err != nil {
			return nil, err
		}
	}

	headerRow := len(details) + 3
	for i, title := range []string{"Sr. No.", "Item Number", "Date", "Type", "Remarks", "Amount"} {
		if err := set(cell(i+1, headerRow), title); err != nil {
			return nil, err
		}
	}
	if err := f.SetCellStyle(sheet, cell(1, headerRow), cell(6, headerRow), boldStyle); err != nil {
		return nil, err
	}

	row := headerRow + 1
	for i, e := range entries {
		local := e.Date.In(loc)
		day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
		kind := string(e.Kind)
		if kind == "" {
			kind = string(StatementInvoice)
		}
		vals := []any{i + 1, sanitizeXLSXString(e.Number), day, kind, sanitizeXLSXString(e.Remarks), e.Amount.Float64()}
		for c, v := range vals {
			if err := set(cell(c+1, row), v); err != nil {
				return nil, err
			}
		}
		if err := f.SetCellStyle(sheet, cell(3, row), cell(3, row), dateStyle); err != nil {
			return nil, err
		}
		if err := f.SetCellStyle(sheet, cell(6, row), cell(6, row), amountStyle); err != nil {
			return nil, err
		}
		row++
	}

	totals := statementTotals(entries)
	for _, t := range []struct {
		label string
		value formula.Decimal
	}{
		{"Total Invoices", totals.Invoices},
		{"Total Payments", totals.Payments},
		{"Net Balance", totals.Net},
	} {
		if err := set(cell(1, row), t.label); err != nil {
			return nil, err
		}
		if err := f.SetCellStyle(sheet, cell(1, row), cell(1, row), boldStyle); err != nil {
			return nil, err
		}
		if err := set(cell(6, row), t.value.Float64()); err != nil {
			return nil, err
		}
		if err := f.SetCellStyle(sheet, cell(6, row), cell(6, row), summaryAmountStyle); err != nil {
			return nil, err
		}
		row++
	}

	for col, width := range map[string]float64{"A": 18, "B": 42, "C": 14, "D": 14, "E": 40, "F": 16} {
		if err := f.SetColWidth(sheet, col, col, width); err != nil {
			return nil, err
		}
	}
	// Cells stay locked by default, so Excel refuses edits until the sheet is unprotected.
	if err := f.ProtectSheet(sheet, &excelize.SheetProtectionOptions{}); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

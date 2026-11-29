package lib

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/lariv-in/lariv/core"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	"github.com/xuri/excelize/v2"
)

func buildTransactingPartyStatementXLSX(ctx context.Context, app *core.App, partyName string, partyID int64) ([]byte, error) {
	var entries []StatementEntry
	if fn, ok := app.GetItem[StatementEntriesFunc]("finance_invoices", "services", "statement_entries"); ok && fn != nil {
		invEntries, err := fn(ctx, partyID)
		if err != nil {
			return nil, err
		}
		entries = append(entries, invEntries...)
	}
	if fn, ok := app.GetItem[StatementEntriesFunc]("finance_payments", "services", "statement_entries"); ok && fn != nil {
		payEntries, err := fn(ctx, partyID)
		if err != nil {
			return nil, err
		}
		entries = append(entries, payEntries...)
	}
	slices.SortFunc(entries, func(a, b StatementEntry) int {
		return cmp.Or(a.Date.Compare(b.Date), cmp.Compare(a.Number, b.Number))
	})

	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet := "Statement"
	_ = f.SetSheetName("Sheet1", sheet)

	_ = f.SetCellValue(sheet, "A1", "Transacting Party Statement")
	_ = f.SetCellValue(sheet, "A2", partyName)
	headers := []string{"Date", "Number", "Description", "Debit", "Credit", "Balance"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 4)
		_ = f.SetCellValue(sheet, cell, h)
	}

	running := formula.Zero
	for idx, e := range entries {
		row := idx + 5
		running = running.Add(e.Debit).Sub(e.Credit)
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), e.Date.Format("2006-01-02 15:04"))
		_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", row), e.Number)
		_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", row), e.Description)
		_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", row), e.Debit.FormatFixed(2))
		_ = f.SetCellValue(sheet, fmt.Sprintf("E%d", row), e.Credit.FormatFixed(2))
		_ = f.SetCellValue(sheet, fmt.Sprintf("F%d", row), running.FormatFixed(2))
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

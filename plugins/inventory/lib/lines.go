package lib

import (
	"encoding/json"
	"fmt"
	"strings"

	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

const (
	sideInput  = "input"
	sideOutput = "output"
)

// LineInput is one movement line submitted by a movement form.
type LineInput struct {
	// StockID identifies the target row in inventory_stocks.
	StockID int64
	// Qty is the non-negative line quantity parsed as a formula.Decimal.
	Qty formula.Decimal
	// QtyUnit is the unit string submitted for the line; blank defaults to the stock's unit.
	QtyUnit string
	// QtyType is the formula variable type name; blank defaults to the stock's type.
	QtyType string
}

type preparedLine struct {
	StockID int64
	Qty     formula.Decimal
	QtyUnit string
	QtyType string
}

type rawLine struct {
	StockID int64  `json:"stock_id"`
	Qty     string `json:"qty"`
	QtyUnit string `json:"qty_unit"`
	QtyType string `json:"qty_type"`
}

func defaultMovementLinesJSON() string {
	return `[{"stock_id":0,"stock_label":"","qty":"","qty_unit":"","qty_type":""}]`
}

// parseMovementLinesJSON parses the movement form's line JSON. Blank rows are skipped.
func parseMovementLinesJSON(raw string) ([]LineInput, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("add at least one line")
	}
	var rows []rawLine
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil, fmt.Errorf("lines are invalid")
	}
	out := make([]LineInput, 0, len(rows))
	for _, row := range rows {
		if row.StockID <= 0 && strings.TrimSpace(row.Qty) == "" {
			continue
		}
		qty, err := parseQty(row.Qty)
		if err != nil {
			return nil, err
		}
		out = append(out, LineInput{
			StockID: row.StockID,
			Qty:     qty,
			QtyUnit: row.QtyUnit,
			QtyType: row.QtyType,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("add at least one line")
	}
	return out, nil
}

func linesFormJSON(lines []formLine, names map[int64]string) string {
	if len(lines) == 0 {
		return defaultMovementLinesJSON()
	}
	type row struct {
		StockID    int64  `json:"stock_id"`
		StockLabel string `json:"stock_label"`
		Qty        string `json:"qty"`
		QtyUnit    string `json:"qty_unit"`
		QtyType    string `json:"qty_type"`
	}
	rows := make([]row, 0, len(lines))
	for _, line := range lines {
		rows = append(rows, row{
			StockID:    line.StockID,
			StockLabel: names[line.StockID],
			Qty:        line.Qty.String(),
			QtyUnit:    line.QtyUnit,
			QtyType:    line.QtyType,
		})
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return defaultMovementLinesJSON()
	}
	return string(b)
}

type formLine struct {
	ID      int64
	StockID int64
	Qty     formula.Decimal
	QtyUnit string
	QtyType string
}

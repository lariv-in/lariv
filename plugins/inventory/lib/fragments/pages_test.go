package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"

	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestStockTableContextMenu(t *testing.T) {
	rows := []StockRow{
		{
			IDText:     "1",
			Href:       "/dashboard/inventory/1",
			EditHref:   "/dashboard/inventory/1/edit",
			DeleteHref: "/dashboard/inventory/1/delete",
			Name:       "Steel",
		},
		{
			IDText: "2",
			Href:   "/dashboard/inventory/2",
			Name:   "Copper",
		},
	}

	var buf bytes.Buffer
	err := StockTable(TableView{
		Title:    "Stocks",
		Action:   "/dashboard/inventory",
		Page:     1,
		Pages:    1,
		PageSize: 25,
		Stocks:   rows,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/inventory/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/inventory/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if got := strings.Count(html, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu, got %d", got)
	}

	// Picker mode must never render context-menu.
	buf.Reset()
	err = StockTable(TableView{
		Title:    "Select stock",
		Action:   "/dashboard/inventory/pick",
		Page:     1,
		Pages:    1,
		PageSize: 25,
		Picker:   true,
		ForID:    "stock_id",
		Stocks:   rows,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), `slot="context-menu"`) {
		t.Fatalf("unexpected context-menu in picker mode: %s", buf.String())
	}
}

func TestMovementTableContextMenu(t *testing.T) {
	cols := []webcomponents.ColumnOption{{Key: "number", Label: "Number", Enabled: true}}
	enabled := map[string]bool{"number": true}
	rows := []MovementRow{
		{
			IDText:     "10",
			Href:       "/dashboard/inventory/movements/in/10",
			EditHref:   "/dashboard/inventory/movements/in/10/edit",
			DeleteHref: "/dashboard/inventory/movements/in/10/delete",
			Number:     "IN-001",
		},
		{
			IDText: "11",
			Href:   "/dashboard/inventory/movements/in/11",
			Number: "IN-002",
		},
	}

	var buf bytes.Buffer
	err := MovementTable(TableView{
		Title:     "Stock In",
		Action:    "/dashboard/inventory/movements/in",
		Columns:   cols,
		Enabled:   enabled,
		Page:      1,
		Pages:     1,
		PageSize:  25,
		Movements: rows,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/inventory/movements/in/10/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/inventory/movements/in/10/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if got := strings.Count(html, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu, got %d", got)
	}

	// Picker mode must never render context-menu.
	buf.Reset()
	err = MovementTable(TableView{
		Title:     "Select in movements",
		Action:    "/dashboard/inventory/movements/in/pick",
		Columns:   cols,
		Enabled:   enabled,
		Page:      1,
		Pages:     1,
		PageSize:  25,
		Picker:    true,
		ForID:     "in_sources",
		Movements: rows,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), `slot="context-menu"`) {
		t.Fatalf("unexpected context-menu in movement picker mode: %s", buf.String())
	}
}

package lib

import (
	"testing"
	"time"
)

func TestPeopleDefaultColumns(t *testing.T) {
	cols := columnNames(employeeModel())
	defaultCols, enabled := peopleDefaultColumns("employees", cols)
	if defaultCols != "employee_code,name,email" {
		t.Fatalf("employees defaultCols = %q, want employee_code,name,email", defaultCols)
	}
	if len(enabled) != 3 {
		t.Fatalf("employees enabled count = %d, want 3 (%v)", len(enabled), enabled)
	}
	for _, want := range []string{"employee_code", "name", "email"} {
		if !enabled[want] {
			t.Fatalf("employees missing default column %q", want)
		}
	}

	exCols := columnNames(exEmployeeModel())
	exDefaultCols, exEnabled := peopleDefaultColumns("ex_employees", exCols)
	if exDefaultCols != "" {
		t.Fatalf("ex_employees defaultCols = %q, want empty", exDefaultCols)
	}
	if len(exEnabled) != len(exCols) {
		t.Fatalf("ex_employees enabled count = %d, want %d", len(exEnabled), len(exCols))
	}
	for _, col := range exCols {
		if !exEnabled[col] {
			t.Fatalf("ex_employees missing column %q", col)
		}
	}
}

func TestPeopleRowCellsVerifiedBool(t *testing.T) {
	cols := []string{"id", "name", "verified"}

	cellsTrue, boolsTrue := peopleRowCells(cols, []any{int64(1), "Alice", true}, time.UTC, nil)
	if cellsTrue[2] != "" {
		t.Fatalf("expected empty string cell for verified=true, got %q", cellsTrue[2])
	}
	if got, ok := boolsTrue["verified"]; !ok || !got {
		t.Fatalf("expected boolsTrue[verified]=true, got (%v, %v)", got, ok)
	}

	cellsFalse, boolsFalse := peopleRowCells(cols, []any{int64(2), "Bob", false}, time.UTC, nil)
	if cellsFalse[2] != "" {
		t.Fatalf("expected empty string cell for verified=false, got %q", cellsFalse[2])
	}
	if got, ok := boolsFalse["verified"]; !ok || got {
		t.Fatalf("expected boolsFalse[verified]=false, got (%v, %v)", got, ok)
	}
}

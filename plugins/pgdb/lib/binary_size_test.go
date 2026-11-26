package lib

import (
	"math"
	"testing"
)

func TestBinarySizeString(t *testing.T) {
	tests := []struct {
		name string
		in   BinarySize
		want string
	}{
		{name: "zero", in: 0, want: "0 B"},
		{name: "bytes", in: 1023, want: "1023 B"},
		{name: "one KiB", in: 1024, want: "1 KiB"},
		{name: "fractional KiB", in: 1536, want: "1.5 KiB"},
		{name: "trailing zeros trimmed", in: 2 * 1024 * 1024, want: "2 MiB"},
		{name: "two decimals", in: 1024 + 10, want: "1.01 KiB"},
		{name: "rounds up into next unit", in: 1048575, want: "1 MiB"},
		{name: "GiB", in: 3 * 1024 * 1024 * 1024, want: "3 GiB"},
		{name: "TiB", in: 5 << 40, want: "5 TiB"},
		{name: "PiB", in: 7 << 50, want: "7 PiB"},
		{name: "max int64", in: math.MaxInt64, want: "8 EiB"},
		{name: "negative bytes", in: -512, want: "-512 B"},
		{name: "negative KiB", in: -1536, want: "-1.5 KiB"},
		{name: "min int64", in: math.MinInt64, want: "-8 EiB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.String(); got != tt.want {
				t.Fatalf("BinarySize(%d).String() = %q, want %q", int64(tt.in), got, tt.want)
			}
		})
	}
}

func TestBinarySizeFieldSqlTypeAndInsert(t *testing.T) {
	size := &Field[BinarySize]{Column: "size", Required: true}
	ptr := &Field[*BinarySize]{Column: "maybe_size"}

	if got, err := size.SqlType(); err != nil || got != "bigint" {
		t.Fatalf("size.SqlType() = %q, %v", got, err)
	}
	if got, err := ptr.SqlType(); err != nil || got != "bigint" {
		t.Fatalf("ptr.SqlType() = %q, %v", got, err)
	}

	files := &Model{Table: "files", Fields: []ModelField{size}}
	sql, args, err := files.Insert(size.Value(BinarySize(1536))).SQL()
	if err != nil {
		t.Fatal(err)
	}
	want := `INSERT INTO "files" ("size") VALUES ($1::bigint)`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != BinarySize(1536) {
		t.Fatalf("args = %#v", args)
	}
}

func TestBinarySizeValueScanRoundTrip(t *testing.T) {
	in := BinarySize(123456789)
	v, err := in.Value()
	if err != nil {
		t.Fatal(err)
	}
	if v != int64(123456789) {
		t.Fatalf("Value() = %#v, want int64", v)
	}

	var out BinarySize
	if err := out.Scan(v); err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("Scan round trip = %d, want %d", out, in)
	}
}

func TestBinarySizeScanRejectsNullAndOtherTypes(t *testing.T) {
	var s BinarySize
	if err := s.Scan(nil); err == nil {
		t.Fatal("Scan(nil) returned nil error, want error")
	}
	if err := s.Scan("1024"); err == nil {
		t.Fatal("Scan(string) returned nil error, want error")
	}
}

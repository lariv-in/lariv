package lib

import (
	"errors"
	"strings"
	"testing"
)

func TestPhoneNumberSqlType(t *testing.T) {
	phone := &Field[PhoneNumber]{Column: "phone", Required: true}
	ptr := &Field[*PhoneNumber]{Column: "alt_phone"}

	if got, err := phone.SqlType(); err != nil || got != "text" {
		t.Fatalf("phone.SqlType() = %q, %v; want text, nil", got, err)
	}
	if got, err := ptr.SqlType(); err != nil || got != "text" {
		t.Fatalf("ptr.SqlType() = %q, %v; want text, nil", got, err)
	}
}

func TestPhoneNumberParseAndValuerScan(t *testing.T) {
	orig := DefaultPhoneCountry()
	t.Cleanup(func() { SetDefaultPhoneCountry(orig) })
	SetDefaultPhoneCountry("IN")

	got, err := ParsePhoneNumber("9876543210", "IN")
	if err != nil {
		t.Fatalf("ParsePhoneNumber local: %v", err)
	}
	if got != "+919876543210" {
		t.Fatalf("ParsePhoneNumber local = %q, want +919876543210", got)
	}

	intl, err := ParsePhoneNumber("+1 817-569-8900", "IN")
	if err != nil {
		t.Fatalf("ParsePhoneNumber intl: %v", err)
	}
	if intl != "+18175698900" {
		t.Fatalf("ParsePhoneNumber intl = %q, want +18175698900", intl)
	}

	if _, err := ParsePhoneNumber("12345", "IN"); err == nil {
		t.Fatal("expected error for invalid phone number")
	}

	val, err := PhoneNumber("9876543210").Value()
	if err != nil || val != "+919876543210" {
		t.Fatalf("PhoneNumber.Value() = %v, %v; want +919876543210, nil", val, err)
	}

	var scanned PhoneNumber
	if err := scanned.Scan("+919876543210"); err != nil || scanned != "+919876543210" {
		t.Fatalf("Scan(string) = %q, %v", scanned, err)
	}
	if err := scanned.Scan([]byte("+18175698900")); err != nil || scanned != "+18175698900" {
		t.Fatalf("Scan([]byte) = %q, %v", scanned, err)
	}
	if err := scanned.Scan(nil); err == nil {
		t.Fatal("expected Scan(nil) to fail")
	}
}

func TestPhoneNumberInsertAndUpdateValidation(t *testing.T) {
	orig := DefaultPhoneCountry()
	t.Cleanup(func() { SetDefaultPhoneCountry(orig) })
	SetDefaultPhoneCountry("IN")

	id := &Field[int]{Column: "id", Required: true}
	phone := &Field[PhoneNumber]{Column: "phone", Required: true}
	altPhone := &Field[*PhoneNumber]{Column: "alt_phone"}
	usPhone := &Field[PhoneNumber]{Column: "us_phone", DefaultCountry: "US"}
	contacts := &Model{Table: "contacts", Fields: []ModelField{id, phone, altPhone, usPhone}}

	// Insert normalizes local and per-field default country numbers.
	_, args, err := contacts.Insert(
		id.Value(1),
		phone.Value("9876543210"),
		usPhone.Value("8175698900"),
	).SQL()
	if err != nil {
		t.Fatalf("Insert SQL failed: %v", err)
	}
	if len(args) != 3 || args[1] != PhoneNumber("+919876543210") || args[2] != PhoneNumber("+18175698900") {
		t.Fatalf("Insert args = %#v", args)
	}

	// Insert rejects invalid phone number.
	if _, _, err := contacts.Insert(id.Value(1), phone.Value("not-a-phone")).SQL(); err == nil {
		t.Fatal("expected error for invalid phone number on Insert")
	}

	// Insert rejects empty string on Required phone field.
	if _, _, err := contacts.Insert(id.Value(1), phone.Value("")).SQL(); !errors.Is(err, ErrMissingRequired) {
		t.Fatalf("expected ErrMissingRequired for empty required phone, got %v", err)
	}

	// Insert allows nil on nullable *PhoneNumber.
	_, args, err = contacts.Insert(
		id.Value(1),
		phone.Value("9876543210"),
		altPhone.Value(nil),
	).SQL()
	if err != nil {
		t.Fatalf("Insert with nil altPhone failed: %v", err)
	}
	if args[2] != (*PhoneNumber)(nil) {
		t.Fatalf("expected nil *PhoneNumber arg, got %#v", args[2])
	}

	// Update normalizes valid phone number and rejects invalid ones.
	_, args, err = contacts.Update(phone.Value("9876543210")).Where(id.Eq(1)).SQL()
	if err != nil {
		t.Fatalf("Update SQL failed: %v", err)
	}
	if args[0] != PhoneNumber("+919876543210") {
		t.Fatalf("Update arg = %#v, want +919876543210", args[0])
	}
	if _, _, err := contacts.Update(phone.Value("123")).Where(id.Eq(1)).SQL(); err == nil {
		t.Fatal("expected error for invalid phone number on Update")
	}
}

func TestPgDBDefaultCountryValidation(t *testing.T) {
	if _, err := validatePgDBDefaultCountry(&PgDBConfig{}); err == nil || !strings.Contains(err.Error(), "[pgdb].defaultCountry is required") {
		t.Fatalf("expected required error, got %v", err)
	}
	if _, err := validatePgDBDefaultCountry(&PgDBConfig{DefaultCountry: "INVALID"}); err == nil || !strings.Contains(err.Error(), "invalid [pgdb].defaultCountry") {
		t.Fatalf("expected invalid country error, got %v", err)
	}
	cfg := &PgDBConfig{DefaultCountry: " in "}
	got, err := validatePgDBDefaultCountry(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "IN" || cfg.DefaultCountry != "IN" {
		t.Fatalf("normalized country = (%q, %q), want (\"IN\", \"IN\")", got, cfg.DefaultCountry)
	}
}

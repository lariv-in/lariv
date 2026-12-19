package lib

import (
	"net/mail"
	"strings"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// normalizeEmail trims whitespace and extracts the bare address via mail.ParseAddress.
// Empty input returns (nil, nil) so optional email columns store SQL NULL.
func normalizeEmail(raw string) (*string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	addr, err := mail.ParseAddress(raw)
	if err != nil {
		return nil, err
	}
	address := addr.Address
	return &address, nil
}

// normalizePhone parses raw into E.164 format using pgdb.DefaultPhoneCountry(),
// falling back to "IN" when no global country has been configured yet.
func normalizePhone(raw string) (pgdb.PhoneNumber, error) {
	country := pgdb.DefaultPhoneCountry()
	if country == "" {
		country = "IN"
	}
	return pgdb.ParsePhoneNumber(raw, country)
}

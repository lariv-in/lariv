package lib

import (
	"net/mail"
	"strings"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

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

func normalizePhone(raw string) (pgdb.PhoneNumber, error) {
	country := pgdb.DefaultPhoneCountry()
	if country == "" {
		country = "IN"
	}
	return pgdb.ParsePhoneNumber(raw, country)
}

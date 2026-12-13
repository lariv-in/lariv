package lib

import (
	"fmt"
	"strings"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	"github.com/nyaruka/phonenumbers"
)

// PhoneLinks parses raw using the configured default country (falling back to "IN")
// and returns tel: and https://wa.me/ URLs. Empty or invalid phone numbers return ("", "").
func PhoneLinks(raw string) (telHref string, whatsappHref string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ""
	}
	country := pgdb.DefaultPhoneCountry()
	if country == "" {
		country = "IN"
	}
	num, err := phonenumbers.Parse(trimmed, country)
	if err != nil || !phonenumbers.IsValidNumber(num) {
		return "", ""
	}
	telHref = "tel:" + phonenumbers.Format(num, phonenumbers.E164)
	whatsappHref = fmt.Sprintf("https://wa.me/%d%d", num.GetCountryCode(), num.GetNationalNumber())
	return telHref, whatsappHref
}

// MailtoHref trims email and returns a mailto: URL when it looks like an email address.
func MailtoHref(email string) string {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" || !strings.Contains(trimmed, "@") {
		return ""
	}
	return "mailto:" + trimmed
}

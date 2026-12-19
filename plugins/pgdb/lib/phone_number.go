package lib

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/nyaruka/phonenumbers"
)

// PhoneNumber is a phone number stored in a PostgreSQL text column in E.164 format.
type PhoneNumber string

var (
	defaultPhoneCountryMu sync.RWMutex
	defaultPhoneCountry   string
)

// SetDefaultPhoneCountry sets the default ISO 3166-1 alpha-2 country code used when
// parsing local phone numbers for PhoneNumber fields without an explicit DefaultCountry.
func SetDefaultPhoneCountry(country string) {
	defaultPhoneCountryMu.Lock()
	defer defaultPhoneCountryMu.Unlock()
	defaultPhoneCountry = strings.ToUpper(strings.TrimSpace(country))
}

// DefaultPhoneCountry returns the configured default ISO 3166-1 alpha-2 country code.
func DefaultPhoneCountry() string {
	defaultPhoneCountryMu.RLock()
	defer defaultPhoneCountryMu.RUnlock()
	return defaultPhoneCountry
}

// ParsePhoneNumber parses raw using defaultCountry (ISO 3166-1 alpha-2), validates it
// with nyaruka/phonenumbers, and returns it formatted in E.164.
// An empty or whitespace-only raw string returns ("", nil).
func ParsePhoneNumber(raw string, defaultCountry string) (PhoneNumber, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	country := strings.ToUpper(strings.TrimSpace(defaultCountry))
	num, err := phonenumbers.Parse(trimmed, country)
	if err != nil {
		return "", fmt.Errorf("pgdb: invalid phone number: %w", err)
	}
	if !phonenumbers.IsValidNumber(num) {
		return "", errors.New("pgdb: invalid phone number")
	}
	return PhoneNumber(phonenumbers.Format(num, phonenumbers.E164)), nil
}

// String returns the E.164 phone number string.
func (p PhoneNumber) String() string {
	return string(p)
}

// Value implements driver.Valuer, validating and normalizing non-empty phone numbers
// using the configured default country.
func (p PhoneNumber) Value() (driver.Value, error) {
	if strings.TrimSpace(string(p)) == "" {
		return "", nil
	}
	normalized, err := ParsePhoneNumber(string(p), DefaultPhoneCountry())
	if err != nil {
		return nil, err
	}
	return string(normalized), nil
}

// Scan implements sql.Scanner for reading a text column. A NULL is an error
// because PhoneNumber is not nullable; use *PhoneNumber for nullable columns.
func (p *PhoneNumber) Scan(src any) error {
	switch v := src.(type) {
	case string:
		*p = PhoneNumber(v)
		return nil
	case []byte:
		*p = PhoneNumber(v)
		return nil
	case nil:
		return errors.New("pgdb: cannot scan NULL into PhoneNumber")
	default:
		return fmt.Errorf("pgdb: cannot scan %T into PhoneNumber", src)
	}
}

// valueValidator supplements driver.Valuer at Insert/Update time so pgdb can
// enforce Field.Required, apply Field.DefaultCountry overrides, and normalize
// *PhoneNumber or plain string inputs before SQL argument binding.
type valueValidator interface {
	validateAndNormalize(v any) (any, error)
}

func (f *Field[T]) isPhoneNumberField() (isPtr bool, ok bool) {
	if f == nil {
		return false, false
	}
	var zero T
	switch any(zero).(type) {
	case PhoneNumber:
		return false, true
	case *PhoneNumber:
		return true, true
	default:
		return false, false
	}
}

func (f *Field[T]) validateAndNormalize(v any) (any, error) {
	isPtr, ok := f.isPhoneNumberField()
	if !ok {
		return v, nil
	}
	country := f.DefaultCountry
	if strings.TrimSpace(country) == "" {
		country = DefaultPhoneCountry()
	}

	if isPtr {
		if v == nil {
			if f.Required {
				return nil, fmt.Errorf("%w: %s", ErrMissingRequired, f.Name())
			}
			return (*PhoneNumber)(nil), nil
		}
		var raw string
		switch x := v.(type) {
		case *PhoneNumber:
			if x == nil {
				if f.Required {
					return nil, fmt.Errorf("%w: %s", ErrMissingRequired, f.Name())
				}
				return (*PhoneNumber)(nil), nil
			}
			raw = string(*x)
		case PhoneNumber:
			raw = string(x)
		case string:
			raw = x
		default:
			return nil, fmt.Errorf("pgdb: invalid phone number value type %T for %s", v, f.Name())
		}
		if strings.TrimSpace(raw) == "" {
			if f.Required {
				return nil, fmt.Errorf("%w: %s", ErrMissingRequired, f.Name())
			}
			empty := PhoneNumber("")
			return &empty, nil
		}
		normalized, err := ParsePhoneNumber(raw, country)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name(), err)
		}
		return &normalized, nil
	}

	var raw string
	switch x := v.(type) {
	case PhoneNumber:
		raw = string(x)
	case string:
		raw = x
	default:
		return nil, fmt.Errorf("pgdb: invalid phone number value type %T for %s", v, f.Name())
	}
	if strings.TrimSpace(raw) == "" {
		if f.Required {
			return nil, fmt.Errorf("%w: %s", ErrMissingRequired, f.Name())
		}
		return PhoneNumber(""), nil
	}
	normalized, err := ParsePhoneNumber(raw, country)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Name(), err)
	}
	return normalized, nil
}

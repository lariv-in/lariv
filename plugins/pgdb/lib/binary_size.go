package lib

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// BinarySize is a byte count stored in a PostgreSQL bigint column. String
// formats it with IEC binary prefixes (KiB, MiB, ...) as defined by NIST.
type BinarySize int64

// binarySizeUnits lists the multiples above bytes in ascending order. shift is
// the power of two for the unit: 1 KiB = 1 << 10 bytes.
var binarySizeUnits = []struct {
	suffix string
	shift  uint
}{
	{suffix: "KiB", shift: 10},
	{suffix: "MiB", shift: 20},
	{suffix: "GiB", shift: 30},
	{suffix: "TiB", shift: 40},
	{suffix: "PiB", shift: 50},
	{suffix: "EiB", shift: 60},
}

// binarySizeParseUnits maps lowercased unit suffixes to their byte multipliers:
// B (1), IEC binary prefixes (KiB..EiB, powers of 1024), and SI decimal
// prefixes (KB..EB, powers of 1000).
var binarySizeParseUnits = map[string]float64{
	"b":   1,
	"kib": 1 << 10,
	"mib": 1 << 20,
	"gib": 1 << 30,
	"tib": 1 << 40,
	"pib": 1 << 50,
	"eib": 1 << 60,
	"kb":  1e3,
	"mb":  1e6,
	"gb":  1e9,
	"tb":  1e12,
	"pb":  1e15,
	"eb":  1e18,
}

// binarySizeLiteralRe matches "<decimal> <unit>" such as "1.5 KiB". The decimal
// may have a sign and a fraction. The unit is looked up in binarySizeParseUnits.
var binarySizeLiteralRe = regexp.MustCompile(`^([+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+))\s*([A-Za-z]+)$`)

// isBinarySize reports whether the field's Go type is BinarySize or *BinarySize.
func (f *Field[T]) isBinarySize() bool {
	if f == nil {
		return false
	}
	var zero T
	switch any(zero).(type) {
	case BinarySize, *BinarySize:
		return true
	default:
		return false
	}
}

// isBinarySizeField reports whether f is a field whose Go type is BinarySize.
func isBinarySizeField(f ModelField) bool {
	bs, ok := f.(interface{ isBinarySize() bool })
	return ok && bs.isBinarySize()
}

// parseBinarySizeLiteral returns the byte count for a lucene literal compared
// with a BinarySize field. An int is a byte count. A string is either an integer
// byte count, or "<decimal> <unit>" scaled by the unit and rounded to the nearest
// byte. The unit is matched case-insensitively against B, IEC binary prefixes
// (KiB..EiB, powers of 1024), and SI decimal prefixes (KB..EB, powers of 1000).
// ok is false for any other value, and for a string that matches neither form
// or does not fit in an int64.
func parseBinarySizeLiteral(v any) (size BinarySize, ok bool) {
	switch x := v.(type) {
	case int:
		return BinarySize(x), true
	case string:
		s := strings.TrimSpace(x)
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return BinarySize(n), true
		}
		m := binarySizeLiteralRe.FindStringSubmatch(s)
		if m == nil {
			return 0, false
		}
		mult, ok := binarySizeParseUnits[strings.ToLower(m[2])]
		if !ok {
			return 0, false
		}
		f, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return 0, false
		}
		bytes := math.Round(f * mult)
		if bytes < -(1<<63) || bytes >= 1<<63 {
			return 0, false
		}
		return BinarySize(bytes), true
	default:
		return 0, false
	}
}

// String returns the size scaled to the largest binary unit that does not
// exceed it, e.g. "512 B", "1.5 KiB", "2 MiB". Values are rounded to two
// decimal places with trailing zeros removed.
func (s BinarySize) String() string {
	mag := uint64(s)
	sign := ""
	if s < 0 {
		sign = "-"
		mag = ^mag + 1 // two's complement magnitude; also correct for math.MinInt64
	}
	if mag < 1<<10 {
		return sign + strconv.FormatUint(mag, 10) + " B"
	}

	idx := 0
	for idx+1 < len(binarySizeUnits) && mag >= uint64(1)<<binarySizeUnits[idx+1].shift {
		idx++
	}
	scaled := roundBinarySize(mag, binarySizeUnits[idx].shift)
	// Rounding can carry up to 1024 of the current unit (1023.999 KiB -> 1024 KiB);
	// promote to the next unit so the output reads "1 MiB" instead.
	if scaled >= 1024 && idx+1 < len(binarySizeUnits) {
		idx++
		scaled = roundBinarySize(mag, binarySizeUnits[idx].shift)
	}

	num := strconv.FormatFloat(scaled, 'f', 2, 64)
	num = strings.TrimSuffix(strings.TrimRight(num, "0"), ".")
	return sign + num + " " + binarySizeUnits[idx].suffix
}

// roundBinarySize returns mag divided by 2^shift, rounded to two decimal places.
func roundBinarySize(mag uint64, shift uint) float64 {
	return math.Round(float64(mag)/float64(uint64(1)<<shift)*100) / 100
}

// Value implements driver.Valuer so the value is written as a bigint.
func (s BinarySize) Value() (driver.Value, error) {
	return int64(s), nil
}

// Scan implements sql.Scanner for reading a bigint column. A NULL is an error
// because BinarySize is not nullable; use *BinarySize for nullable columns.
func (s *BinarySize) Scan(src any) error {
	switch v := src.(type) {
	case int64:
		*s = BinarySize(v)
		return nil
	case nil:
		return errors.New("pgdb: cannot scan NULL into BinarySize")
	default:
		return fmt.Errorf("pgdb: cannot scan %T into BinarySize", src)
	}
}

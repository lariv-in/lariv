package lib

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

// Scale is the fixed-point decimal precision (6 fractional digits).
const Scale = 6

const scaleFactor int64 = 1_000_000

var bigScaleFactor = big.NewInt(scaleFactor)

// Decimal is a fixed-point number with 6 fractional digits, suitable for exact
// financial quantities, rates, percentages, and ledger amounts.
type Decimal struct {
	scaled int64
}

// Zero is the zero Decimal.
var Zero = Decimal{}

// DecimalFromInt returns a Decimal representing v.
func DecimalFromInt(v int64) Decimal {
	return Decimal{scaled: v * scaleFactor}
}

// DecimalFromScaled returns a Decimal from a raw 1e-6 scaled integer.
func DecimalFromScaled(scaled int64) Decimal {
	return Decimal{scaled: scaled}
}

// DecimalFromFloat converts a finite float64 into a Decimal rounded to 6 decimal places.
func DecimalFromFloat(v float64) (Decimal, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return Zero, errors.New("decimal value must be finite")
	}
	scaled := math.Round(v * float64(scaleFactor))
	if scaled > float64(math.MaxInt64) || scaled < float64(math.MinInt64) {
		return Zero, errors.New("decimal value out of range")
	}
	return Decimal{scaled: int64(scaled)}, nil
}

// ParseDecimal parses a decimal string (e.g. "123.45", "-0.5", "100") with
// half-away-from-zero rounding beyond 6 fractional digits.
func ParseDecimal(raw string) (Decimal, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Zero, errors.New("empty decimal string")
	}
	neg := false
	switch s[0] {
	case '-':
		neg = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	if s == "" {
		return Zero, fmt.Errorf("invalid decimal %q", raw)
	}

	intPart, fracPart, hasDot := strings.Cut(s, ".")
	if hasDot && strings.ContainsRune(fracPart, '.') {
		return Zero, fmt.Errorf("invalid decimal %q", raw)
	}
	if intPart == "" && fracPart == "" {
		return Zero, fmt.Errorf("invalid decimal %q", raw)
	}

	var whole int64
	if intPart != "" {
		var err error
		whole, err = strconv.ParseInt(intPart, 10, 64)
		if err != nil {
			return Zero, fmt.Errorf("invalid decimal %q: %w", raw, err)
		}
	}

	var frac int64
	if fracPart != "" {
		for i := 0; i < len(fracPart); i++ {
			if fracPart[i] < '0' || fracPart[i] > '9' {
				return Zero, fmt.Errorf("invalid decimal %q", raw)
			}
		}
		roundUp := false
		if len(fracPart) > Scale {
			roundUp = fracPart[Scale] >= '5'
			fracPart = fracPart[:Scale]
		}
		padded := fracPart + strings.Repeat("0", Scale-len(fracPart))
		var err error
		frac, err = strconv.ParseInt(padded, 10, 64)
		if err != nil {
			return Zero, fmt.Errorf("invalid decimal %q: %w", raw, err)
		}
		if roundUp {
			frac++
		}
	}

	if whole > (math.MaxInt64-frac)/scaleFactor {
		return Zero, fmt.Errorf("decimal %q out of range", raw)
	}
	scaled := whole*scaleFactor + frac
	if neg {
		scaled = -scaled
	}
	return Decimal{scaled: scaled}, nil
}

// Scaled returns the raw 1e-6 scaled integer.
func (d Decimal) Scaled() int64 { return d.scaled }

// Float64 converts d to float64 (for expression evaluation; never for storage).
func (d Decimal) Float64() float64 {
	return float64(d.scaled) / float64(scaleFactor)
}

// IsZero reports whether d == 0.
func (d Decimal) IsZero() bool { return d.scaled == 0 }

// Sign returns -1, 0, or 1.
func (d Decimal) Sign() int {
	if d.scaled < 0 {
		return -1
	}
	if d.scaled > 0 {
		return 1
	}
	return 0
}

// Cmp compares d and other, returning -1, 0, or 1.
func (d Decimal) Cmp(other Decimal) int {
	if d.scaled < other.scaled {
		return -1
	}
	if d.scaled > other.scaled {
		return 1
	}
	return 0
}

// Neg returns -d.
func (d Decimal) Neg() Decimal { return Decimal{scaled: -d.scaled} }

// Abs returns |d|.
func (d Decimal) Abs() Decimal {
	if d.scaled < 0 {
		return Decimal{scaled: -d.scaled}
	}
	return d
}

// Add returns d + other.
func (d Decimal) Add(other Decimal) Decimal {
	return Decimal{scaled: d.scaled + other.scaled}
}

// Sub returns d - other.
func (d Decimal) Sub(other Decimal) Decimal {
	return Decimal{scaled: d.scaled - other.scaled}
}

// Mul returns d * other rounded half-away-from-zero to 6 decimal places.
func (d Decimal) Mul(other Decimal) Decimal {
	prod := new(big.Int).Mul(big.NewInt(d.scaled), big.NewInt(other.scaled))
	return Decimal{scaled: divRoundHalfAway(prod, bigScaleFactor).Int64()}
}

// Div returns d / other rounded half-away-from-zero to 6 decimal places.
func (d Decimal) Div(other Decimal) (Decimal, error) {
	if other.scaled == 0 {
		return Zero, errors.New("division by zero")
	}
	num := new(big.Int).Mul(big.NewInt(d.scaled), bigScaleFactor)
	return Decimal{scaled: divRoundHalfAway(num, big.NewInt(other.scaled)).Int64()}, nil
}

// Sum returns the sum of ds.
func Sum(ds ...Decimal) Decimal {
	var total int64
	for _, d := range ds {
		total += d.scaled
	}
	return Decimal{scaled: total}
}

// divRoundHalfAway divides num by den using half-away-from-zero rounding.
func divRoundHalfAway(num, den *big.Int) *big.Int {
	q, r := new(big.Int).QuoRem(num, den, new(big.Int))
	if r.Sign() == 0 {
		return q
	}
	absR := new(big.Int).Abs(r)
	absDen := new(big.Int).Abs(den)
	twiceR := new(big.Int).Lsh(absR, 1)
	if twiceR.Cmp(absDen) >= 0 {
		if (num.Sign() < 0) != (den.Sign() < 0) {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return q
}

// String formats d with trailing fractional zeros trimmed.
func (d Decimal) String() string {
	neg := d.scaled < 0
	abs := d.scaled
	if neg {
		abs = -abs
	}
	whole := abs / scaleFactor
	frac := abs % scaleFactor
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	b.WriteString(strconv.FormatInt(whole, 10))
	if frac != 0 {
		fracStr := fmt.Sprintf("%06d", frac)
		fracStr = strings.TrimRight(fracStr, "0")
		b.WriteByte('.')
		b.WriteString(fracStr)
	}
	return b.String()
}

// FormatFixed formats d with exactly places fractional digits (0 <= places <= 6).
func (d Decimal) FormatFixed(places int) string {
	if places < 0 {
		places = 0
	}
	if places > Scale {
		places = Scale
	}
	// Round to target places half-away-from-zero.
	step := int64(1)
	for i := 0; i < Scale-places; i++ {
		step *= 10
	}
	neg := d.scaled < 0
	abs := d.scaled
	if neg {
		abs = -abs
	}
	if step > 1 {
		rem := abs % step
		abs = (abs / step) * step
		if rem*2 >= step {
			abs += step
		}
	}
	whole := abs / scaleFactor
	frac := (abs % scaleFactor) / step
	var b strings.Builder
	if neg && abs != 0 {
		b.WriteByte('-')
	}
	b.WriteString(strconv.FormatInt(whole, 10))
	if places > 0 {
		b.WriteByte('.')
		b.WriteString(fmt.Sprintf("%0*d", places, frac))
	}
	return b.String()
}

// FormatCurrency formats d with symbol and minorUnit decimal places.
func (d Decimal) FormatCurrency(symbol string, minorUnit int) string {
	num := d.Abs().FormatFixed(minorUnit)
	prefix := ""
	if d.scaled < 0 {
		prefix = "-"
	}
	if symbol == "" {
		return prefix + num
	}
	return prefix + symbol + " " + num
}

// Scan implements sql.Scanner for numeric/text/int values from Postgres/pgx.
func (d *Decimal) Scan(src any) error {
	if src == nil {
		*d = Zero
		return nil
	}
	switch v := src.(type) {
	case Decimal:
		*d = v
		return nil
	case string:
		parsed, err := ParseDecimal(v)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	case []byte:
		parsed, err := ParseDecimal(string(v))
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	case int64:
		*d = DecimalFromInt(v)
		return nil
	case float64:
		parsed, err := DecimalFromFloat(v)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	case pgtype.Numeric:
		return d.ScanNumeric(v)
	default:
		return fmt.Errorf("cannot scan %T into Decimal", src)
	}
}

// ScanNumeric converts a pgtype.Numeric into a Decimal.
func (d *Decimal) ScanNumeric(n pgtype.Numeric) error {
	if !n.Valid || n.NaN {
		*d = Zero
		return nil
	}
	if n.Int == nil {
		*d = Zero
		return nil
	}
	num := new(big.Int).Set(n.Int)
	shift := int(n.Exp) + Scale
	if shift > 0 {
		mul := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(shift)), nil)
		num.Mul(num, mul)
	} else if shift < 0 {
		div := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-shift)), nil)
		num = divRoundHalfAway(num, div)
	}
	if !num.IsInt64() {
		return errors.New("numeric value out of Decimal range")
	}
	*d = Decimal{scaled: num.Int64()}
	return nil
}

// NumericValue converts d to a pgtype.Numeric for pgx queries.
func (d Decimal) NumericValue() pgtype.Numeric {
	return pgtype.Numeric{
		Int:   big.NewInt(d.scaled),
		Exp:   -Scale,
		Valid: true,
	}
}

// Value implements driver.Valuer.
func (d Decimal) Value() (driver.Value, error) {
	return d.String(), nil
}

// MarshalJSON encodes d as a decimal string to preserve exact precision.
func (d Decimal) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

// UnmarshalJSON decodes either a JSON string or JSON number into d.
func (d *Decimal) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*d = Zero
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return err
		}
		parsed, err := ParseDecimal(str)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	}
	parsed, err := ParseDecimal(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

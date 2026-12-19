# `lariv.formula`

`lariv.formula` (`v0.0.1`, fingerprint `77541b17-aa69-46ac-9b37-58c00ad6857b`) is a library plugin providing 6-decimal fixed-point arithmetic (`Decimal`), unit-aware variable schemas and measures, and `expr-lang/expr` formula validation and evaluation.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    S["VariableSchema<br/>(JSON or Go map)"] --> V["ValidateFormula<br/>(expr.Compile + AsFloat64)"]
    S --> E["EvalFormula"]
    MV["VariableValues<br/>(Measure per var)"] --> C["Measure.Convert<br/>(to AcceptedUnit)"]
    C --> E
    E --> D["Decimal<br/>(rounded to 6 places)"]
```

No plugin dependencies and no lifecycle phases (`GetPlugin` returns metadata only).

## Bus Keys

None.

## Surface Area

### Fixed-Point Decimals (`decimal.go`)

- `Scale = 6`, `Zero`, `Decimal` (unexported `scaled int64`, representing `scaled × 10⁻⁶`).
- **Constructors & parsing**: `DecimalFromInt`, `DecimalFromScaled`, `DecimalFromFloat`, `ParseDecimal` (half-away-from-zero beyond 6 fractional digits), `Sum`.
- **Arithmetic & comparison**: `Scaled`, `Float64`, `IsZero`, `Sign`, `Cmp`, `Neg`, `Abs`, `Add`, `Sub`, `Mul`, `Div`.
- **Formatting**: `String` (trims trailing fractional zeros), `FormatFixed(places)` (clamped to `[0, 6]`), `FormatCurrency(symbol, minorUnit)`.
- **Database & JSON**: `Scan` (`sql.Scanner` for `nil`, `Decimal`, `string`, `[]byte`, `int64`, `float64`, `pgtype.Numeric`), `ScanNumeric`, `NumericValue`, `Value` (`driver.Valuer`), `MarshalJSON` (string), `UnmarshalJSON` (string, number, or `null`).

### Variable Domains & Units (`measure.go`)

- `VariableType` constants: `TypeLength` (`mm`, `cm`, `m`, `km`, `in`, `ft`, `yd`), `TypeWeight` (`mg`, `g`, `kg`, `t`, `oz`, `lb`), `TypeDuration` (`s`, `min`, `h`, `d`), `TypeQuantity` (`Number`, `Pair`, `Dozen`, `Gross`), `TypeDecimal` (`None`), `TypePercent` (`%`).
- `AllVariableTypes`, `ParseVariableType`, `DefaultUnit`, `UnitsForType`.
- `VariableDef{Type, AcceptedUnit}`, `VariableSchema`, `Measure{Kind, Value, Unit}`, `VariableValues`.
- `(Measure).Convert(targetUnit string) (Decimal, error)` — converts via canonical base unit (`m`, `kg`, `s`, `Number`, `None`, `%`).
- `ParseSchema`, `SchemaToJSON`, `ParseValues`, `ValuesToJSON`, `FormatValuesDisplay`.

### Formula Validation & Evaluation (`eval.go`)

- `ValidateFormula(formula string, schema VariableSchema) error` — compiles `formula` with every schema variable bound to `float64(1)` and requires a `float64` result.
- `EvalFormula(formula string, schema VariableSchema, values VariableValues) (Decimal, error)` — converts schema variables to their `AcceptedUnit`, passes extra `values` unchanged as `float64`, runs `expr`, and converts the result back via `DecimalFromFloat`.
- **Built-in helpers**: `min(a, b)`, `max(a, b)`, `round(a)`, `floor(a)`, `ceil(a)`, `abs(a)` (all `float64`).
- `GetPlugin() core.Plugin` — plugin metadata (re-exported by [main.go](./main.go)).

## Examples

Verified in [example_test.go](./lib/example_test.go):

### Fixed-point arithmetic and currency formatting

```go
a, _ := formulalib.ParseDecimal("12.345")
b, _ := formulalib.ParseDecimal("0.005")
sum := a.Add(b)
quot, _ := sum.Div(formulalib.DecimalFromInt(3))
fmt.Println("sum:", sum.String())
fmt.Println("quot:", quot.String())
fmt.Println("fixed2:", quot.FormatFixed(2))
fmt.Println("currency:", quot.FormatCurrency("₹", 2))
// Output:
// sum: 12.35
// quot: 4.116667
// fixed2: 4.12
// currency: ₹ 4.12
```

### Schema parsing, validation, and unit-converting evaluation

```go
schema, _ := formulalib.ParseSchema(`{"length":{"type":"length","accepted_unit":"m"},"rate":{"type":"decimal"}}`)
if err := formulalib.ValidateFormula("ceil(length * rate)", schema); err != nil {
	fmt.Println("error:", err)
	return
}
values, _ := formulalib.ParseValues(`{"length":{"kind":"length","value":"150","unit":"cm"},"rate":{"kind":"decimal","value":200,"unit":"None"}}`)
got, _ := formulalib.EvalFormula("ceil(length * rate)", schema, values)
fmt.Println("display:", formulalib.FormatValuesDisplay(values))
fmt.Println("result:", got.String())
// Output:
// display: length: 150 cm, rate: 200
// result: 300
```

## Key Design Decisions

- **Overflow protection boundary**: `Mul`, `Div`, and `ScanNumeric` use `math/big` intermediates with half-away-from-zero rounding (`divRoundHalfAway`). `Add`, `Sub`, `Sum`, `Neg`, and `DecimalFromInt` perform plain `int64` arithmetic without overflow checks.
- **JSON precision vs flexibility**: `MarshalJSON` emits a quoted decimal string to prevent IEEE 754 drift in JS/JSON consumers; `UnmarshalJSON` accepts quoted strings, bare JSON numbers, and `null`/empty (decoded as `Zero`).
- **Postgres `pgtype.Numeric` semantics**: `NumericValue()` sets `Exp: -6`; `ScanNumeric` maps invalid, `NaN`, or `nil`-`Int` numerics to `Zero` and errors if the scaled value exceeds `int64`.
- **Formula evaluation is `float64` internally**: `EvalFormula` converts inputs with `Float64()`, evaluates via `expr-lang/expr` with `expr.AsFloat64()`, and rounds back to 6 decimal places via `DecimalFromFloat`. `ValidateFormula` only compiles with placeholder `1.0` values and does not execute the expression.
- **Rounding & formatting details**: `FormatFixed` clamps `places` to `[0, 6]` and suppresses negative zero (`-0` / `-0.00`). `FormatCurrency` inserts a single space between `symbol` and the formatted number (e.g. `"₹ 4.12"`).
- **Unit table quirks**: `oz` (`0.028350` kg) and `lb` (`0.453592` kg) are 6-decimal approximations. `unitScales[TypePercent]` accepts `"%"`, `"None"`, and `""`, while `UnitsForType(TypePercent)` lists only `["%"]`.
- **Empty schemas/values**: `ParseSchema`/`ParseValues` treat `""` and `"{}"` as empty maps; `SchemaToJSON`/`ValuesToJSON` return `"{}"` for empty maps and sort keys via `encoding/json.Marshal`.

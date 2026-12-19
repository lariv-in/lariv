# `lariv.finance_common`

`lariv.finance_common` (`v0.0.1`, fingerprint `ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9`) is the shared utility library for the Lariv Finance Suite. It registers **no** lifecycle phases, HTTP routes, migrations, or `core.App` bus keys of its own; sibling plugins import `plugins/finance_common/lib` directly for Indian fiscal-year math, environment-cookie parsing, HTTP `QUERY`/form/timezone helpers, Lucene wrappers, document number templates, JSONB references, sort/pagination helpers, tax totals, journal template evaluation/preview helpers, and the shared Typst PDF template engine.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    subgraph PluginDep["Declared Plugin Dependency"]
        F["lariv.formula<br/>(v0.0.1)"]
    end

    subgraph Lib["lariv.finance_common (library-only plugin)"]
        P["GetPlugin()<br/>no Provide / Register / Run phases"]
        MOD["Helpers:<br/>fiscal_year, environment, http,<br/>number_template, references, sort,<br/>tax_total, journal_template,<br/>journal_preview, pdf_template,<br/>pdf_context, jinja_helpers, typst,<br/>lucene, doc_label, bank_account"]
    end

    subgraph DirectImports["Unregistered Direct Package Imports & Optional Bus Read"]
        FS["filesystem.services.open_node<br/>(optional bus read in vnodeImage)"]
        CO["companies, pgdb, users,<br/>http_server, web_components"]
    end

    F --> P
    P --> MOD
    FS -. "runtime lookup" .-> MOD
    CO -. "Go package imports" .-> MOD
```

Declared plugin dependencies (`GetPlugin().Dependencies`):

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.formula` | `v0.0.1` | `77541b17-aa69-46ac-9b37-58c00ad6857b` |

`Provide`, `Register`, and `Run` slices on `GetPlugin()` are empty.

> **Direct imports & runtime lookups**: Although `GetPlugin().Dependencies` lists only `lariv.formula`, helper files also import `plugins/companies/lib`, `plugins/filesystem/lib`, `plugins/http_server/lib`, `plugins/pgdb/lib`, `plugins/users/lib`, and `plugins/web_components/lib` (plus `pgx/v5`). Several SQL helpers query sibling schemas directly (`bank_accounts.bank_accounts`, `bank_accounts.banks`, `finance_accounts.journals`, `finance_accounts.accounts`, `transacting_party.transacting_parties`, `contacts.contacts`, `companies.companies`, `finance_taxes.taxes`).

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `filesystem.services.open_node` | `filesystem.OpenNodeFunc` | Read (optional, inside `vnodeImage`) | Opens file bytes when a Typst template calls `vnodeImage(id)`. Fails cleanly if absent or `opts.App == nil`. |

`lariv.finance_common` writes **no** keys to `core.App`.

## Surface Area

### Routes, Models, Migrations, Config & Fragments

None. `lariv.finance_common` is purely a shared Go library package (`plugins/finance_common/lib`) plus the dynamic plugin entrypoint ([main.go](./main.go)).

### Accounting, Date & Request Helpers

- **Fiscal year** (`fiscal_year.go`):
  - `MinFiscalStartYear` (`1900`), `MaxFiscalStartYear` (`2200`).
  - `FiscalYear` (`StartYear`, `Code` `"YY-YY"`, `Label` `"FY YYYY-YY"`), `ValidStartYear`, `FiscalYearFromStart`, `FiscalYearForTime`, `FiscalYear.DatetimeRange` (half-open UTC `[Apr 1, next Apr 1)`), `FiscalYearOptionsAround`.
- **Browser environment cookie** (`environment.go`):
  - `Environment` (`Values map[string]any`), `EnvironmentFromRequest` (parses URL-encoded JSON `"environment"` cookie), `Environment.String` (accepts strings and JSON numbers truncated via `int64`), `Environment.ResolveFiscalYear` (missing/invalid defaults to current FY; explicit `""` returns `nil` meaning All Years).
- **HTTP, routes & timezone** (`http.go`):
  - `ParseRequestForm` (`32 MiB` limit for `multipart/form-data`), `RequestValues` (merges `QUERY` body bounded at `1 MiB` with missing URL query keys; uses `PostForm`/`Form` for `POST`/`PUT` and URL query otherwise), `RoutePath` (supports positional args and `("key", "value")` pairs via `httplib.Path`), `ParseDatetime` (returns UTC using `loc` when input has no offset), `FormatDatetimeLocal`, `ParseOptionalDate`, `FormatOptionalDate`.
- **Sorting & pagination** (`sort.go`):
  - `SortHeader`, `ParseSort` (supports `col:dir` or `col dir` against an allowlist), `BuildSortHeader` (toggles `asc` ↔ `desc`, drops `sort`/`page`), `PageHref`, plus re-exports from `web_components/lib`: `PageSizeChoices`, `ParsePageSize`, `ParsePage`, `PageCount`, `PageSizeHref`.
- **Lucene wrappers** (`lucene.go`):
  - Re-exports `SearchError` (type alias), `IsLuceneQuery`, `LuceneIDSubquery`, `LuceneSchemaJSON`, and `ShiftPlaceholders` from `plugins/pgdb/lib`.
- **Document references** (`references.go`):
  - `NormalizeReferences` (trims pairs, drops completely blank pairs, guarantees non-nil slice so JSON encodes `[]`), `ParseReferencesJSON`, `MarshalReferencesJSON`, `FormatReferences` (`"k: v; ..."`).
- **Document numbering** (`number_template.go`):
  - `NumberTemplateData`, `NewNumberTemplateData`, `ValidateNumberTemplate` (`missingkey=error`), `RenderNumberTemplate`. Rewrites legacy placeholders (`{{FISCAL_CODE}}`, `{{FISCAL_YEAR}}`, `{{YYYY}}`, `{{YY}}`, `{{MM}}`, `{{DD}}`, `{{POSTED_SEQ}}`, `{{FISCAL_POSTED_SEQ}}`) and exposes `upper`, `lower`, `trim`, and zero-padding `pad`.
- **Tax totals** (`tax_total.go`):
  - `TaxAmount` (`"withholding"` negated, otherwise positive), `GrandTotalSQLExpr`, `ComputeDocumentGrandTotal`.
- **Journal templates & preview** (`journal_template.go`, `journal_preview.go`):
  - `TemplateLineSpec`, `EvaluatedTemplateLine`, `ParseTemplateLines`, `ValidateTemplateLines`, `EvaluateTemplateLines` (drops zero-amount lines; optionally enforces zero sum), `ValidateLinesBalanced` (non-empty and sums to zero).
  - `JournalLineItem`, `BuildJournalLinesJSON` (resolves journal name and `code name` account labels from `finance_accounts`), `ResolveJournalLinesJSON`, `ParsePostJEInput`.
- **Display lookup helpers** (`bank_account.go`, `doc_label.go`):
  - `FormatBankAccountLabel`, `BankAccountLabel` (queries `bank_accounts.bank_accounts` left-joined with `bank_accounts.banks`).
  - `DocLabel` (queries `COALESCE(NULLIF(number, ''), '#' || id::text)` from a trusted schema-qualified table, falling back to `"#<id>"`).

### Typst PDF Engine & Jinja Compatibility

- **Engine** (`pdf_template.go`):
  - `TypstMarkup` (escapes `\ # [ ] * _ \` $ @ < >`), `TypstString` (escapes `\ " \n \r \t`), `NumToWords`, `NumToWordsAnd`, `NumToWordsRupeesInt`, `TemplateData` (marshals/decodes with `UseNumber` and normalizes whole numbers to `int64`), `MergeExtras` (non-overwriting merge), `PDFAssets` (`Add`, `JSON`), `PDFFuncOptions`, `PDFFuncs`, `RenderTypstTemplate` (rejects Jinja `{% %}`/`{# #}` tags and errors on `<no value>` output).
  - `vnodeImage` reads up to `10 MiB` via `filesystem.services.open_node`; `urlImage` (when `AllowURLImages` is true) fetches `http`/`https` images with a `10s` timeout and `10 MiB` cap (PNG, JPEG, GIF, WebP, or `<svg` sniffed in the first 512 bytes).
- **Formatting** (`typst.go`):
  - `TypstEscape` (combined markup + string-literal escaping including `"` and `\n`), `FormatVariableLines` (sorts JSON keys lexicographically and title-cases snake_case names, keeping `{value, unit}` units), `NumToWordsRupees` (rounds `formula.Decimal` to 2 decimal places).
- **PDF context loaders & sanitizers** (`pdf_context.go`):
  - `PDFDateFormat` (`"02/01/2006"`), `PDFTax`, `PDFPaymentTermLine`, `NewPDFPaymentTermLine`, `PDFPaymentTerm`, `PDFProduct`, `PDFPayment`, `PDFPartyFields`, `CompanyPresentation`, `PaymentTermQuery`, `DBQuerier`.
  - `SanitizePartyEmail` (mutates `Email` for markup and writes `EmailHref` string-escaped), `SanitizeCurrencySymbol`, `ParseJSONObject`, `TypstAddressLines` (joins lines with ` \` and folds `- `/ `+ `/ `/ ` continuations).
  - Loaders: `LoadPartyFields`, `LoadCompanyPresentation`, `LoadHeaderTaxes`, `LoadLineTaxes`, `LoadPaymentTerm`.
- **Jinja detection & helpers** (`jinja_helpers.go`):
  - `RejectJinjaStatements`, `JinjaHintError`, `LooksLikeJinja` (checks `{%`, `{#`, `name(` calls, and bare identifiers not in Go keywords or `PDFFuncs`).
  - `jinjaHelperFuncs` registers `jlist`, `jmklist`, `jappend`, `jlen`, `jin`, `jnone`, `jdefined`, `jadd`, `jsub`, `jmul`, `jconcat`, `jeq`, `jne`, `jlt`, `jgt`, `jle`, `jge`, `jif`, `jslice`, and `format` for converted Rust/minijinja templates.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := fc.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("phases:", len(p.Provide), len(p.Register))
```

Output:

```text
name: lariv.finance_common
version: v0.0.1
fingerprint: ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9
dependencies: 1
phases: 0 0
```

### 2. Computing Indian fiscal years

```go
before := fc.FiscalYearForTime(time.Date(2026, time.March, 31, 23, 59, 0, 0, time.UTC))
after := fc.FiscalYearForTime(time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC))
start, end := after.DatetimeRange()
fmt.Println("mar31:", before.Code, before.Label)
fmt.Println("apr01:", after.Code, after.Label)
fmt.Println("range:", start.Format(time.RFC3339), end.Format(time.RFC3339))
```

Output:

```text
mar31: 25-26 FY 2025-26
apr01: 26-27 FY 2026-27
range: 2026-04-01T00:00:00Z 2027-04-01T00:00:00Z
```

### 3. Reading the `environment` cookie

```go
req := httptest.NewRequest(http.MethodGet, "/", nil)
req.AddCookie(&http.Cookie{
	Name:  "environment",
	Value: `%7B%22other%22%3Atrue%2C%22fy%22%3A%222024%22%2C%22all%22%3A%22%22%7D`,
})
env := fc.EnvironmentFromRequest(req)
fy := env.ResolveFiscalYear("fy")
all := env.ResolveFiscalYear("all")
fmt.Println("fy:", fy.Label, "all:", all)
```

Output:

```text
fy: FY 2024-25 all: <nil>
```

### 4. Rendering legacy and Go `text/template` document numbers

```go
dt := time.Date(2026, time.April, 5, 10, 0, 0, 0, time.UTC)
data := fc.NewNumberTemplateData(42, dt, "INV")
legacy, _ := fc.RenderNumberTemplate("INV/{{FISCAL_CODE}}/{{POSTED_SEQ}}", data)
modern, _ := fc.RenderNumberTemplate(`{{ .Kind }}/{{ .FiscalCode }}/{{ pad 4 .Seq }}`, data)
fmt.Println("legacy:", legacy)
fmt.Println("modern:", modern)
```

Output:

```text
legacy: INV/26-27/42
modern: INV/26-27/0042
```

### 5. Parsing and evaluating balanced journal template lines

```go
schema := formula.VariableSchema{
	"base": {Type: formula.TypeDecimal, AcceptedUnit: "None"},
	"rate": {Type: formula.TypePercent, AcceptedUnit: "%"},
}
lines, _ := fc.ParseTemplateLines(`[{"account_id":1,"formula":"base * rate / 100"},{"account_id":2,"formula":"-base * rate / 100"}]`)
vals := formula.VariableValues{
	"base": {Kind: formula.TypeDecimal, Value: formula.DecimalFromInt(1000), Unit: "None"},
	"rate": {Kind: formula.TypePercent, Value: formula.DecimalFromInt(18), Unit: "%"},
}
eval, err := fc.EvaluateTemplateLines(lines, schema, vals, true)
fmt.Println("err:", err, "lines:", len(eval))
for _, l := range eval {
	fmt.Printf("account=%d amount=%s\n", l.AccountID, l.Amount)
}
```

Output:

```text
err: <nil> lines: 2
account=1 amount=180
account=2 amount=-180
```

### 6. Normalizing and formatting JSONB references

```go
refs, _ := fc.ParseReferencesJSON(`[["PO", " 123 "], ["", ""], ["Docket", "ABC"]]`)
fmt.Println("display:", fc.FormatReferences(refs))
fmt.Println("json:", fc.MarshalReferencesJSON(refs))
```

Output:

```text
display: PO: 123; Docket: ABC
json: [["PO","123"],["Docket","ABC"]]
```

### 7. Computing levied and withholding tax amounts

```go
base := formula.DecimalFromInt(1000)
pct := formula.DecimalFromInt(18)
fmt.Println("levied:", fc.TaxAmount(base, pct, "levied"))
fmt.Println("withholding:", fc.TaxAmount(base, pct, "withholding"))
```

Output:

```text
levied: 180
withholding: -180
```

### 8. Rendering a Typst template with sanitizers and amount-in-words

```go
data, _ := fc.TemplateData(struct {
	ID             int64  `json:"ID"`
	Customer       string `json:"Customer"`
	CurrencySymbol string `json:"CurrencySymbol"`
}{ID: 7, Customer: "a@b.com", CurrencySymbol: "$"})
fc.SanitizeCurrencySymbol(data)
out, err := fc.RenderTypstTemplate(
	"sample",
	`#{{ .ID }} {{ typst .Customer }} {{ .CurrencySymbol }} ({{ num2wordsRupees 105 }})`,
	data,
	fc.PDFFuncs(fc.PDFFuncOptions{}),
)
fmt.Println("err:", err)
fmt.Println("out:", out)
```

Output:

```text
err: <nil>
out: #7 a\@b.com \$ (Rupees One Hundred Five Only)
```

## Key Design Decisions

- **Library-only plugin with zero lifecycle phases**: Exposing helpers directly as Go exports keeps finance plugins type-safe on shared math (`TaxAmount`, `FiscalYear`, `EvaluateTemplateLines`, `RenderTypstTemplate`) without serializing everything through bus function assertions.
- **SemiStrict Typst rendering matching Rust/minijinja**: `TemplateData` normalizes whole `json.Number` values to `int64` so zero IDs evaluate falsy. `RenderTypstTemplate` allows testing undefined keys (`{{ if .Missing }}`) while failing if `<no value>` is printed, and rejects legacy Jinja `{% %}`/`{# #}` tags upfront with a migration hint pointing to `scripts/jinja_to_gotemplate.py`.
- **Distinct escaping functions for Typst contexts**: `TypstMarkup` escapes markup sigils (`\ # [ ] * _ \` $ @ < >`) without touching quotes; `TypstString` escapes only string-literal sequences (`\ " \n \r \t`); `TypstEscape` (legacy combined helper) escapes both.
- **Fault-tolerant `environment` cookie**: `Environment.Values` is `map[string]any` so non-string entries written by unrelated plugins never break JSON decoding. Missing fiscal-year keys default to the current FY; an explicit empty string selects All Years (`nil`).
- **Backwards-compatible document numbering**: `parseNumberTemplate` replaces legacy `{{POSTED_SEQ}}`-style tokens with Go `text/template` fields and compiles with `missingkey=error`, catching typos during validation.
- **Balanced-zero accounting invariants**: `EvaluateTemplateLines` skips zero-amount lines before checking balance, and `ValidateLinesBalanced` rejects empty line slices as well as any non-zero sum.
- **Safe SQL identifier boundary**: `DocLabel`, `GrandTotalSQLExpr`, `ComputeDocumentGrandTotal`, `LoadCompanyPresentation`, `LoadHeaderTaxes`, `LoadLineTaxes`, and `LoadPaymentTerm` interpolate table/column names with string formatting; callers must pass only trusted schema-qualified identifiers.
- **Bounded request & image reads**: `RequestValues` caps RFC 10008 `QUERY` bodies at `1 MiB` (merging missing URL query keys as fallback), and `vnodeImage`/`urlImage` cap embedded PDF assets at `10 MiB` (`urlImage` also enforces a `10s` HTTP timeout and content sniffing).

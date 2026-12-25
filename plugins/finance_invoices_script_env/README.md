# `lariv.finance_invoices_script_env`

`lariv.finance_invoices_script_env` (`v0.0.1`, fingerprint `cfc7c9a7-d3e6-4edc-8754-6e8939e39451`) registers read-only invoice search and detail bindings in `lariv.script_env` and human-in-the-loop (HITL) invoice mutation bindings in `lariv.script_env`.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    FI["lariv.finance_invoices (provide, register)"]
    SE["lariv.script_env (register)"]

    R["Register: lariv.finance_invoices_script_env.register (Install)"]

    FI --> R
    SE --> R
    HT -.->|"plugin dep"| R

    R --> S1["script_env: search_invoices, get_invoice,<br/>get_quotation, get_draft_invoice,<br/>get_posted_invoice, get_cancelled_invoice,<br/>create_quotation, create_draft_invoice"]
    R --> H1["script_env HITL: delete_quotation, delete_draft_invoice,<br/>post_draft_invoice, confirm_reset_posted_invoice_to_draft"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.finance_invoices` (`0c5955d2-1cdc-471b-a94a-8f8c704d72c6`), `lariv.script_env` (`78e58945-58c0-41e5-936b-2f3415654750`).
- **Phase dependencies** (`lariv.finance_invoices_script_env.register`, fingerprint `4b5a5e4a-5a71-4003-b604-1bb8e3ca6825`): `financeinvoiceslib.ProvidePhaseMeta`, `financeinvoiceslib.RegisterPhaseMeta`, `scriptenvlib.RegisterPhaseMeta`.
- There is no `Provide` or `Run` phase.

## Bus Keys

The plugin publishes no bus keys of its own. All keys below are read from `core.App`:

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `script_env.services.register_contextual` | `scriptenv.RegisterContextualFunc` | Register (read) | Registers the 8 invoice script bindings (skipped if absent or nil) |
| `script_env.services.register_hitl` | `scriptenv.RegisterHITLFunc` | Register (read) | Registers the 4 HITL bindings (skipped if absent or nil) |
| `finance_invoices.services.search_invoices` | `financeinvoices.SearchInvoicesFunc` | Call-time read | Lists invoice summaries for a tab/query/limit |
| `finance_invoices.services.get_invoice` | `financeinvoices.GetInvoiceFunc` | Call-time read | Loads full invoice detail by `DetailKind` and ID |
| `finance_invoices.services.create_quotation` | `financeinvoices.CreateQuotationFunc` | Call-time read | Creates a quotation and returns `id` |
| `finance_invoices.services.create_draft` | `financeinvoices.CreateDraftInvoiceFunc` | Call-time read | Creates a draft invoice and returns `id` |
| `finance_invoices.services.delete_quotation` | `financeinvoices.DeleteQuotationFunc` | Call-time read | Deletes a quotation after human approval |
| `finance_invoices.services.delete_draft` | `financeinvoices.DeleteDraftInvoiceFunc` | Call-time read | Deletes a draft invoice after human approval |
| `finance_invoices.services.post_draft` | `financeinvoices.PostDraftInvoiceFunc` | Call-time read | Posts a draft invoice and returns `posted_id` |
| `finance_invoices.services.reset_posted_to_draft` | `financeinvoices.ResetPostedInvoiceFunc` | Call-time read | Resets a posted invoice to draft and returns `draft_id` |

Timestamp formatting also resolves the requesting user's timezone via `usersLib.Location(c.App, c.Context)` (from `lariv.users`).

## Surface Area

### Lua Bindings (`lariv.*` in `script_env`)

All six query bindings are contextual and read-only; `create_quotation` and `create_draft_invoice` are contextual direct invocations (not HITL-gated):

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `lariv.search_invoices` | `search_invoices({ tab?, query?, limit? }) -> { results: [...] }` | Calls `finance_invoices.services.search_invoices` with default `limit = 20`. Non-object/`nil` args or non-positive/non-numeric `limit` keep defaults. `tab` doc: `"quotations" \| "drafts" \| "posted" \| "cancelled"` (default `"drafts"` handled by service). |
| `lariv.get_invoice` | `get_invoice({ kind, id }) -> <detail>` | Accepts `kind` (falling back to `tab` when trimmed `kind` is empty). `parseInvoiceKind` trims/lowercases and accepts `"quotation"`, `"quotations"`, `"draft"`, `"drafts"`, `"posted"`, `"cancelled"`. `status` is `"Not Sent" \| "Sent" \| "Partially Paid" \| "Paid"`; `state` is `"Quotation" \| "Draft" \| "Posted" \| "Partial" \| "Paid" \| "Cancelled"`. |
| `lariv.get_quotation` | `get_quotation({ id }) -> <detail>` | Fixed `financeinvoices.KindQuotation`. |
| `lariv.get_draft_invoice` | `get_draft_invoice({ id }) -> <detail>` | Fixed `financeinvoices.KindDraft`. |
| `lariv.get_posted_invoice` | `get_posted_invoice({ id }) -> <detail>` | Fixed `financeinvoices.KindPosted`. |
| `lariv.get_cancelled_invoice` | `get_cancelled_invoice({ id }) -> <detail>` | Fixed `financeinvoices.KindCancelled`. |
| `lariv.create_quotation` | `create_quotation({ transacting_party_id, lines, datetime?, delivery_date?, number?, status?, references?, payment_reference?, bank_account_id?, remarks?, tax_ids?, payment_term? }) -> { id }` | Validates input, calls `finance_invoices.services.create_quotation`, and returns `{ id }`. `status` is `"Not Sent" \| "Sent" \| "Paid"` (default `"Not Sent"`). `datetime` defaults to current UTC time. |
| `lariv.create_draft_invoice` | `create_draft_invoice({ transacting_party_id, lines, datetime?, delivery_date?, number?, status?, references?, payment_reference?, bank_account_id?, remarks?, tax_ids?, payment_term? }) -> { id }` | Same input shape as `create_quotation`; calls `finance_invoices.services.create_draft` and returns `{ id }`. |

Return shapes:
- **Summary row** (`search_invoices`): `{ id, kind, number, status, transacting_party_id, datetime, delivery_date, due_date, references, payment_reference, bank_account_id, bank_account, remarks, total }`.
- **Detail object** (`get_*`): `{ id, kind, status, state, number, created_at, updated_at, posted_at, cancelled_at, datetime, delivery_date, transacting_party_id, transacting_party, references, payment_reference, bank_account_id, bank_account, remarks, journal_id, journal_entry_id, posted_invoice_id, credit_note_id, cancelled_id, untaxed_total, tax_total, total, open_balance, tax_ids, taxes, lines }`.
  - `status`: workflow status from `finance_invoices.invoice_status` (`"Not Sent"`, `"Sent"`, `"Partially Paid"`, `"Paid"`). Same meaning in both `search_invoices` and `get_*`.
  - `state`: lifecycle/settlement state (`"Quotation"`, `"Draft"`, `"Posted"`, `"Partial"`, `"Paid"`, `"Cancelled"`).
- **Line item**: `{ id, product_id, product_name, product_remarks, hsn_code, variable_types, sales_price_formula, rate, quantity, qty_kind, qty_unit, variable_values, pre_tax_amount, tax_amount, post_tax_amount, remarks, journal_entry_item_id, tax_ids, taxes }`.
- **Tax item**: `{ id, name, percentage, tax_type, amount }`.

### HITL Bindings (`script_env`)

| Binding | Doc / Signature | Behavior |
| --- | --- | --- |
| `delete_quotation` | `delete_quotation({ id }) -> { deleted, id } // requires human approval` | Calls `finance_invoices.services.delete_quotation` and returns `{ deleted: true, id }`. |
| `delete_draft_invoice` | `delete_draft_invoice({ id }) -> { deleted, id } // requires human approval` | Calls `finance_invoices.services.delete_draft` and returns `{ deleted: true, id }`. |
| `post_draft_invoice` | `post_draft_invoice({ id }) -> { posted_id } // requires human approval` | Calls `finance_invoices.services.post_draft` and returns `{ posted_id }`. |
| `confirm_reset_posted_invoice_to_draft` | `confirm_reset_posted_invoice_to_draft({ id }) -> { draft_id } // requires human approval` | Calls `finance_invoices.services.reset_posted_to_draft` and returns `{ draft_id }`. |

### Error Handling

- `Install(nil)` returns `"app is nil"`.
- `get_*` bindings return `"<name> requires an object argument"` when missing/nil/non-map, `"<name> requires a positive id"` when `id` is missing/non-numeric/`<= 0`, and `"<name>: ..."` when `kind` is missing or unrecognized (for `get_invoice`).
- `create_quotation` / `create_draft_invoice` return `"<name> ..."` validation errors for missing/non-object args, non-positive or fractional `transacting_party_id`, invalid `datetime`/`delivery_date`/`status`/`references`/`bank_account_id`/`tax_ids`/`payment_term`, empty `lines`, lines missing both `product_id` and `product_name`, negative `rate`, non-positive `quantity`, or invalid `variable_values`.
- `delete_*` / `post_draft_invoice` / `confirm_reset_posted_invoice_to_draft` HITL bindings return `"<name> requires { id }"` when called with no arguments, `"<name> requires an object argument"` when `args[0]` is not `map[string]any`, and `"<name> requires a positive id"` when `id` is missing/non-numeric/`<= 0`.
- Missing domain services return `"<bus_key> not available"`.

### Exported Go API (`plugins/finance_invoices_script_env/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Setup**: `Install(app *core.App) error`.

## Examples

The snippet below has a verified, runnable counterpart in [lib/example_test.go](./lib/example_test.go).

```go
app := &core.App{}
_ = scriptenv.Install(app)

dt := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
app.SetItem(financeinvoices.SearchInvoicesFunc(func(_ context.Context, tab, query string, limit int) ([]financeinvoices.InvoiceSummary, error) {
	return []financeinvoices.InvoiceSummary{
		{ID: 42, Kind: tab, Number: query, Datetime: dt, Total: formula.DecimalFromInt(1180)},
	}, nil
}), "finance_invoices", "services", "search_invoices")
app.SetItem(financeinvoices.GetInvoiceFunc(func(_ context.Context, kind financeinvoices.DetailKind, id int64) (financeinvoices.InvoiceDetail, error) {
	return financeinvoices.InvoiceDetail{
		ID:          id,
		Kind:        kind,
		Status:      financeinvoices.StatusSent,
		State:       "Posted",
		Number:      "INV-1",
		Datetime:    dt,
		Total:       formula.DecimalFromInt(1180),
		OpenBalance: formula.DecimalFromInt(680),
	}, nil
}), "finance_invoices", "services", "get_invoice")
app.SetItem(financeinvoices.PostDraftInvoiceFunc(func(_ context.Context, id int64) (int64, error) {
	return 100 + id, nil
}), "finance_invoices", "services", "post_draft")

_ = financeinvoicesenv.Install(app)

reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
res, err := scriptenv.Run(
	scriptenv.Ctx{Context: context.Background(), App: app},
	reg,
	`local s = lariv.search_invoices({ tab = "posted", query = "INV-1" })
	 local d = lariv.get_posted_invoice({ id = s.results[1].id })
	 return d.number .. ":" .. d.total .. ":" .. d.open_balance`,
	scriptenv.DefaultLimits,
)
fmt.Println("invoice:", res, "err:", err)

for _, b := range scriptenv.ListHITLBindings(app) {
	if b.Name == "post_draft_invoice" {
		out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(7)}})
		fmt.Println("hitl:", out, "err:", err)
	}
}
```

Output:

```text
invoice: INV-1:1180:680 err: <nil>
hitl: map[posted_id:107] err: <nil>
```

## Key Design Decisions

- **Late service lookup & optional registrars**: Domain services are fetched on each invocation, and missing `script_env` registrars are silently skipped in `Install`.
- **Precision-preserving string decimals**: All monetary, rate, quantity, and tax percentage decimals are converted with `.String()` so Lua floats cannot introduce rounding errors.
- **Lua-friendly normalization**: `references` are passed through `financecommon.NormalizeReferences` (guaranteeing a non-nil slice with trimmed non-blank pairs), and nil `TaxIDs` slices on invoices and lines become `[]int64{}` instead of `nil`.
- **Date vs. timestamp formatting**: `datetime`, `created_at`, `updated_at`, `posted_at`, and `cancelled_at` are formatted as RFC3339 in `usersLib.Location(c.App, c.Context)`; `delivery_date` and `due_date` are formatted as `2006-01-02` without timezone conversion.
- **Flexible `get_invoice` kind lookup**: `get_invoice` accepts either `kind` or `tab` (singular or plural, case-insensitive). The four `get_*` aliases avoid callers having to pass `kind`.
- **Permissive `search_invoices` args & `asInt64` truncation**: Unlike `website_script_env`, `search_invoices` ignores invalid `limit` values and non-object args instead of raising errors. `asInt64` accepts `int64`, `int`, and `float64` (truncating fractional values).
- **Non-destructive `End`**: `RegisterPhase.End` is a no-op.

package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func htmlComponent(content string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, content)
		return err
	})
}

func renderKVRows(rows [][2]string) string {
	var b strings.Builder
	b.WriteString(`<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;">`)
	for _, row := range rows {
		if row[1] == "" {
			continue
		}
		fmt.Fprintf(&b, `<div><span style="opacity:0.7;">%s: </span><span>%s</span></div>`, html.EscapeString(row[0]), html.EscapeString(row[1]))
	}
	b.WriteString(`</div>`)
	return b.String()
}

func formatCreateAccountHITL(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("create_account", args)
	if err != nil {
		return nil, err
	}
	input, err := parseAccountWrite(obj)
	if err != nil {
		return nil, err
	}
	parent := "—"
	if input.ParentID != nil {
		parent = fmt.Sprintf("#%d", *input.ParentID)
	}
	return htmlComponent(
		`<div style="font-weight:600;margin-bottom:0.25rem;">Create account</div>` +
			renderKVRows([][2]string{
				{"Name", input.Name},
				{"Code", fmt.Sprintf("%d", input.Code)},
				{"Balance type", string(input.BalanceType)},
				{"Group account", fmt.Sprintf("%t", input.IsGroup)},
				{"Parent", parent},
			}),
	), nil
}

func formatUpdateAccountHITL(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("update_account", args)
	if err != nil {
		return nil, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return nil, fmt.Errorf("update_account requires a positive id")
	}
	input, err := parseAccountWrite(obj)
	if err != nil {
		return nil, err
	}
	current := ""
	if getFn, ok := a.GetItem[financeaccounts.GetAccountFunc]("finance_accounts", "services", "get_account"); ok && getFn != nil {
		if acct, err := getFn(ctx, id); err == nil {
			current = fmt.Sprintf("%d — %s", acct.Code, acct.Name)
		}
	}
	parent := "—"
	if input.ParentID != nil {
		parent = fmt.Sprintf("#%d", *input.ParentID)
	}
	return htmlComponent(
		fmt.Sprintf(`<div style="font-weight:600;margin-bottom:0.25rem;">Update account #%d</div>`, id) +
			renderKVRows([][2]string{
				{"Current", current},
				{"New name", input.Name},
				{"New code", fmt.Sprintf("%d", input.Code)},
				{"Balance type", string(input.BalanceType)},
				{"Group account", fmt.Sprintf("%t", input.IsGroup)},
				{"Parent", parent},
			}),
	), nil
}

func formatDeleteAccountHITL(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
	id, err := parseIDArg("delete_account", args)
	if err != nil {
		return nil, err
	}
	rows := [][2]string{{"Account ID", fmt.Sprintf("#%d", id)}}
	if getFn, ok := a.GetItem[financeaccounts.GetAccountFunc]("finance_accounts", "services", "get_account"); ok && getFn != nil {
		acct, err := getFn(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = append(rows,
			[2]string{"Account", fmt.Sprintf("%d — %s", acct.Code, acct.Name)},
			[2]string{"Balance type", string(acct.BalanceType)},
			[2]string{"Group account", fmt.Sprintf("%t", acct.IsGroup)},
		)
	}
	return htmlComponent(
		`<div style="font-weight:600;color:var(--lariv-error,#ef4444);margin-bottom:0.25rem;">Delete account</div>` +
			renderKVRows(rows),
	), nil
}

func formatUpdateAccountingPreferencesHITL(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
	var rows [][2]string
	if len(args) > 0 && args[0] != nil {
		obj, err := requireObjectArg("update_accounting_preferences", args)
		if err != nil {
			return nil, err
		}
		if rawCur, exists := obj["default_currency_id"]; exists {
			if rawCur == nil {
				rows = append(rows, [2]string{"Default currency", "clear (null)"})
			} else {
				rows = append(rows, [2]string{"Default currency ID", fmt.Sprintf("%v", rawCur)})
			}
		}
		if rawAddons, exists := obj["addons"]; exists && rawAddons != nil {
			addonsObj, ok := rawAddons.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("addons must be an object mapping addon IDs to field objects")
			}
			keys := make([]string, 0, len(addonsObj))
			for k := range addonsObj {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, k := range keys {
				b, _ := json.Marshal(addonsObj[k])
				rows = append(rows, [2]string{"Addon " + k, string(b)})
			}
		}
	}
	if len(rows) == 0 {
		rows = append(rows, [2]string{"Changes", "none"})
	}
	return htmlComponent(
		`<div style="font-weight:600;margin-bottom:0.25rem;">Update accounting preferences</div>` +
			renderKVRows(rows),
	), nil
}

func formatDeleteJournalEntryHITL(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
	id, err := parseIDArg("confirm_delete_journal_entry", args)
	if err != nil {
		return nil, err
	}
	previewFn, ok := a.GetItem[financeaccounts.PreviewDeleteJournalEntryFunc]("finance_accounts", "services", "preview_delete_journal_entry")
	if !ok || previewFn == nil {
		return htmlComponent(
			fmt.Sprintf(`<div style="font-weight:600;color:var(--lariv-error,#ef4444);margin-bottom:0.25rem;">Delete journal entry #%d</div>`, id) +
				renderKVRows([][2]string{{"Journal entry", fmt.Sprintf("#%d", id)}}),
		), nil
	}
	p, err := previewFn(ctx, id)
	if err != nil {
		return nil, err
	}
	loc := usersLib.Location(a, ctx)
	var b strings.Builder
	fmt.Fprintf(&b, `<div style="display:flex;flex-direction:column;gap:0.375rem;font-size:0.75rem;">`)
	fmt.Fprintf(&b, `<div style="font-weight:600;color:var(--lariv-error,#ef4444);">Delete journal entry #%d</div>`, p.ID)
	if !p.JournalIsMutable {
		b.WriteString(`<div style="padding:0.25rem 0.375rem;border-radius:0.25rem;border:1px solid color-mix(in srgb,var(--lariv-error,#ef4444) 45%,transparent);color:var(--lariv-error,#ef4444);">Journal is immutable — deletion will fail.</div>`)
	}
	srcSummary := p.SourceDocType
	if p.SourceDisplayName != "" {
		srcSummary = p.SourceDisplayName
	}
	if p.SourceLabel != "" {
		srcSummary = fmt.Sprintf("%s — %s (#%d)", srcSummary, p.SourceLabel, p.SourceDocID)
	} else if p.SourceDocID > 0 {
		srcSummary = fmt.Sprintf("%s #%d", srcSummary, p.SourceDocID)
	}
	srcLabel := "Source doc (no delete handler)"
	if p.HasDeleteHandler {
		srcLabel = "Source doc to delete"
	}
	b.WriteString(renderKVRows([][2]string{
		{"Journal", fmt.Sprintf("%s (#%d, mutable: %t)", p.JournalName, p.JournalID, p.JournalIsMutable)},
		{"Date", p.Datetime.In(loc).Format(time.RFC3339)},
		{srcLabel, srcSummary},
		{"Source doc record (will be deleted)", fmt.Sprintf("source_docs #%d", p.SourceDocRecordID)},
	}))
	if len(p.Lines) > 0 {
		b.WriteString(`<div style="font-weight:600;margin-top:0.125rem;">Lines to delete</div>`)
		b.WriteString(`<table style="width:100%;border-collapse:collapse;font-size:0.75rem;"><thead><tr style="border-bottom:1px solid var(--lariv-base-300,#e5e7eb);text-align:left;"><th style="padding:0.2rem 0.3rem;">Account</th><th style="padding:0.2rem 0.3rem;text-align:right;">Amount</th></tr></thead><tbody>`)
		for _, ln := range p.Lines {
			fmt.Fprintf(&b,
				`<tr style="border-bottom:1px solid color-mix(in srgb,var(--lariv-base-300,#e5e7eb) 50%%,transparent);"><td style="padding:0.2rem 0.3rem;">%d — %s</td><td style="padding:0.2rem 0.3rem;text-align:right;font-family:monospace;">%s</td></tr>`,
				ln.AccountCode, html.EscapeString(ln.AccountName), html.EscapeString(ln.Amount.String()),
			)
		}
		b.WriteString(`</tbody></table>`)
	}
	b.WriteString(`<div style="font-weight:600;margin-top:0.125rem;">Dependent items to delete</div>`)
	if len(p.DependentDocs) > 0 {
		b.WriteString(`<ul style="margin:0;padding-left:1.1rem;">`)
		for _, d := range p.DependentDocs {
			if d.Href != "" {
				fmt.Fprintf(&b, `<li>%s: <a href="%s" style="color:var(--lariv-primary,#422ad5);text-decoration:underline;">%s</a></li>`, html.EscapeString(d.Label), html.EscapeString(d.Href), html.EscapeString(d.Value))
			} else {
				fmt.Fprintf(&b, `<li>%s: %s</li>`, html.EscapeString(d.Label), html.EscapeString(d.Value))
			}
		}
		b.WriteString(`</ul>`)
	} else {
		b.WriteString(`<div style="opacity:0.7;">None</div>`)
	}
	b.WriteString(`</div>`)
	return htmlComponent(b.String()), nil
}

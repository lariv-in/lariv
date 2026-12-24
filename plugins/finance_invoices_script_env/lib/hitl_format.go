package lib

import (
	"context"
	"fmt"
	"html"
	"io"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func invoiceHITLFormatter(name, title, color string, kind financeinvoices.DetailKind) func(context.Context, *core.App, []any) (templ.Component, error) {
	return func(ctx context.Context, a *core.App, args []any) (templ.Component, error) {
		id, err := requirePositiveID(name, args)
		if err != nil {
			return nil, err
		}
		rows := [][2]string{{"ID", fmt.Sprintf("#%d", id)}}
		if fn, ok := a.GetItem[financeinvoices.GetInvoiceFunc]("finance_invoices", "services", "get_invoice"); ok && fn != nil {
			detail, err := fn(ctx, kind, id)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(a, ctx)
			rows = append(rows,
				[2]string{"Number", detail.Number},
				[2]string{"Party", detail.TransactingParty},
				[2]string{"Date", detail.Datetime.In(loc).Format(time.RFC3339)},
				[2]string{"Status", detail.Status},
				[2]string{"Total", detail.Total.String()},
			)
		}
		var b strings.Builder
		fmt.Fprintf(&b, `<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;"><div style="font-weight:600;color:%s;">%s #%d</div>`, color, html.EscapeString(title), id)
		for _, r := range rows {
			if r[1] == "" {
				continue
			}
			fmt.Fprintf(&b, `<div><span style="opacity:0.7;">%s: </span><span>%s</span></div>`, html.EscapeString(r[0]), html.EscapeString(r[1]))
		}
		b.WriteString(`</div>`)
		content := b.String()
		return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, content)
			return err
		}), nil
	}
}

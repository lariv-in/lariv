package lib

import (
	"context"
	"fmt"
	"html"
	"io"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	crm "github.com/lariv-in/lariv/plugins/crm/lib"
)

func renderCRMDeleteCard(title string, id int64, warning string, rows [][2]string) templ.Component {
	var b strings.Builder
	fmt.Fprintf(&b, `<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;"><div style="font-weight:600;color:var(--lariv-error,#ef4444);">%s #%d</div>`, html.EscapeString(title), id)
	if warning != "" {
		fmt.Fprintf(&b, `<div style="opacity:0.85;">%s</div>`, html.EscapeString(warning))
	}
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
	})
}

func formatDeleteLeadHITL(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
	id, err := parseIDArg("delete_lead", "lead", args)
	if err != nil {
		return nil, err
	}
	rows := [][2]string{{"Lead ID", fmt.Sprintf("#%d", id)}}
	if fn, ok := app.GetItem[crm.GetLeadFunc]("crm", "services", "get_lead"); ok && fn != nil {
		rec, err := fn(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = append(rows,
			[2]string{"Name", rec.DisplayName},
			[2]string{"Status", rec.Status},
		)
		if rec.Source != nil {
			rows = append(rows, [2]string{"Source", *rec.Source})
		}
	}
	return renderCRMDeleteCard("Delete lead", id, "Converted and failed leads cannot be deleted.", rows), nil
}

func formatDeleteLeadUpdateHITL(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
	id, err := parseIDArg("delete_lead_update", "lead update", args)
	if err != nil {
		return nil, err
	}
	rows := [][2]string{{"Lead update ID", fmt.Sprintf("#%d", id)}}
	if fn, ok := app.GetItem[crm.GetLeadUpdateFunc]("crm", "services", "get_lead_update"); ok && fn != nil {
		u, err := fn(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = append(rows,
			[2]string{"Lead ID", fmt.Sprintf("#%d", u.LeadID)},
			[2]string{"Description", u.Description},
		)
	}
	return renderCRMDeleteCard("Delete lead update", id, "", rows), nil
}

func formatDeleteLeadTagHITL(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
	id, err := parseIDArg("delete_lead_tag", "lead tag", args)
	if err != nil {
		return nil, err
	}
	rows := [][2]string{{"Tag ID", fmt.Sprintf("#%d", id)}}
	if fn, ok := app.GetItem[crm.GetLeadTagFunc]("crm", "services", "get_lead_tag"); ok && fn != nil {
		tag, err := fn(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = append(rows,
			[2]string{"Name", tag.Name},
			[2]string{"Color", tag.Color},
		)
	}
	return renderCRMDeleteCard("Delete lead tag", id, "Removes this tag from all leads.", rows), nil
}

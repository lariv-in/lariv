package lib

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
)

func formatDeleteCompanyHITL(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("delete_company", args)
	if err != nil {
		return nil, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return nil, errors.New("delete_company requires a positive company id")
	}
	rows := [][2]string{{"Company ID", fmt.Sprintf("#%d", id)}}
	if getFn, ok := app.GetItem[companies.GetCompanyFunc]("companies", "services", "get_company"); ok && getFn != nil {
		c, err := getFn(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = append(rows, [2]string{"Name", c.Name})
		if c.State != nil {
			rows = append(rows, [2]string{"State", *c.State})
		}
		if c.GSTIN != nil {
			rows = append(rows, [2]string{"GSTIN", *c.GSTIN})
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;"><div style="font-weight:600;color:var(--lariv-error,#ef4444);">Delete company #%d</div>`, id)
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

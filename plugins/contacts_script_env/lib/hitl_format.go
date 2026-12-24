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
	contacts "github.com/lariv-in/lariv/plugins/contacts/lib"
)

func formatDeleteContactHITL(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("delete_contact", args)
	if err != nil {
		return nil, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return nil, errors.New("delete_contact requires a positive contact id")
	}
	rows := [][2]string{{"Contact ID", fmt.Sprintf("#%d", id)}}
	if getFn, ok := app.GetItem[contacts.GetContactFunc]("contacts", "services", "get_contact"); ok && getFn != nil {
		c, err := getFn(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = append(rows, [2]string{"Name", c.Name})
		if c.Email != nil {
			rows = append(rows, [2]string{"Email", *c.Email})
		}
		if c.Phone != nil {
			rows = append(rows, [2]string{"Phone", c.Phone.String()})
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;"><div style="font-weight:600;color:var(--lariv-error,#ef4444);">Delete contact #%d</div>`, id)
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

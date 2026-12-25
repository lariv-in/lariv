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
	addresses "github.com/lariv-in/lariv/plugins/addresses/lib"
)

func formatDeleteAddressHITL(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("delete_address", args)
	if err != nil {
		return nil, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return nil, errors.New("delete_address requires a positive address id")
	}
	rows := [][2]string{{"Address ID", fmt.Sprintf("#%d", id)}}
	if getFn, ok := app.GetItem[addresses.GetAddressFunc]("addresses", "services", "get_address"); ok && getFn != nil {
		a, err := getFn(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = append(rows,
			[2]string{"Label", a.Label},
			[2]string{"Line 1", a.Line1},
			[2]string{"City", a.City},
			[2]string{"Pin code", a.PinCode},
			[2]string{"State", a.StateName},
		)
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;"><div style="font-weight:600;color:var(--lariv-error,#ef4444);">Delete address #%d</div>`, id)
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

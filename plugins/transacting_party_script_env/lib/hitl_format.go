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
	party "github.com/lariv-in/lariv/plugins/transacting_party/lib"
)

func formatDeleteTransactingPartyHITL(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("delete_transacting_party", args)
	if err != nil {
		return nil, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return nil, errors.New("delete_transacting_party requires a positive transacting party id")
	}
	rows := [][2]string{{"Party ID", fmt.Sprintf("#%d", id)}}
	if getFn, ok := app.GetItem[party.GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party"); ok && getFn != nil {
		rec, err := getFn(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = append(rows,
			[2]string{"Name", rec.Name},
			[2]string{"Kind", rec.Kind},
		)
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;"><div style="font-weight:600;color:var(--lariv-error,#ef4444);">Delete transacting party #%d</div>`, id)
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

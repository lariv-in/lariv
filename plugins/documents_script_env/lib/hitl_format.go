package lib

import (
	"context"
	"fmt"
	"html"
	"io"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	documents "github.com/lariv-in/lariv/plugins/documents/lib"
)

func renderDocDeleteCard(title string, id int64, warning string, rows [][2]string) templ.Component {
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

func formatDeleteDocumentHITL(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
	id, err := parseIDArg("delete_document", "document", args)
	if err != nil {
		return nil, err
	}
	rows := [][2]string{{"Document ID", fmt.Sprintf("#%d", id)}}
	if fn, ok := app.GetItem[documents.GetDocumentFunc]("documents", "services", "get_document"); ok && fn != nil {
		d, err := fn(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = append(rows,
			[2]string{"Number", d.DocumentNumber},
			[2]string{"Name", d.Name},
			[2]string{"Revision", d.RevisionNumber},
		)
	}
	return renderDocDeleteCard("Delete document", id, "", rows), nil
}

func formatDeleteDocumentTagHITL(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
	id, err := parseIDArg("delete_document_tag", "document tag", args)
	if err != nil {
		return nil, err
	}
	rows := [][2]string{{"Tag ID", fmt.Sprintf("#%d", id)}}
	if fn, ok := app.GetItem[documents.GetDocumentTagFunc]("documents", "services", "get_document_tag"); ok && fn != nil {
		tag, err := fn(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = append(rows,
			[2]string{"Name", tag.Name},
			[2]string{"Color", fmt.Sprintf("#%06x", tag.Color)},
		)
	}
	return renderDocDeleteCard("Delete document tag", id, "Removes this tag from all documents.", rows), nil
}

func formatDeleteDocumentTemplateHITL(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
	id, err := parseIDArg("delete_document_template", "document template", args)
	if err != nil {
		return nil, err
	}
	rows := [][2]string{{"Template ID", fmt.Sprintf("#%d", id)}}
	if fn, ok := app.GetItem[documents.GetDocumentTemplateFunc]("documents", "services", "get_document_template"); ok && fn != nil {
		tpl, err := fn(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = append(rows,
			[2]string{"Name", tpl.Name},
			[2]string{"Number format", tpl.DocumentNumberFormat},
		)
	}
	return renderDocDeleteCard("Delete document template", id, "", rows), nil
}

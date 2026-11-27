package lib

import (
	"bytes"
	"context"
	"io"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
)

// Slot writes the optional loader placeholder comment that Document replaces when
// placed inside <head>.
func Slot() templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		_, err := io.WriteString(w, slotMarker)
		return err
	})
}

// Document renders inner, scans the HTML for custom elements, and injects
// routes and module script tags for each used component into <head> (at Slot
// if placed inside <head>, otherwise before </head>, or at the top when there
// is no <head>).
func Document(app *core.App, reg Registry, inner templ.Component) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		var buf bytes.Buffer
		if err := inner.Render(ctx, &buf); err != nil {
			return err
		}
		out, err := fillSlot(app, ctx, buf.Bytes(), reg, templ.GetNonce(ctx))
		if err != nil {
			return err
		}
		_, err = w.Write(out)
		return err
	})
}

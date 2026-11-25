package lib

import (
	"bytes"
	"context"
	"io"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
)

// Slot writes the loader placeholder comment that Document fills.
func Slot() templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		_, err := io.WriteString(w, slotMarker)
		return err
	})
}

// Document renders inner, scans the HTML for custom elements, and replaces the
// Slot marker with module script tags for each used component.
func Document(app *core.App, reg Registry, inner templ.Component) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		var buf bytes.Buffer
		if err := inner.Render(ctx, &buf); err != nil {
			return err
		}
		out, err := fillSlot(app, buf.Bytes(), reg, templ.GetNonce(ctx))
		if err != nil {
			return err
		}
		_, err = w.Write(out)
		return err
	})
}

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
	websitelib "github.com/lariv-in/lariv/plugins/website/lib"
)

func formatDeleteWebsiteRouteHITL(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
	obj, err := requireObjectArg("delete_website_route", args)
	if err != nil {
		return nil, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return nil, errors.New("delete_website_route requires a positive route id")
	}
	rows := [][2]string{{"Route ID", fmt.Sprintf("#%d", id)}}
	if getFn, ok := app.GetItem[websitelib.GetRouteFunc]("website", "services", "get_route"); ok && getFn != nil {
		route, err := getFn(ctx, id)
		if err != nil {
			return nil, err
		}
		rows = append(rows,
			[2]string{"Path", route.Path},
			[2]string{"Page ID", fmt.Sprintf("#%d", route.PageID)},
			[2]string{"Active", fmt.Sprintf("%t", route.IsActive)},
		)
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div style="display:flex;flex-direction:column;gap:0.25rem;font-size:0.75rem;"><div style="font-weight:600;color:var(--lariv-error,#ef4444);">Delete website route #%d</div><div style="opacity:0.85;">Removes the URL mapping without deleting the page VNode.</div>`, id)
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

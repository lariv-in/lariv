package lib

import (
	"context"
	"fmt"
	"io"
	"sort"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// TopbarButtonsKey is the top-level bus key of the topbar button collection. The provide phase seeds
// it empty with SeedTopbarButtons. Plugins add buttons in their Register phase with AddTopbarButton.
// It sits outside the "web_components" subtree, which the provide phase clears when it ends.
const TopbarButtonsKey = "topbar_buttons"

// TopbarButton is one control in the page topbar. Fragment is the name of an HTML fragment handler
// registered with httplib.Register. The handler's Render returns the button for the current request,
// or nil to hide it, such as when the viewer is logged out.
type TopbarButton struct {
	Key      string
	Order    uint16
	Fragment string
}

// SeedTopbarButtons creates the empty topbar button collection. Call it from the provide phase.
func SeedTopbarButtons(app *core.App) {
	app.SetItem(&map[string]TopbarButton{}, TopbarButtonsKey)
}

// AddTopbarButton registers b in the topbar collection. Key must be unique and Fragment must name a
// registered HTML fragment handler.
func AddTopbarButton(app *core.App, b TopbarButton) error {
	if b.Key == "" {
		return fmt.Errorf("topbar button key must not be empty")
	}
	if b.Fragment == "" {
		return fmt.Errorf("topbar button %q has no fragment", b.Key)
	}
	coll, ok := app.GetItem[*map[string]TopbarButton](TopbarButtonsKey)
	if !ok {
		return fmt.Errorf("topbar buttons not seeded; SeedTopbarButtons must run in the provide phase")
	}
	if _, exists := (*coll)[b.Key]; exists {
		return fmt.Errorf("topbar button %q is already registered", b.Key)
	}
	(*coll)[b.Key] = b
	return nil
}

// TopbarButtons is the templ component that layouts place in their topbar slot.
func TopbarButtons(app *core.App) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		return RenderTopbarButtons(app, ctx, w)
	})
}

// RenderTopbarButtons writes every registered topbar button in Order, then Key. Each button renders
// its fragment for the current request. A fragment that returns nil writes nothing.
func RenderTopbarButtons(app *core.App, ctx context.Context, w io.Writer) error {
	frags, err := httplib.FromApp(app)
	if err != nil {
		return err
	}
	for _, b := range sortedTopbarButtons(app) {
		frag, ok := frags[b.Fragment]
		if !ok || frag == nil {
			return fmt.Errorf("topbar button %q: html fragment %q is not registered", b.Key, b.Fragment)
		}
		c := frag.Render(app, ctx)
		if c == nil {
			continue
		}
		if err := c.Render(ctx, w); err != nil {
			return err
		}
	}
	return nil
}

func sortedTopbarButtons(app *core.App) []TopbarButton {
	coll, ok := app.GetItem[*map[string]TopbarButton](TopbarButtonsKey)
	if !ok || coll == nil {
		return nil
	}
	out := make([]TopbarButton, 0, len(*coll))
	for _, b := range *coll {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].Key < out[j].Key
	})
	return out
}

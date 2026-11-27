package lib

import (
	"bytes"
	"context"
	"fmt"
	"sort"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// HeadNodesKey is the top-level bus key of the full-page <head> node collection.
// The provide phase seeds it empty with SeedHeadNodes. Plugins add head nodes in their
// Register phase with AddHeadNode. It sits outside the "web_components" subtree, which
// the provide phase clears when it ends.
const HeadNodesKey = "head_nodes"

// HeadNode is one contributor to full HTML document <head> sections. Fragment is the name
// of an HTML fragment handler registered with httplib.Register. The handler's Render returns
// the head markup for the current request, or nil to omit it.
type HeadNode struct {
	Key      string
	Order    uint16
	Fragment string
}

// SeedHeadNodes creates the empty head node collection. Call it from the provide phase.
func SeedHeadNodes(app *core.App) {
	app.SetItem(&map[string]HeadNode{}, HeadNodesKey)
}

// AddHeadNode registers n in the head node collection. Key must be unique and Fragment must
// name a registered HTML fragment handler.
func AddHeadNode(app *core.App, n HeadNode) error {
	if n.Key == "" {
		return fmt.Errorf("head node key must not be empty")
	}
	if n.Fragment == "" {
		return fmt.Errorf("head node %q has no fragment", n.Key)
	}
	coll, ok := app.GetItem[*map[string]HeadNode](HeadNodesKey)
	if !ok {
		return fmt.Errorf("head nodes not seeded; SeedHeadNodes must run in the provide phase")
	}
	if _, exists := (*coll)[n.Key]; exists {
		return fmt.Errorf("head node %q is already registered", n.Key)
	}
	(*coll)[n.Key] = n
	return nil
}

// RenderHeadNodes renders every registered head node in Order, then Key order.
// It returns empty string if no head nodes are seeded or registered.
func RenderHeadNodes(app *core.App, ctx context.Context) (string, error) {
	nodes := sortedHeadNodes(app)
	if len(nodes) == 0 {
		return "", nil
	}
	frags, err := httplib.FromApp(app)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	for _, n := range nodes {
		frag, ok := frags[n.Fragment]
		if !ok || frag == nil {
			return "", fmt.Errorf("head node %q: html fragment %q is not registered", n.Key, n.Fragment)
		}
		c := frag.Render(app, ctx)
		if c == nil {
			continue
		}
		if err := c.Render(ctx, &buf); err != nil {
			return "", err
		}
	}
	return buf.String(), nil
}

func sortedHeadNodes(app *core.App) []HeadNode {
	if app == nil {
		return nil
	}
	coll, ok := app.GetItem[*map[string]HeadNode](HeadNodesKey)
	if !ok || coll == nil {
		return nil
	}
	out := make([]HeadNode, 0, len(*coll))
	for _, n := range *coll {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].Key < out[j].Key
	})
	return out
}

package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const filesystemCrumb = "Filesystem"

// routePath resolves a registered filesystem route by name. The route must have no placeholders.
func routePath(app *core.App, name string) (string, error) {
	return httplib.Path(app, routeOwner, name)
}

// routePathFor resolves a registered filesystem route by name and fills its {placeholder} with id.
// Routes are looked up by name, so no URL is hardcoded in a template or a crumb.
func routePathFor(app *core.App, name string, id int64) (string, error) {
	return httplib.Path(app, routeOwner, name, itoa64(id))
}

// routePathValue resolves a registered filesystem route by name and fills its {placeholder} with value.
func routePathValue(app *core.App, name, value string) (string, error) {
	return httplib.Path(app, routeOwner, name, value)
}

// rootCrumb is the link back to the root listing.
func rootCrumb(app *core.App) fragments.Crumb {
	href, _ := routePath(app, nameRoot)
	return fragments.Crumb{Label: filesystemCrumb, Href: href}
}

// folderHref links to a folder's detail page, which shows its fields and its contents.
func folderHref(app *core.App, n Node) (string, error) {
	return routePathFor(app, nameNode, n.ID)
}

// nodeHref links to a node's detail page.
func nodeHref(app *core.App, n Node) (string, error) {
	return routePathFor(app, nameNode, n.ID)
}

// collapsedCrumbs turns nodes into crumbs. A run of nodes the viewer cannot read becomes one
// unlinked "..." crumb, so no hidden name reaches the page.
func collapsedCrumbs(nodes []Node, actor usersLib.Actor, hrefOf func(Node) (string, error)) ([]fragments.Crumb, error) {
	var out []fragments.Crumb
	hidden := false
	for _, n := range nodes {
		if AuthorizeView(n, actor) != nil {
			if !hidden {
				out = append(out, fragments.Crumb{Label: "..."})
				hidden = true
			}
			continue
		}
		hidden = false
		href, err := hrefOf(n)
		if err != nil {
			return nil, err
		}
		out = append(out, fragments.Crumb{Label: n.Name(), Href: href})
	}
	return out, nil
}

// folderTrail is the trail for a listing. chain is the ancestors of the folder, root first,
// including the folder itself. An empty chain is the root listing.
func folderTrail(app *core.App, chain []Node, actor usersLib.Actor) ([]fragments.Crumb, error) {
	crumbs := []fragments.Crumb{rootCrumb(app)}
	rest, err := collapsedCrumbs(chain, actor, func(n Node) (string, error) {
		return folderHref(app, n)
	})
	if err != nil {
		return nil, err
	}
	return append(crumbs, rest...), nil
}

// nodeTrail is the trail for a node's page. chain is the ancestors of the node, root first,
// ending with the node itself. tail adds crumbs such as an action label after the node.
func nodeTrail(app *core.App, chain []Node, actor usersLib.Actor, tail ...fragments.Crumb) ([]fragments.Crumb, error) {
	if len(chain) == 0 {
		return nil, errors.New("node trail needs the node itself")
	}
	self := chain[len(chain)-1]
	crumbs := []fragments.Crumb{rootCrumb(app)}
	ancestors, err := collapsedCrumbs(chain[:len(chain)-1], actor, func(n Node) (string, error) {
		return folderHref(app, n)
	})
	if err != nil {
		return nil, err
	}
	crumbs = append(crumbs, ancestors...)
	href, err := nodeHref(app, self)
	if err != nil {
		return nil, err
	}
	crumbs = append(crumbs, fragments.Crumb{Label: self.Name(), Href: href})
	return append(crumbs, tail...), nil
}

package lib

import (
	"context"
	"log"
	"net/http"
	"strconv"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	"github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func installFragments(app *core.App) error {
	if err := httplib.Register(app, fragments.FragDocument, httplib.HTMLFragFunc(renderDocument)); err != nil {
		return err
	}
	if err := httplib.Register(app, fragments.FragNav, httplib.HTMLFragFunc(renderNav)); err != nil {
		return err
	}
	return httplib.Register(app, fragments.FragBody, httplib.HTMLFragFunc(renderBody))
}

func renderDocument(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Shell(app, ctx, fragments.PageFrom(ctx)))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Nav(fragments.PageFrom(ctx)))
}

func renderBody(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Body(fragments.PageFrom(ctx)))
}

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	w.Header().Set("Cache-Control", "no-store")
	isPartial := httplib.IsPartial(r)
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if isPartial {
		name = fragments.FragBody
	}
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	httplib.HTMLFragHandler(name).ServeHTTP(w, r.WithContext(ctx))
}

func transactingPartySidebar(app *core.App, partyID int64, activeKey string) templ.Component {
	var sections []fragments.SidebarSection
	if partyID > 0 {
		idStr := strconv.FormatInt(partyID, 10)
		cSec := fragments.SidebarSection{
			Title: "Transacting party",
			Items: []fragments.SidebarItem{
				{Title: "Detail", Href: routePath(app, nameDetail, "id", idStr), Active: activeKey == "detail"},
				{Title: "Journal", Href: routePath(app, nameJournal, "id", idStr), Active: activeKey == "journal"},
			},
		}
		for _, link := range collectTransactingPartySidebarLinks(app) {
			if link.Href != nil {
				cSec.Items = append(cSec.Items, fragments.SidebarItem{
					Title:  link.Title,
					Href:   link.Href(app, partyID),
					Active: activeKey == link.Key,
				})
			}
		}
		sections = append(sections, cSec)
	}
	accSec := fragments.SidebarSection{Title: "Accounting"}
	for _, it := range collectAccountingSidebar(app) {
		if resolved, ok := resolveAccountingSidebarItem(app, it, "transacting_parties"); ok {
			accSec.Items = append(accSec.Items, resolved)
		}
	}
	sections = append(sections, accSec)
	return fragments.Sidebar(fragments.SidebarView{Sections: sections})
}

func resolveAccountingSidebarItem(app *core.App, it financeaccounts.SidebarItem, activeKey string) (fragments.SidebarItem, bool) {
	if len(it.Children) > 0 {
		out := fragments.SidebarItem{Title: it.Label}
		for _, ch := range it.Children {
			resolved, ok := resolveAccountingSidebarItem(app, ch, activeKey)
			if !ok {
				continue
			}
			if resolved.Active {
				out.Open = true
			}
			out.Children = append(out.Children, resolved)
		}
		if len(out.Children) == 0 {
			return fragments.SidebarItem{}, false
		}
		return out, true
	}
	href, err := httplib.PathForKey(app, it.RouteKey)
	if err != nil || href == "" {
		return fragments.SidebarItem{}, false
	}
	return fragments.SidebarItem{
		Title:  it.Label,
		Href:   href,
		Active: it.Key == activeKey,
	}, true
}

func internalError(w http.ResponseWriter, action string, err error) {
	log.Printf("finance_transacting_parties: %s: %v", action, err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

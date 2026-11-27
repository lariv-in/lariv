package lib

import (
	"context"
	"log"
	"net/http"
	"strconv"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_customers/lib/fragments"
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

func wantsDocument(r *http.Request) bool {
	if r.Method == httplib.MethodQuery {
		return false
	}
	dest := r.Header.Get("Sec-Fetch-Dest")
	return dest == "" || dest == "document"
}

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if httplib.IsPartial(r) || !wantsDocument(r) {
		name = fragments.FragBody
	}
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	httplib.HTMLFragHandler(name).ServeHTTP(w, r.WithContext(ctx))
}

func customerSidebar(app *core.App, customerID int64, activeKey string) templ.Component {
	var sections []fragments.SidebarSection
	if customerID > 0 {
		idStr := strconv.FormatInt(customerID, 10)
		cSec := fragments.SidebarSection{
			Title: "Customer",
			Items: []fragments.SidebarItem{
				{Title: "Detail", Href: routePath(app, nameDetail, "id", idStr), Active: activeKey == "detail"},
				{Title: "Journal", Href: routePath(app, nameJournal, "id", idStr), Active: activeKey == "journal"},
			},
		}
		for _, link := range collectCustomerSidebarLinks(app) {
			if link.Href != nil {
				cSec.Items = append(cSec.Items, fragments.SidebarItem{
					Title:  link.Title,
					Href:   link.Href(app, customerID),
					Active: activeKey == link.Key,
				})
			}
		}
		sections = append(sections, cSec)
	}
	accSec := fragments.SidebarSection{Title: "Accounting"}
	for _, it := range collectAccountingSidebar(app) {
		href, err := httplib.PathForKey(app, it.RouteKey)
		if err != nil || href == "" {
			continue
		}
		accSec.Items = append(accSec.Items, fragments.SidebarItem{
			Title:  it.Label,
			Href:   href,
			Active: it.Key == "customers",
		})
	}
	sections = append(sections, accSec)
	return fragments.Sidebar(fragments.SidebarView{Sections: sections})
}

func internalError(w http.ResponseWriter, action string, err error) {
	log.Printf("finance_customers: %s: %v", action, err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

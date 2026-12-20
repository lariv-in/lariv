package lib

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	"github.com/lariv-in/lariv/plugins/finance_invoices/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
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
	return fragments.Shell(app, ctx, fragments.PageFrom(ctx))
}

func renderNav(_ *core.App, ctx context.Context) templ.Component {
	return fragments.Nav(fragments.PageFrom(ctx))
}

func renderBody(_ *core.App, ctx context.Context) templ.Component {
	return fragments.Body(fragments.PageFrom(ctx))
}

// renderPage selects FragNav, FragBody, or FragDocument and enables modal
// wrapping only for GET partial requests.
func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	w.Header().Set("Cache-Control", "no-store")
	isPartial := httplib.IsPartial(r)
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if isPartial {
		name = fragments.FragBody
	}
	page.Modal = page.Modal && r.Method == http.MethodGet && isPartial
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	httplib.HTMLFragHandler(name).ServeHTTP(w, r.WithContext(ctx))
}

// renderFormError renders the form directly with HTTP 422 and Modal disabled
// so failed modal submissions re-render inline inside lariv-form instead of
// nesting a second modal.
func renderFormError(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	page.Modal = false
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	var doc templ.Component
	if httplib.IsPartial(r) {
		doc = renderBody(app, ctx)
	} else {
		doc = renderDocument(app, ctx)
	}
	var buf bytes.Buffer
	if err := doc.Render(ctx, &buf); err != nil {
		log.Printf("finance_invoices: render error fragment: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_, _ = w.Write(buf.Bytes())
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

func invoiceSidebar(app *core.App, kind DetailKind, id int64) templ.Component {
	return invoiceRecordSidebar(app, kind, id, "", "detail")
}

func invoiceSidebarNumbered(app *core.App, kind DetailKind, id int64, number string) templ.Component {
	return invoiceRecordSidebar(app, kind, id, number, "detail")
}

func invoiceSidebarPayments(app *core.App, id int64, number string) templ.Component {
	return invoiceRecordSidebar(app, KindPosted, id, number, "payments")
}

func invoiceRecordSidebar(app *core.App, kind DetailKind, id int64, number, activeKey string) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		var sections []fragments.SidebarSection
		if id > 0 {
			sections = append(sections, invoiceDocumentSection(app, kind, id, number, activeKey))
		}
		sections = append(sections, accountingSection(app, ctx, kind))
		return fragments.Sidebar(fragments.SidebarView{Sections: sections}).Render(ctx, w)
	})
}

func invoiceDocumentSection(app *core.App, kind DetailKind, id int64, number, activeKey string) fragments.SidebarSection {
	_, menuTitle, detailTitle, detailRoute, _ := logChromeMeta(kind, id, number)
	detailHref := routePath(app, detailRoute, "id", strconv.FormatInt(id, 10))
	sec := fragments.SidebarSection{Title: menuTitle}
	if detailHref != "" {
		sec.Items = append(sec.Items, fragments.SidebarItem{
			Title:  detailTitle,
			Href:   detailHref,
			Active: activeKey == "detail",
		})
	}
	if kind == KindPosted {
		if payHref := routePath(app, namePostedPayments, "id", strconv.FormatInt(id, 10)); payHref != "" {
			sec.Items = append(sec.Items, fragments.SidebarItem{
				Title:  "Payments",
				Href:   payHref,
				Active: activeKey == "payments",
			})
		}
	}
	for _, it := range collectDetailMenuItems(app) {
		if it.Href == nil {
			continue
		}
		sec.Items = append(sec.Items, fragments.SidebarItem{
			Title:  it.Title,
			Href:   it.Href(app, kind, id),
			Active: it.Key == activeKey,
		})
	}
	return sec
}

// LogChrome is the left sidebar and breadcrumb targets for one invoice's audit log.
type LogChrome struct {
	Sidebar    templ.Component
	ListHref   string
	DetailHref string
	CrumbLabel string
}

// InvoiceLogChrome builds the document menu shown beside an invoice audit log.
// The menu names the document, links back to its detail page, and marks Logs active.
func InvoiceLogChrome(app *core.App, kind DetailKind, id int64, number string) LogChrome {
	label, _, _, detailRoute, listRoute := logChromeMeta(kind, id, number)
	detailHref := routePath(app, detailRoute, "id", strconv.FormatInt(id, 10))
	sections := []fragments.SidebarSection{invoiceDocumentSection(app, kind, id, number, "logs")}
	return LogChrome{
		Sidebar: templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
			shown := append([]fragments.SidebarSection{}, sections...)
			if acc := accountingSection(app, ctx, kind); len(acc.Items) > 0 {
				shown = append(shown, acc)
			}
			return fragments.Sidebar(fragments.SidebarView{Sections: shown}).Render(ctx, w)
		}),
		ListHref:   routePath(app, listRoute),
		DetailHref: detailHref,
		CrumbLabel: label,
	}
}

// invoiceSectionCrumbs is the record trail: Invoices, the document label, and an
// optional sibling such as Logs or Cancel. The list link follows the document kind.
func invoiceSectionCrumbs(app *core.App, kind DetailKind, id int64, number, action string) []fragments.Crumb {
	label, _, _, detailRoute, listRoute := logChromeMeta(kind, id, number)
	idStr := strconv.FormatInt(id, 10)
	crumbs := []fragments.Crumb{{Label: "Invoices", Href: routePath(app, listRoute)}}
	if strings.TrimSpace(action) == "" {
		crumbs = append(crumbs, fragments.Crumb{Label: label})
		return crumbs
	}
	crumbs = append(crumbs,
		fragments.Crumb{Label: label, Href: routePath(app, detailRoute, "id", idStr)},
		fragments.Crumb{Label: action},
	)
	return crumbs
}

func logChromeMeta(kind DetailKind, id int64, number string) (label, menuTitle, detailTitle, detailRoute, listRoute string) {
	short := "#" + strconv.FormatInt(id, 10)
	if trimmed := strings.TrimSpace(number); trimmed != "" {
		short = trimmed
	}
	switch kind {
	case KindQuotation:
		label = "Quotation " + short
		return label, "Quotation: " + label, "Quotation Detail", nameQuotationDetail, nameQuotationsList
	case KindPosted:
		return short, "Posted invoice: " + short, "Posted Invoice Detail", namePostedDetail, namePostedList
	case KindCancelled:
		return short, "Cancelled invoice: " + short, "Cancelled Invoice Detail", nameCancelledDetail, nameCancelledList
	default:
		label = "Draft invoice " + short
		return label, "Draft invoice: " + short, "Draft Invoice Detail", nameDraftDetail, nameDraftsList
	}
}

func accountingSection(app *core.App, ctx context.Context, kind DetailKind) fragments.SidebarSection {
	activeKey := ""
	switch kind {
	case KindQuotation:
		activeKey = "invoices-quotations"
	case KindDraft:
		activeKey = "invoices-drafts"
	case KindPosted:
		activeKey = "invoices-posted"
	case KindCancelled:
		activeKey = "invoices-cancelled"
	}
	accSec := fragments.SidebarSection{Title: "Accounting"}
	for _, it := range collectAccountingSidebar(app) {
		if !financeaccounts.SidebarVisible(app, ctx, it) {
			continue
		}
		if resolved, ok := resolveAccountingSidebarItem(app, it, activeKey); ok {
			accSec.Items = append(accSec.Items, resolved)
		}
	}
	return accSec
}

func parsePositiveInt64(raw string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

func parseIDList(raw string) []int64 {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	seen := map[int64]bool{}
	var out []int64
	for part := range strings.SplitSeq(raw, ",") {
		if id := parsePositiveInt64(part); id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func internalError(w http.ResponseWriter, action string, err error) {
	log.Printf("finance_invoices: %s: %v", action, err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

package lib

import (
	"context"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
)

// Menu renders the shared HR sidebar and highlights the link whose key is activeKey.
func Menu(app *core.App, activeKey string) templ.Component {
	return hrSidebar(app, activeKey)
}

// RecordLink is one item in a record-specific sidebar section.
type RecordLink struct {
	Title  string
	Href   string
	Active bool
}

// RecordMenu renders a record-specific sidebar section above the shared HR menu.
func RecordMenu(app *core.App, activeKey, sectionTitle string, links []RecordLink) templ.Component {
	items := make([]fragments.SidebarItemView, 0, len(links))
	for _, l := range links {
		items = append(items, fragments.SidebarItemView{
			Title:  l.Title,
			Href:   l.Href,
			Active: l.Active,
		})
	}
	record := fragments.SidebarSection{Title: sectionTitle, Items: items}
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		return fragments.Sidebar(append([]fragments.SidebarSection{record}, hrSections(app, ctx, activeKey)...)).Render(ctx, w)
	})
}

// EmployeeMenu renders the employee-record sidebar with activeKey highlighted.
func EmployeeMenu(app *core.App, ctx context.Context, id int64, name, activeKey string) templ.Component {
	return employeeRecordSidebar(app, ctx, id, name, activeKey)
}

// hrSidebar builds the shared HR sidebar from seeded bus items.
func hrSidebar(app *core.App, activeKey string) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		return fragments.Sidebar(hrSections(app, ctx, activeKey)).Render(ctx, w)
	})
}

// SelfService reports whether the signed-in user is not a superuser.
func SelfService(app *core.App, ctx context.Context) bool {
	actor, ok := currentActor(app, ctx)
	return ok && !actor.Superuser
}

// ManagerQueueVisible reports whether this request should show leave and overtime approval links.
func ManagerQueueVisible(app *core.App, ctx context.Context) bool {
	if !SelfService(app, ctx) {
		return false
	}
	actor, ok := currentActor(app, ctx)
	if !ok || actor.UserID <= 0 {
		return false
	}
	fn, ok := app.GetItem[UserIsLeaveManagerFunc](Namespace, "services", "user_is_leave_manager")
	if !ok || fn == nil {
		return false
	}
	yes, err := fn(ctx, actor.UserID)
	return err == nil && yes
}

func employeeRecordSidebar(app *core.App, ctx context.Context, id int64, name, activeKey string) templ.Component {
	var items []fragments.SidebarItemView
	for _, link := range EmployeeDetailLinks(app) {
		if link.VisibleFor != nil && !link.VisibleFor(app, ctx) {
			continue
		}
		href := ""
		if link.URL != nil {
			if resolved, err := link.URL(app, ctx, id); err == nil {
				href = resolved
			}
		}
		items = append(items, fragments.SidebarItemView{
			Title:  link.Title,
			Href:   href,
			Active: link.Key == activeKey,
		})
	}
	record := fragments.SidebarSection{Title: "Employee: " + recordLabel(id, name), Items: items}
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		return fragments.Sidebar(append([]fragments.SidebarSection{record}, hrSections(app, ctx, "people")...)).Render(ctx, w)
	})
}

func exEmployeeRecordSidebar(app *core.App, id int64, name string) templ.Component {
	record := fragments.SidebarSection{
		Title: "Ex-employee: " + recordLabel(id, name),
		Items: []fragments.SidebarItemView{{
			Title:  "Detail",
			Href:   routePath(app, nameExDetail, strconv.FormatInt(id, 10)),
			Active: true,
		}},
	}
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		return fragments.Sidebar(append([]fragments.SidebarSection{record}, hrSections(app, ctx, "people")...)).Render(ctx, w)
	})
}

func employeeCrumbs(app *core.App, id int64, name string) []fragments.Crumb {
	return []fragments.Crumb{
		{Label: "People", Href: routePath(app, namePeople) + "?tab=employees"},
		{Label: recordLabel(id, name)},
	}
}

func exEmployeeCrumbs(app *core.App, id int64, name string) []fragments.Crumb {
	return []fragments.Crumb{
		{Label: "People", Href: routePath(app, namePeople) + "?tab=ex_employees"},
		{Label: recordLabel(id, name)},
	}
}

func recordLabel(id int64, name string) string {
	if trimmed := strings.TrimSpace(name); trimmed != "" {
		return trimmed
	}
	return "#" + strconv.FormatInt(id, 10)
}

func hrSections(app *core.App, ctx context.Context, activeKey string) []fragments.SidebarSection {
	var items []fragments.SidebarItemView
	dropdownIndex := make(map[string]int)
	for _, it := range SidebarItems(app) {
		if !itemShown(app, ctx, it) {
			continue
		}
		view := fragments.SidebarItemView{
			Title:  it.Label,
			Href:   itemHref(app, ctx, it),
			Icon:   it.Icon,
			Active: it.Key == activeKey,
		}
		if title := dropdownSectionTitle(it.Section); title != "" {
			if idx, ok := dropdownIndex[it.Section]; ok {
				items[idx].Children = append(items[idx].Children, view)
				if view.Active {
					items[idx].Open = true
				}
			} else {
				dropdownIndex[it.Section] = len(items)
				items = append(items, fragments.SidebarItemView{
					Title:    title,
					Icon:     it.Icon,
					Open:     view.Active,
					Children: []fragments.SidebarItemView{view},
				})
			}
			continue
		}
		items = append(items, view)
	}
	if len(items) == 0 {
		return nil
	}
	return []fragments.SidebarSection{{Title: "HR", Items: items}}
}

func dropdownSectionTitle(section string) string {
	switch section {
	case "holidays":
		return "Calendar"
	case "overtime":
		return "Overtime"
	case "off_days":
		return "Off Days"
	default:
		return ""
	}
}

func itemShown(app *core.App, ctx context.Context, it SidebarItem) bool {
	if it.Visible != nil && !it.Visible() {
		return false
	}
	if it.VisibleFor != nil && !it.VisibleFor(app, ctx) {
		return false
	}
	if it.Allow != "" {
		actor, ok := currentActor(app, ctx)
		if !ok {
			return false
		}
		return actor.Superuser || Allowed(app, it.Allow, actor.Role)
	}
	return visibleRole(app, ctx, it.Roles)
}

func itemHref(app *core.App, ctx context.Context, it SidebarItem) string {
	if it.URLResolver != nil {
		if href := it.URLResolver(app, ctx); href != "" {
			return href
		}
	}
	return it.URL
}

// visibleRole shows a link with no role list to every signed-in user. A non-empty list is those roles, and a superuser.
func visibleRole(app *core.App, ctx context.Context, roles []string) bool {
	if len(roles) == 0 {
		return true
	}
	actor, ok := currentActor(app, ctx)
	if !ok {
		return false
	}
	if actor.Superuser {
		return true
	}
	return slices.Contains(roles, actor.Role)
}

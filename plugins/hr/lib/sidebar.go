package lib

import (
	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
)

// hrSidebar builds the shared HR sidebar from seeded bus items.
func hrSidebar(app *core.App, activeKey string) templ.Component {
	items := SidebarItems(app)
	sections := map[string][]fragments.SidebarItemView{}
	var order []string
	for _, it := range items {
		if it.Visible != nil && !it.Visible() {
			continue
		}
		if !visibleRole(app, it.Roles) {
			continue
		}
		sec := it.Section
		if sec == "" {
			sec = it.Key
		}
		if _, ok := sections[sec]; !ok {
			order = append(order, sec)
		}
		sections[sec] = append(sections[sec], fragments.SidebarItemView{Title: it.Label, Href: it.URL, Icon: it.Icon, Active: it.Key == activeKey})
	}
	var secs []fragments.SidebarSection
	// current-section-first ordering
	for _, sec := range order {
		secs = append(secs, fragments.SidebarSection{Title: titleFor(sec), Items: sections[sec]})
	}
	return fragments.Sidebar(secs)
}

func visibleRole(app *core.App, roles []string) bool { return true }

func titleFor(sec string) string {
	switch sec {
	case "people":
		return "People"
	case "preferences":
		return "Preferences"
	}
	return "HR"
}

package lib

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/llm_assistant/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestSkillDetailSidebar(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := installRoutes(app); err != nil {
		t.Fatalf("installRoutes: %v", err)
	}
	menus := skillRecordMenus(app, usersLib.Actor{}, 3, "Summarize")
	var buf bytes.Buffer
	if err := fragments.Nav(fragments.Page{Title: "Skill", SidebarMenus: menus}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-sidebar-menu title="Skill: Summarize">`,
		`href="/dashboard/llm-assistant/skills/3"`,
		` active`,
		`Skill Details`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("sidebar missing %q\n%s", want, html)
		}
	}
	if !strings.Contains(html, `href="/dashboard/llm-assistant/skills/3" icon="" active`) {
		t.Fatalf("skill detail link should be active\n%s", html)
	}
}

func TestSkillBreadcrumbs(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := installRoutes(app); err != nil {
		t.Fatalf("installRoutes: %v", err)
	}
	detail := skillBreadcrumbs(app, 3, "Summarize", "")
	if len(detail) != 3 || detail[1].Href != "/dashboard/llm-assistant/skills" || detail[2].Label != "Summarize" || detail[2].Href != "" {
		t.Fatalf("detail crumbs = %+v", detail)
	}
	edit := skillBreadcrumbs(app, 3, "", "Edit")
	if len(edit) != 4 || edit[2].Label != "#3" || edit[2].Href != "/dashboard/llm-assistant/skills/3" || edit[3].Label != "Edit" {
		t.Fatalf("edit crumbs = %+v", edit)
	}
}

package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"

	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestTaskTableMarkup(t *testing.T) {
	cols, enabled, _ := webcomponents.ParseColumns("", []webcomponents.ColumnSpec{
		{Key: "title", Label: "Title"},
		{Key: "status", Label: "Status"},
		{Key: "assignee", Label: "Assignee"},
		{Key: "priority", Label: "Priority"},
		{Key: "due", Label: "Due"},
	})
	var buf bytes.Buffer
	err := TaskTable(TaskTableView{
		Title: "Tasks", Action: "/dashboard/tasks", Schema: `{"fields":[]}`, StorageKey: "tasks-list",
		Columns: cols, Enabled: enabled, CreateHref: "/dashboard/tasks/create", ShowCreate: true,
		TitleHref: "/dashboard/tasks?sort=title", StatusHref: "/s", AssigneeHref: "/a", PriorityHref: "/p", DueHref: "/d",
		Page: 1, Pages: 2, PageSize: 50, NextHref: "/dashboard/tasks?page=2", Empty: "No tasks yet.",
		Rows: []TaskTableRow{{Title: "Write", Status: "To Do", Assignee: "Ada", Priority: "1", Due: "2026-01-02 03:04", Href: "/dashboard/tasks/9"}},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`storage-key="tasks-list"`,
		`page-size="50"`,
		`name="page_size" value="50"`,
		"<lariv-table-enabled-columns",
		`<lariv-codemirror-singleline`,
		"<lariv-table-pagination",
		`href="/dashboard/tasks/9"`,
		"<lariv-button-modal",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %s in %s", want, html)
		}
	}
	if strings.Contains(html, "<svg") {
		t.Fatal("table rendered an svg")
	}
}

func TestSidebarAndSingleModal(t *testing.T) {
	var buf bytes.Buffer
	page := Page{
		Title:  "Edit",
		Crumbs: []Crumb{{Label: "Tasks", Href: "/dashboard/tasks"}, {Label: "Edit"}},
		Sidebar: Sidebar(SidebarView{Sections: []SidebarSection{
			{Title: "Task", Items: []SidebarItem{{Title: "Detail", Href: "/dashboard/tasks/1", Active: true}, {Title: "Logs", Href: "/dashboard/tasks/1/logs"}}},
			{Title: "Tasks", Items: []SidebarItem{{Title: "Tasks", Href: "/dashboard/tasks"}, {Title: "Periodic", Href: "/dashboard/tasks/periodic"}, {Title: "Statuses", Href: "/dashboard/tasks/statuses"}}},
		}}),
		Main: TaskForm(TaskFormView{Title: "Edit task", Action: "/dashboard/tasks/1/edit", Submit: "Save", Cancel: "/dashboard/tasks/1", AssigneeHref: "/users/select", ParentHref: "/dashboard/tasks/select", Error: "title is required"}),
	}
	if err := Body(page).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "<lariv-modal") {
		t.Fatal("error re-render wrapped the form in a modal")
	}
	buf.Reset()
	page.Modal = true
	if err := Body(page).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if strings.Count(html, "<lariv-modal") != 1 {
		t.Fatalf("modal count %d", strings.Count(html, "<lariv-modal"))
	}
	buf.Reset()
	if err := Sidebar(SidebarView{Sections: []SidebarSection{{Title: "Tasks", Items: []SidebarItem{{Title: "Tasks", Href: "/dashboard/tasks", Active: true}}}}}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "<lariv-sidebar-menu") || strings.Contains(buf.String(), "<svg") {
		t.Fatalf("sidebar markup %s", buf.String())
	}
}

func TestDetailStatusButtons(t *testing.T) {
	var buf bytes.Buffer
	err := TaskDetail(TaskDetailView{
		Title: "Write", Status: "To Do", Description: "notes", Assignee: "Ada", AssigneeHref: "/users/1",
		Parent: "(none)", Priority: "0", Due: "2026-01-02 03:04", CanEdit: true,
		EditHref: "/edit", DeleteHref: "/delete", PriorityUp: "/up", PriorityDown: "/down",
		StatusActions: []PostAction{{Label: "In Progress", Action: "/status/in-progress", Variant: "outline"}, {Label: "Done", Action: "/status/done", Variant: "outline"}},
		Children:      TaskTableView{Title: "Subtasks", Action: "/dashboard/tasks/1", StorageKey: "tasks-children", Page: 1, Pages: 1, Empty: "No tasks yet."},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if !strings.Contains(html, `storage-key="tasks-children"`) || !strings.Contains(html, "In Progress") || !strings.Contains(html, "<lariv-button-post") {
		t.Fatalf("detail markup %s", html)
	}
	if strings.Contains(html, "Back to") {
		t.Fatal("detail has a back button")
	}
}

// A task picker reports each row to the widget named by for, can create, and keeps its state on every page link.
func TestTaskPickerMarkup(t *testing.T) {
	cols, enabled, _ := webcomponents.ParseColumns("", []webcomponents.ColumnSpec{{Key: "title", Label: "Title"}, {Key: "status", Label: "Status"}})
	var buf bytes.Buffer
	err := TaskTable(TaskTableView{
		Title: "Select task", Action: "/dashboard/tasks/select", Schema: `{"fields":[]}`, StorageKey: "tasks-picker",
		Columns: cols, Enabled: enabled, CreateHref: "/dashboard/tasks/create?for=parent", ShowCreate: true,
		Picker: true, ForID: "parent", ExcludeID: "4", Page: 1, Pages: 2, PageSize: 12,
		NextHref: "/dashboard/tasks/select?for=parent&page=2",
		Rows:     []TaskTableRow{{IDText: "9", Title: "Write", Status: "To Do", Href: "/dashboard/tasks/9"}},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`storage-key="tasks-picker"`,
		`name="for" value="parent"`,
		`name="exclude" value="4"`,
		`<lariv-table-row for="parent" value="9" display="Write">`,
		`href="/dashboard/tasks/create?for=parent"`,
		"<lariv-table-enabled-columns",
		"<lariv-codemirror-singleline",
		`for=parent&amp;page=2`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %s in %s", want, html)
		}
	}
	if strings.Contains(html, `<lariv-table-row href=`) {
		t.Fatalf("picker rows navigate instead of selecting: %s", html)
	}
}

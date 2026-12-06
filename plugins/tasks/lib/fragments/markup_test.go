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
		EditHref: "/edit", DeleteHref: "/delete",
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
	for _, want := range []string{
		`<lariv-field-text label="Description">notes</lariv-field-text>`,
		`<lariv-field-text label="Parent">(none)</lariv-field-text>`,
		`<lariv-field-text label="Priority">0</lariv-field-text>`,
		`<lariv-field-text label="Due">2026-01-02 03:04</lariv-field-text>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("detail markup missing %q: %s", want, html)
		}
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

func TestContextMenuMarkup(t *testing.T) {
	var buf bytes.Buffer
	err := TaskTable(TaskTableView{
		Title: "Tasks", Action: "/dashboard/tasks", StorageKey: "tasks-list",
		Page: 1, Pages: 1,
		Rows: []TaskTableRow{
			{IDText: "1", Title: "Mine", Href: "/dashboard/tasks/i/1", EditHref: "/dashboard/tasks/i/1/edit", DeleteHref: "/dashboard/tasks/i/1/delete"},
			{IDText: "2", Title: "Other", Href: "/dashboard/tasks/i/2", DeleteHref: "/dashboard/tasks/i/2/delete"},
			{IDText: "3", Title: "ReadOnly", Href: "/dashboard/tasks/i/3"},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	taskHTML := buf.String()
	for _, want := range []string{
		`<lariv-button-modal href="/dashboard/tasks/i/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/tasks/i/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/tasks/i/2/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(taskHTML, want) {
			t.Fatalf("task table missing %s", want)
		}
	}
	if strings.Contains(taskHTML, `/dashboard/tasks/i/2/edit`) {
		t.Fatalf("uneditable task must not render edit action")
	}
	if got := strings.Count(taskHTML, `slot="context-menu"`); got != 2 {
		t.Fatalf("expected 2 context menus on task table, got %d", got)
	}

	buf.Reset()
	err = TaskTable(TaskTableView{
		Title: "Select task", Action: "/dashboard/tasks/select", StorageKey: "tasks-picker",
		Picker: true, ForID: "parent", Page: 1, Pages: 1,
		Rows: []TaskTableRow{
			{IDText: "1", Title: "Mine", Href: "/dashboard/tasks/i/1", EditHref: "/dashboard/tasks/i/1/edit", DeleteHref: "/dashboard/tasks/i/1/delete"},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), `slot="context-menu"`) {
		t.Fatalf("picker task table must not render context-menu")
	}

	buf.Reset()
	err = StatusTable(StatusTableView{
		Action: "/dashboard/tasks/statuses", Page: 1, Pages: 1,
		Rows: []StatusRow{
			{Name: "Open", Color: "#00ff00", Href: "/dashboard/tasks/statuses/1", EditHref: "/dashboard/tasks/statuses/1/edit", DeleteHref: "/dashboard/tasks/statuses/1/delete"},
			{Name: "Closed", Color: "#ff0000", Href: "/dashboard/tasks/statuses/2"},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	statusHTML := buf.String()
	if !strings.Contains(statusHTML, `href="/dashboard/tasks/statuses/1/edit"`) || !strings.Contains(statusHTML, `href="/dashboard/tasks/statuses/1/delete"`) || strings.Count(statusHTML, `slot="context-menu"`) != 1 {
		t.Fatalf("unexpected status table context menu: %s", statusHTML)
	}

	buf.Reset()
	err = PeriodicTable(PeriodicTableView{
		Action: "/dashboard/tasks/periodic", Page: 1, Pages: 1,
		Rows: []PeriodicRow{
			{Title: "Weekly", Href: "/dashboard/tasks/periodic/1", EditHref: "/dashboard/tasks/periodic/1/edit", DeleteHref: "/dashboard/tasks/periodic/1/delete"},
			{Title: "ReadOnly", Href: "/dashboard/tasks/periodic/2"},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	periodicHTML := buf.String()
	if !strings.Contains(periodicHTML, `href="/dashboard/tasks/periodic/1/edit"`) || !strings.Contains(periodicHTML, `href="/dashboard/tasks/periodic/1/delete"`) || strings.Count(periodicHTML, `slot="context-menu"`) != 1 {
		t.Fatalf("unexpected periodic table context menu: %s", periodicHTML)
	}

	buf.Reset()
	err = LogTable(LogTableView{
		Action: "/dashboard/tasks/i/1/logs", Page: 1, Pages: 1,
		Rows: []LogRow{
			{When: "2026-01-01", Description: "Started", Href: "/dashboard/tasks/logs/1", EditHref: "/dashboard/tasks/logs/1/edit", DeleteHref: "/dashboard/tasks/logs/1/delete"},
			{When: "2026-01-02", Description: "ReadOnly", Href: "/dashboard/tasks/logs/2"},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	logHTML := buf.String()
	if !strings.Contains(logHTML, `href="/dashboard/tasks/logs/1/edit"`) || !strings.Contains(logHTML, `href="/dashboard/tasks/logs/1/delete"`) || strings.Count(logHTML, `slot="context-menu"`) != 1 {
		t.Fatalf("unexpected log table context menu: %s", logHTML)
	}
}

func TestTaskAttachmentsMarkup(t *testing.T) {
	var buf bytes.Buffer
	err := TaskForm(TaskFormView{
		Title:                 "New task",
		Action:                "/dashboard/tasks/create",
		Submit:                "Create",
		AttachmentsHref:       "/dashboard/filesystem/file-select?for=attachments&multi=1",
		AttachmentsCreateHref: "/dashboard/filesystem/upload",
		AttachmentsTableHref:  "/dashboard/filesystem/file-selected",
		AttachmentsJSON:       `[{"Key":12,"Value":"/docs/spec.pdf"}]`,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	formHTML := buf.String()
	for _, want := range []string{
		`<lariv-input-many-to-many`,
		`id="attachments"`,
		`name="attachments"`,
		`href="/dashboard/filesystem/file-select?for=attachments&amp;multi=1"`,
		`create-href="/dashboard/filesystem/upload"`,
		`table-href="/dashboard/filesystem/file-selected"`,
		`/docs/spec.pdf`,
	} {
		if !strings.Contains(formHTML, want) {
			t.Fatalf("missing %s in TaskForm: %s", want, formHTML)
		}
	}

	buf.Reset()
	err = TaskDetail(TaskDetailView{
		Title:                "Task with files",
		HasAttachments:       true,
		AttachmentsTableHref: "/dashboard/filesystem/file-selected",
		AttachmentsJSON:      `[{"Key":12,"Value":"/docs/spec.pdf"}]`,
		Children:             TaskTableView{Title: "Subtasks", Action: "/dashboard/tasks/1", StorageKey: "tasks-children", Page: 1, Pages: 1},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	detailHTML := buf.String()
	if !strings.Contains(detailHTML, `<lariv-field-many-to-many`) || !strings.Contains(detailHTML, `id="attachments"`) || !strings.Contains(detailHTML, `/docs/spec.pdf`) {
		t.Fatalf("missing attachments field in TaskDetail: %s", detailHTML)
	}

	buf.Reset()
	err = TaskDetail(TaskDetailView{
		Title:          "Task without files",
		HasAttachments: false,
		Children:       TaskTableView{Title: "Subtasks", Action: "/dashboard/tasks/1", StorageKey: "tasks-children", Page: 1, Pages: 1},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	emptyHTML := buf.String()
	if strings.Contains(emptyHTML, `<lariv-field-many-to-many`) || !strings.Contains(emptyHTML, `label="Attachments">None</lariv-field-text>`) {
		t.Fatalf("expected None text for empty attachments in TaskDetail: %s", emptyHTML)
	}
}

package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"

	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestListPageColumnsAndChecklistMarkup(t *testing.T) {
	cols, enabled, _ := webcomponents.ParseColumns("title", []webcomponents.ColumnSpec{
		{Key: "id", Label: "ID"},
		{Key: "title", Label: "Title"},
		{Key: "created_at", Label: "Created"},
		{Key: "updated_at", Label: "Updated"},
	})
	var buf bytes.Buffer
	err := ListPage(ListView{
		Action:     "/dashboard/todo",
		CreateHref: "/dashboard/todo/create",
		TitleHref:  "/dashboard/todo?sort=Title",
		Columns:    cols,
		Enabled:    enabled,
		Rows:       []PageRow{{IDText: "3", Title: "Errands", Href: "/dashboard/todo/3", EditHref: "/dashboard/todo/3/edit", DeleteHref: "/dashboard/todo/3/delete"}},
		Page:       1,
		Pages:      1,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if !strings.Contains(html, `storage-key="todo-pages"`) {
		t.Errorf("missing storage key")
	}
	if strings.Contains(html, ">ID<") {
		t.Errorf("disabled id column was rendered")
	}
	if !strings.Contains(html, ">Title<") || !strings.Contains(html, "Errands") {
		t.Errorf("missing title column: %s", html)
	}
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/todo/3/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/todo/3/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in todo ListPage: %s", want, html)
		}
	}
	if strings.Contains(html, "<svg") {
		t.Errorf("unexpected svg")
	}

	buf.Reset()
	err = DetailPage(DetailView{
		Title: "Errands", EditHref: "/dashboard/todo/3/edit", UserID: "7", PageID: "3", WSURL: "/dashboard/todo/3/ws",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	detail := buf.String()
	if !strings.Contains(detail, `<lariv-todo-checklist user-id="7" page-id="3" ws-url="/dashboard/todo/3/ws">`) {
		t.Errorf("checklist element: %s", detail)
	}
	if strings.Contains(detail, "Back to") {
		t.Errorf("detail header must not include a back link")
	}
}

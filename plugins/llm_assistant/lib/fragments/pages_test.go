package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
)

func TestHistoryViewContextMenu(t *testing.T) {
	var buf bytes.Buffer
	err := historyView(&HistoryView{
		ActionURL:  "/dashboard/llm-assistant/history",
		Page:       1,
		PageSize:   25,
		TotalPages: 1,
		Rows: []SessionRowView{
			{
				ID:        1,
				Title:     "First Chat",
				UpdatedAt: time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC),
				DeleteURL: "/dashboard/llm-assistant/history/1",
			},
			{
				ID:        2,
				Title:     "No Delete",
				UpdatedAt: time.Date(2026, 5, 1, 11, 0, 0, 0, time.UTC),
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-delete action="/dashboard/llm-assistant/history/1" label="Delete"></lariv-button-delete>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if got := strings.Count(html, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu, got %d", got)
	}
}

func TestSkillsListViewContextMenu(t *testing.T) {
	var buf bytes.Buffer
	err := skillsListView(&SkillsListView{
		ActionURL:  "/dashboard/llm-assistant/skills",
		CanMutate:  true,
		Page:       1,
		PageSize:   25,
		TotalPages: 1,
		Rows: []SkillRowView{
			{
				ID:          1,
				Name:        "Analyzer",
				Description: "Analyzes data",
				Href:        "/dashboard/llm-assistant/skills/1",
				EditHref:    "/dashboard/llm-assistant/skills/1/edit",
				DeleteHref:  "/dashboard/llm-assistant/skills/1/delete",
			},
			{
				ID:          2,
				Name:        "ReadOnly",
				Description: "No mutate",
				Href:        "/dashboard/llm-assistant/skills/2",
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/llm-assistant/skills/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/llm-assistant/skills/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if got := strings.Count(html, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu, got %d", got)
	}
}

func TestChatViewToolFormatting(t *testing.T) {
	var buf bytes.Buffer
	err := chatView(&ChatView{
		SessionID: 1,
		Messages: []ChatMessageView{
			{
				ID:   1,
				Role: "model",
				Tools: []ToolItemView{
					{
						Kind:   "call",
						Name:   "custom_tool",
						CallID: "c1",
						Body:   templ.Raw(`<div class="custom-args">formatted args</div>`),
					},
					{
						Kind:        "response",
						Name:        "plain_tool",
						CallID:      "c2",
						PayloadJSON: `{"ok":true}`,
					},
				},
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if !strings.Contains(html, `<div class="custom-args">formatted args</div>`) {
		t.Fatalf("expected custom formatted body in %s", html)
	}
	if !strings.Contains(html, `{&#34;ok&#34;:true}`) || strings.Count(html, "<pre") != 1 {
		t.Fatalf("expected single <pre> fallback for unformatted tool in %s", html)
	}
}

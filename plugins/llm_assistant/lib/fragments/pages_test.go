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
		ImportURL:  "/dashboard/llm-assistant/history/import",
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
		`<lariv-button-modal-form slot="actions" href="/dashboard/llm-assistant/history/import" icon="upload" aria-label="Import Chat" title="Import Chat" shape="square" size="sm" variant="plain"></lariv-button-modal-form>`,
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

func TestHistoryPanelViewExportButton(t *testing.T) {
	var buf bytes.Buffer
	err := historyPanelView(&HistoryPanelView{
		SidebarChatPrefix: "/dashboard/llm-assistant/sidebar-chat/",
		DraftURL:          "/dashboard/llm-assistant/sidebar-chat/0",
		Chat: &ChatView{
			SessionTitle: "My Session",
			WSURL:        "/dashboard/llm-assistant/ws/7",
			UploadURL:    "/dashboard/llm-assistant/chat-upload",
			ExportURL:    "/dashboard/llm-assistant/history/7/export",
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`id="session-name-container"`,
		`data-llm-export-chat`,
		`href="/dashboard/llm-assistant/history/7/export"`,
		`aria-label="Export Chat"`,
		`data-export-url="/dashboard/llm-assistant/history/7/export"`,
		`<lariv-icon name="download"></lariv-icon>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
}

func TestChatImportView(t *testing.T) {
	var buf bytes.Buffer
	err := chatImportView(&ChatImportView{
		ActionURL: "/dashboard/llm-assistant/history/import",
		Error:     "bad json",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-form method="POST" action="/dashboard/llm-assistant/history/import" enctype="multipart/form-data" title="Import Chat">`,
		`<lariv-container-error slot="inputs">bad json</lariv-container-error>`,
		`<lariv-input-file slot="inputs" name="file" label="Chat JSON" accept=".json,application/json"></lariv-input-file>`,
		`<lariv-button-submit slot="actions" label="Import"></lariv-button-submit>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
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

func TestChatViewSlots(t *testing.T) {
	var buf bytes.Buffer
	err := chatView(&ChatView{
		WSURL:          "/dashboard/llm-assistant/ws/1",
		UploadURL:      "/dashboard/llm-assistant/chat-upload",
		ContextUsed:    "1.2k",
		ContextMax:     "1M",
		ContextPercent: 1,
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
			{
				ID:      2,
				Role:    "model",
				Thought: "thinking",
				Text:    "<p>Done.</p>",
			},
			{
				ID:   3,
				Role: "model",
				Text: "<p>Reply only.</p>",
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-chat`,
		`ws-url="/dashboard/llm-assistant/ws/1"`,
		`<template data-history>`,
		`<div class="msg-assistant msg-has-work msg-work-only" data-role="model">`,
		`<div class="msg-assistant msg-has-work" data-role="model">`,
		`<div class="msg-assistant" data-role="model">`,
		`<details class="work-group">`,
		`<div class="custom-args">formatted args</div>`,
		`<lariv-chat-context slot="context" used="1.2k" max="1M" percent="1"`,
		`slot="message-actions"`,
		`data-chat-action="toggle"`,
		`data-upload-url="/dashboard/llm-assistant/chat-upload"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if strings.Contains(html, "render-markdown-url") || strings.Contains(html, "session-id") {
		t.Fatalf("unexpected legacy attribute in %s", html)
	}
}

func TestPreferencesViewSMTPFields(t *testing.T) {
	var buf bytes.Buffer
	err := preferencesView(&PreferencesView{
		ActionURL:    "/dashboard/llm-assistant/preferences",
		SMTPHost:     "smtp.example.com",
		SMTPPort:     "587",
		SMTPUsername: "mailer",
		SMTPPassword: "secret",
		SMTPFrom:     "bot@example.com",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`name="smtp_host"`,
		`value="smtp.example.com"`,
		`name="smtp_port"`,
		`value="587"`,
		`name="smtp_username"`,
		`value="mailer"`,
		`name="smtp_password"`,
		`name="smtp_from"`,
		`value="bot@example.com"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
}

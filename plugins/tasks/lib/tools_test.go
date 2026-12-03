package lib

import (
	"testing"

	"github.com/lariv-in/lariv/core"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
)

func TestTasksToolsRegisteredAndExposeFullModel(t *testing.T) {
	app := &core.App{}
	llmassistant.SeedExtensions(app)
	installTools(app)

	want := map[string][]string{
		"tasks_list":            {"query", "assignee_id", "parent_id", "sort", "limit", "offset"},
		"tasks_get":             {"id"},
		"tasks_create":          {"title", "description", "assigned_to_id", "status_id", "parent_id", "priority", "due_datetime"},
		"tasks_update":          {"id", "title", "description", "assigned_to_id", "status_id", "parent_id", "priority", "due_datetime"},
		"tasks_delete":          {"id"},
		"tasks_periodic_list":   {},
		"tasks_periodic_get":    {"id"},
		"tasks_periodic_create": {"title", "description", "assigned_to_id", "status_id", "parent_id", "priority", "due_datetime", "frequency", "last_added_at"},
		"tasks_periodic_update": {"id", "title", "description", "assigned_to_id", "status_id", "parent_id", "priority", "due_datetime", "frequency", "last_added_at"},
		"tasks_periodic_delete": {"id"},
		"tasks_statuses_list":   {},
		"tasks_statuses_get":    {"id"},
		"tasks_statuses_create": {"name", "color"},
		"tasks_statuses_update": {"id", "name", "color"},
		"tasks_statuses_delete": {"id"},
	}

	for name, fields := range want {
		def, ok := llmassistant.GetTool(app, name)
		if !ok {
			t.Fatalf("missing tool %q", name)
		}
		if def.Execute == nil {
			t.Fatalf("tool %q has nil Execute", name)
		}
		props, _ := def.Parameters["properties"].(map[string]any)
		for _, f := range fields {
			if _, exists := props[f]; !exists {
				t.Fatalf("tool %q missing parameter %q", name, f)
			}
		}
	}
}

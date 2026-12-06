package lib

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func installTools(app *core.App) {
	defs := []llmassistant.ToolDefinition{
		tasksListTool(),
		tasksGetTool(),
		tasksCreateTool(),
		tasksUpdateTool(),
		tasksDeleteTool(),
		periodicListTool(),
		periodicGetTool(),
		periodicCreateTool(),
		periodicUpdateTool(),
		periodicDeleteTool(),
		statusesListTool(),
		statusesGetTool(),
		statusesCreateTool(),
		statusesUpdateTool(),
		statusesDeleteTool(),
	}
	for _, def := range defs {
		llmassistant.RegisterTool(app, def)
	}
}

func actorFromTool(tc llmassistant.ToolContext) usersLib.Actor {
	return usersLib.Actor{
		UserID:    tc.UserID,
		Role:      tc.Role,
		Superuser: tc.Superuser,
	}
}

func taskToMap(t taskRow) map[string]any {
	return map[string]any{
		"id":             t.ID,
		"title":          t.Title,
		"description":    t.Description,
		"assigned_to_id": t.AssignedToID,
		"assignee":       t.Assignee,
		"status_id":      t.StatusID,
		"status":         t.Status,
		"status_color":   u24ToHex(uint32(t.Color)),
		"parent_id":      t.parentID(),
		"path":           t.Path,
		"priority":       t.Priority,
		"due_datetime":   t.Due.UTC().Format(time.RFC3339),
	}
}

func periodicToMap(p periodicRow) map[string]any {
	return map[string]any{
		"id":             p.ID,
		"title":          p.Title,
		"description":    p.Description,
		"assigned_to_id": p.AssignedToID,
		"assignee":       p.Assignee,
		"status_id":      p.StatusID,
		"status":         p.Status,
		"status_color":   u24ToHex(uint32(p.Color)),
		"parent_id":      p.ParentID,
		"parent_title":   p.ParentTitle,
		"priority":       p.Priority,
		"due_datetime":   p.Due.UTC().Format(time.RFC3339),
		"frequency":      formatDuration(p.Frequency),
		"frequency_ns":   p.Frequency,
		"last_added_at":  p.LastAdded.UTC().Format(time.RFC3339),
	}
}

func statusToMap(s statusRow) map[string]any {
	return map[string]any{
		"id":        s.ID,
		"name":      s.Name,
		"color":     u24ToHex(uint32(s.Color)),
		"color_u24": s.Color,
	}
}

func defaultStatusID(ctx context.Context, pool querier) (int64, error) {
	if s, err := findStatusByName(ctx, pool, "To Do"); err == nil {
		return s.ID, nil
	}
	statuses, err := listStatuses(ctx, pool)
	if err != nil {
		return 0, err
	}
	if len(statuses) == 0 {
		return 0, errors.New("no task statuses configured")
	}
	return statuses[0].ID, nil
}

func tasksListTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_list",
		Description: "List tasks with optional Lucene search query, assignee_id, parent_id, sort, limit, and offset.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query":       map[string]any{"type": "string", "description": "Optional Lucene search query."},
				"assignee_id": map[string]any{"type": "integer", "description": "Filter by assigned_to_id."},
				"parent_id":   map[string]any{"type": "integer", "description": "Filter subtasks of parent_id."},
				"sort":        map[string]any{"type": "string", "description": "Sort key (e.g. 'due', '-due', 'priority', '-priority', 'title', 'status', 'assignee')."},
				"limit":       map[string]any{"type": "integer", "description": "Page size (default 50)."},
				"offset":      map[string]any{"type": "integer", "description": "Offset (default 0)."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowView, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				Query      string `json:"query"`
				AssigneeID int64  `json:"assignee_id"`
				ParentID   int64  `json:"parent_id"`
				Sort       string `json:"sort"`
				Limit      int    `json:"limit"`
				Offset     int    `json:"offset"`
			}
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &args); err != nil {
					return nil, err
				}
			}
			if args.Limit <= 0 {
				args.Limit = 50
			}
			parentPath := ""
			if args.ParentID > 0 {
				parent, err := loadTaskVisible(ctx, pool, actor, args.ParentID)
				if err != nil {
					return nil, err
				}
				parentPath = parent.Path
			}
			res, err := listTasks(ctx, pool, pool, actor, args.AssigneeID, args.Query, parentPath, "", args.Sort, false, args.Limit, max(args.Offset, 0), luceneSearch(app, modelTask))
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(res.Rows))
			for _, r := range res.Rows {
				items = append(items, taskToMap(r))
			}
			return map[string]any{"tasks": items, "total": res.Total}, nil
		},
	}
}

func tasksGetTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_get",
		Description: "Get a single task by id with all fields.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"id"},
			"properties": map[string]any{
				"id": map[string]any{"type": "integer", "description": "Task ID."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowView, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				ID int64 `json:"id"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			row, err := loadTaskVisible(ctx, pool, actor, args.ID)
			if err != nil {
				return nil, err
			}
			notifyTask(ctx, app, pool, row)
			out := taskToMap(row)
			if ids, err := getTaskAttachments(ctx, pool, row.ID); err == nil && len(ids) > 0 {
				out["attachment_ids"] = ids
			}
			return out, nil
		},
	}
}

func tasksCreateTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_create",
		Description: "Create a new task. Exposes all task fields: title, description, assigned_to_id, status_id, parent_id, priority, due_datetime.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"title"},
			"properties": map[string]any{
				"title":          map[string]any{"type": "string", "description": "Task title."},
				"description":    map[string]any{"type": "string", "description": "Task description."},
				"assigned_to_id": map[string]any{"type": "integer", "description": "Assignee user ID (defaults to current user)."},
				"status_id":      map[string]any{"type": "integer", "description": "Status ID (defaults to 'To Do')."},
				"parent_id":      map[string]any{"type": "integer", "description": "Optional parent task ID."},
				"priority":       map[string]any{"type": "integer", "description": "Integer priority (default 0)."},
				"due_datetime":   map[string]any{"type": "string", "description": "Due date/time in RFC3339 or YYYY-MM-DDTHH:MM (defaults to +24h)."},
				"attachment_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Optional list of filesystem VNode IDs to attach."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowMutate, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				Title         string  `json:"title"`
				Description   string  `json:"description"`
				AssignedToID  int64   `json:"assigned_to_id"`
				StatusID      int64   `json:"status_id"`
				ParentID      int64   `json:"parent_id"`
				Priority      int32   `json:"priority"`
				DueDatetime   string  `json:"due_datetime"`
				AttachmentIDs []int64 `json:"attachment_ids"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			if args.AssignedToID <= 0 {
				args.AssignedToID = tc.UserID
			}
			if args.StatusID <= 0 {
				sid, err := defaultStatusID(ctx, pool)
				if err != nil {
					return nil, err
				}
				args.StatusID = sid
			}
			due := time.Now().UTC().Add(24 * time.Hour)
			if strings.TrimSpace(args.DueDatetime) != "" {
				parsed, err := parseDue(args.DueDatetime, usersLib.Location(app, ctx))
				if err != nil {
					return nil, err
				}
				due = parsed
			}
			row, err := createTask(ctx, pool, taskWrite{
				Title:           args.Title,
				Description:     args.Description,
				CreatedByID:     tc.UserID,
				AssignedToID:    args.AssignedToID,
				StatusID:        args.StatusID,
				ParentID:        args.ParentID,
				Priority:        args.Priority,
				Due:             due,
				AttachmentIDs:   args.AttachmentIDs,
				SyncAttachments: len(args.AttachmentIDs) > 0,
			})
			if err != nil {
				return nil, err
			}
			notifyTask(ctx, app, pool, row)
			out := taskToMap(row)
			if ids, err := getTaskAttachments(ctx, pool, row.ID); err == nil && len(ids) > 0 {
				out["attachment_ids"] = ids
			}
			return out, nil
		},
	}
}

func tasksUpdateTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_update",
		Description: "Update an existing task by id. Any omitted fields retain their current values.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"id"},
			"properties": map[string]any{
				"id":             map[string]any{"type": "integer", "description": "Task ID."},
				"title":          map[string]any{"type": "string", "description": "Task title."},
				"description":    map[string]any{"type": "string", "description": "Task description."},
				"assigned_to_id": map[string]any{"type": "integer", "description": "Assignee user ID."},
				"status_id":      map[string]any{"type": "integer", "description": "Status ID."},
				"parent_id":      map[string]any{"type": "integer", "description": "Parent task ID (0 clears parent)."},
				"priority":       map[string]any{"type": "integer", "description": "Integer priority."},
				"due_datetime":   map[string]any{"type": "string", "description": "Due date/time in RFC3339 or YYYY-MM-DDTHH:MM."},
				"attachment_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Optional list of filesystem VNode IDs to replace attachments."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowMutate, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				ID            int64    `json:"id"`
				Title         *string  `json:"title"`
				Description   *string  `json:"description"`
				AssignedToID  *int64   `json:"assigned_to_id"`
				StatusID      *int64   `json:"status_id"`
				ParentID      *int64   `json:"parent_id"`
				Priority      *int32   `json:"priority"`
				DueDatetime   *string  `json:"due_datetime"`
				AttachmentIDs *[]int64 `json:"attachment_ids"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			cur, err := loadTaskVisible(ctx, pool, actor, args.ID)
			if err != nil {
				return nil, err
			}
			w := taskWrite{
				Title:        cur.Title,
				Description:  cur.Description,
				AssignedToID: cur.AssignedToID,
				StatusID:     cur.StatusID,
				ParentID:     cur.parentID(),
				Priority:     cur.Priority,
				Due:          cur.Due,
			}
			if args.Title != nil {
				w.Title = *args.Title
			}
			if args.Description != nil {
				w.Description = *args.Description
			}
			if args.AssignedToID != nil {
				w.AssignedToID = *args.AssignedToID
			}
			if args.StatusID != nil {
				w.StatusID = *args.StatusID
			}
			if args.ParentID != nil {
				w.ParentID = *args.ParentID
			}
			if args.Priority != nil {
				w.Priority = *args.Priority
			}
			if args.DueDatetime != nil {
				parsed, err := parseDue(*args.DueDatetime, usersLib.Location(app, ctx))
				if err != nil {
					return nil, err
				}
				w.Due = parsed
			}
			if args.AttachmentIDs != nil {
				w.AttachmentIDs = *args.AttachmentIDs
				w.SyncAttachments = true
			}
			updated, err := updateTask(ctx, pool, actor, args.ID, w)
			if err != nil {
				return nil, err
			}
			if updated.AssignedToID != cur.AssignedToID {
				notifyTask(ctx, app, pool, updated)
			}
			out := taskToMap(updated)
			if ids, err := getTaskAttachments(ctx, pool, updated.ID); err == nil && len(ids) > 0 {
				out["attachment_ids"] = ids
			}
			return out, nil
		},
	}
}

func tasksDeleteTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_delete",
		Description: "Delete a task by id.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"id"},
			"properties": map[string]any{
				"id": map[string]any{"type": "integer", "description": "Task ID."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowMutate, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				ID int64 `json:"id"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			if err := deleteTask(ctx, pool, actor, args.ID); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": args.ID}, nil
		},
	}
}

func periodicListTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_periodic_list",
		Description: "List all visible periodic task templates with all fields.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, _ json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowView, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			rows, err := listPeriodic(ctx, pool, actor)
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				items = append(items, periodicToMap(r))
			}
			return map[string]any{"periodic_tasks": items}, nil
		},
	}
}

func periodicGetTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_periodic_get",
		Description: "Get a single periodic task template by id with all fields.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"id"},
			"properties": map[string]any{
				"id": map[string]any{"type": "integer", "description": "Periodic task ID."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowView, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				ID int64 `json:"id"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			row, err := findPeriodic(ctx, pool, actor, args.ID)
			if err != nil {
				return nil, err
			}
			return periodicToMap(row), nil
		},
	}
}

func periodicCreateTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_periodic_create",
		Description: "Create a new periodic task template. Exposes all fields: title, description, assigned_to_id, status_id, parent_id, priority, due_datetime, frequency, last_added_at.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"title", "frequency"},
			"properties": map[string]any{
				"title":          map[string]any{"type": "string", "description": "Template title."},
				"description":    map[string]any{"type": "string", "description": "Template description."},
				"assigned_to_id": map[string]any{"type": "integer", "description": "Assignee user ID (defaults to current user)."},
				"status_id":      map[string]any{"type": "integer", "description": "Status ID (defaults to 'To Do')."},
				"parent_id":      map[string]any{"type": "integer", "description": "Optional parent task ID."},
				"priority":       map[string]any{"type": "integer", "description": "Integer priority (default 0)."},
				"due_datetime":   map[string]any{"type": "string", "description": "First due date/time in RFC3339 or YYYY-MM-DDTHH:MM (defaults to +24h)."},
				"frequency":      map[string]any{"type": "string", "description": "Recurrence duration (e.g. '1d', '1w', '2h', '30m')."},
				"last_added_at":  map[string]any{"type": "string", "description": "Optional last_added_at timestamp in RFC3339 or YYYY-MM-DDTHH:MM."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowMutate, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				Title        string `json:"title"`
				Description  string `json:"description"`
				AssignedToID int64  `json:"assigned_to_id"`
				StatusID     int64  `json:"status_id"`
				ParentID     int64  `json:"parent_id"`
				Priority     int32  `json:"priority"`
				DueDatetime  string `json:"due_datetime"`
				Frequency    string `json:"frequency"`
				LastAddedAt  string `json:"last_added_at"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			if args.AssignedToID <= 0 {
				args.AssignedToID = tc.UserID
			}
			if args.StatusID <= 0 {
				sid, err := defaultStatusID(ctx, pool)
				if err != nil {
					return nil, err
				}
				args.StatusID = sid
			}
			freq, err := parseDuration(args.Frequency)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(app, ctx)
			due := time.Now().UTC().Add(24 * time.Hour)
			if strings.TrimSpace(args.DueDatetime) != "" {
				due, err = parseDue(args.DueDatetime, loc)
				if err != nil {
					return nil, err
				}
			}
			var lastAdded time.Time
			if strings.TrimSpace(args.LastAddedAt) != "" {
				lastAdded, err = parseDue(args.LastAddedAt, loc)
				if err != nil {
					return nil, err
				}
			}
			id, err := savePeriodic(ctx, pool, 0, periodicWrite{
				Title:        args.Title,
				Description:  args.Description,
				AssignedToID: args.AssignedToID,
				StatusID:     args.StatusID,
				ParentID:     args.ParentID,
				Priority:     args.Priority,
				Due:          due,
				Frequency:    freq,
				LastAdded:    lastAdded,
			})
			if err != nil {
				return nil, err
			}
			if err := catchUpPeriodic(ctx, app, pool, id, time.Now().UTC()); err != nil {
				return nil, err
			}
			row, err := findPeriodic(ctx, pool, actor, id)
			if err != nil {
				return nil, err
			}
			return periodicToMap(row), nil
		},
	}
}

func periodicUpdateTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_periodic_update",
		Description: "Update an existing periodic task template by id. Any omitted fields retain their current values.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"id"},
			"properties": map[string]any{
				"id":             map[string]any{"type": "integer", "description": "Periodic task ID."},
				"title":          map[string]any{"type": "string", "description": "Template title."},
				"description":    map[string]any{"type": "string", "description": "Template description."},
				"assigned_to_id": map[string]any{"type": "integer", "description": "Assignee user ID."},
				"status_id":      map[string]any{"type": "integer", "description": "Status ID."},
				"parent_id":      map[string]any{"type": "integer", "description": "Parent task ID (0 clears parent)."},
				"priority":       map[string]any{"type": "integer", "description": "Integer priority."},
				"due_datetime":   map[string]any{"type": "string", "description": "Due date/time in RFC3339 or YYYY-MM-DDTHH:MM."},
				"frequency":      map[string]any{"type": "string", "description": "Recurrence duration (e.g. '1d', '1w', '2h')."},
				"last_added_at":  map[string]any{"type": "string", "description": "last_added_at timestamp in RFC3339 or YYYY-MM-DDTHH:MM."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowMutate, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				ID           int64   `json:"id"`
				Title        *string `json:"title"`
				Description  *string `json:"description"`
				AssignedToID *int64  `json:"assigned_to_id"`
				StatusID     *int64  `json:"status_id"`
				ParentID     *int64  `json:"parent_id"`
				Priority     *int32  `json:"priority"`
				DueDatetime  *string `json:"due_datetime"`
				Frequency    *string `json:"frequency"`
				LastAddedAt  *string `json:"last_added_at"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			cur, err := findPeriodic(ctx, pool, actor, args.ID)
			if err != nil {
				return nil, err
			}
			if !mayEditTask(actor, cur.AssignedToID) {
				return nil, errors.New("forbidden")
			}
			w := periodicWrite{
				Title:        cur.Title,
				Description:  cur.Description,
				AssignedToID: cur.AssignedToID,
				StatusID:     cur.StatusID,
				ParentID:     cur.ParentID,
				Priority:     cur.Priority,
				Due:          cur.Due,
				Frequency:    cur.Frequency,
				LastAdded:    cur.LastAdded,
			}
			if args.Title != nil {
				w.Title = *args.Title
			}
			if args.Description != nil {
				w.Description = *args.Description
			}
			if args.AssignedToID != nil {
				w.AssignedToID = *args.AssignedToID
			}
			if args.StatusID != nil {
				w.StatusID = *args.StatusID
			}
			if args.ParentID != nil {
				w.ParentID = *args.ParentID
			}
			if args.Priority != nil {
				w.Priority = *args.Priority
			}
			loc := usersLib.Location(app, ctx)
			if args.DueDatetime != nil {
				w.Due, err = parseDue(*args.DueDatetime, loc)
				if err != nil {
					return nil, err
				}
			}
			if args.Frequency != nil {
				w.Frequency, err = parseDuration(*args.Frequency)
				if err != nil {
					return nil, err
				}
			}
			if args.LastAddedAt != nil {
				w.LastAdded, err = parseDue(*args.LastAddedAt, loc)
				if err != nil {
					return nil, err
				}
			}
			if _, err := savePeriodic(ctx, pool, args.ID, w); err != nil {
				return nil, err
			}
			if err := catchUpPeriodic(ctx, app, pool, args.ID, time.Now().UTC()); err != nil {
				return nil, err
			}
			updated, err := findPeriodic(ctx, pool, actor, args.ID)
			if err != nil {
				return nil, err
			}
			return periodicToMap(updated), nil
		},
	}
}

func periodicDeleteTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_periodic_delete",
		Description: "Delete a periodic task template by id.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"id"},
			"properties": map[string]any{
				"id": map[string]any{"type": "integer", "description": "Periodic task ID."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowMutate, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				ID int64 `json:"id"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			cur, err := findPeriodic(ctx, pool, actor, args.ID)
			if err != nil {
				return nil, err
			}
			if !mayEditTask(actor, cur.AssignedToID) {
				return nil, errors.New("forbidden")
			}
			if err := deletePeriodic(ctx, pool, args.ID); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": args.ID}, nil
		},
	}
}

func statusesListTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_statuses_list",
		Description: "List all task statuses with id, name, color (#rrggbb), and color_u24.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, _ json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowView, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			rows, err := listStatuses(ctx, pool)
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				items = append(items, statusToMap(r))
			}
			return map[string]any{"statuses": items}, nil
		},
	}
}

func statusesGetTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_statuses_get",
		Description: "Get a single task status by id.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"id"},
			"properties": map[string]any{
				"id": map[string]any{"type": "integer", "description": "Status ID."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowView, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				ID int64 `json:"id"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			row, err := findStatus(ctx, pool, args.ID)
			if err != nil {
				return nil, err
			}
			return statusToMap(row), nil
		},
	}
}

func statusesCreateTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_statuses_create",
		Description: "Create a new task status with name and color (#rrggbb).",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"name"},
			"properties": map[string]any{
				"name":  map[string]any{"type": "string", "description": "Status name."},
				"color": map[string]any{"type": "string", "description": "Hex color like #16a34a (defaults to #64748b)."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowMutate, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				Name  string `json:"name"`
				Color string `json:"color"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			colorStr := strings.TrimSpace(args.Color)
			if colorStr == "" {
				colorStr = "#64748b"
			}
			colorVal, ok := hexToU24(colorStr)
			if !ok {
				return nil, ValidationError{Message: "color must be a 6-digit hex code like #16a34a"}
			}
			row, err := insertStatus(ctx, pool, args.Name, int32(colorVal))
			if err != nil {
				return nil, err
			}
			return statusToMap(row), nil
		},
	}
}

func statusesUpdateTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_statuses_update",
		Description: "Update an existing task status by id.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"id"},
			"properties": map[string]any{
				"id":    map[string]any{"type": "integer", "description": "Status ID."},
				"name":  map[string]any{"type": "string", "description": "Status name."},
				"color": map[string]any{"type": "string", "description": "Hex color like #2563eb."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowMutate, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				ID    int64   `json:"id"`
				Name  *string `json:"name"`
				Color *string `json:"color"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			cur, err := findStatus(ctx, pool, args.ID)
			if err != nil {
				return nil, err
			}
			name := cur.Name
			if args.Name != nil {
				name = *args.Name
			}
			color := cur.Color
			if args.Color != nil {
				c, ok := hexToU24(*args.Color)
				if !ok {
					return nil, ValidationError{Message: "color must be a 6-digit hex code like #2563eb"}
				}
				color = int32(c)
			}
			updated, err := updateStatus(ctx, pool, args.ID, name, color)
			if err != nil {
				return nil, err
			}
			return statusToMap(updated), nil
		},
	}
}

func statusesDeleteTool() llmassistant.ToolDefinition {
	return llmassistant.ToolDefinition{
		Name:        "tasks_statuses_delete",
		Description: "Delete a task status by id.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"id"},
			"properties": map[string]any{
				"id": map[string]any{"type": "integer", "description": "Status ID."},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc llmassistant.ToolContext, raw json.RawMessage) (any, error) {
			actor := actorFromTool(tc)
			if !actorAllowed(app, allowMutate, actor) {
				return nil, errors.New("forbidden")
			}
			pool, err := poolFrom(app)
			if err != nil {
				return nil, err
			}
			var args struct {
				ID int64 `json:"id"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			if err := deleteStatus(ctx, pool, args.ID); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": args.ID}, nil
		},
	}
}

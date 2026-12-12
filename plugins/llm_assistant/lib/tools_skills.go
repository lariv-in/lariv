package lib

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
)

// ListSkills returns all skills ordered by name.
func ListSkills(ctx context.Context, pool *pgxpool.Pool) ([]Skill, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT id, created_at, updated_at, name, description, content
		FROM `+tableSkills+` ORDER BY lower(name) ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Skill
	for rows.Next() {
		var s Skill
		if err := rows.Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt, &s.Name, &s.Description, &s.Content); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetSkill loads one skill by ID.
func GetSkill(ctx context.Context, pool *pgxpool.Pool, id int64) (Skill, bool, error) {
	if pool == nil {
		return Skill{}, false, errors.New("database pool not available")
	}
	var s Skill
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, name, description, content
		FROM `+tableSkills+` WHERE id = $1
	`, id).Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt, &s.Name, &s.Description, &s.Content)
	if errors.Is(err, pgx.ErrNoRows) {
		return Skill{}, false, nil
	}
	if err != nil {
		return Skill{}, false, err
	}
	return s, true, nil
}

// CreateSkill inserts a new skill.
func CreateSkill(ctx context.Context, pool *pgxpool.Pool, name, description, content string) (Skill, error) {
	if pool == nil {
		return Skill{}, errors.New("database pool not available")
	}
	var s Skill
	err := pool.QueryRow(ctx, `
		INSERT INTO `+tableSkills+` (name, description, content)
		VALUES ($1, $2, $3)
		RETURNING id, created_at, updated_at, name, description, content
	`, strings.TrimSpace(name), strings.TrimSpace(description), content).Scan(
		&s.ID, &s.CreatedAt, &s.UpdatedAt, &s.Name, &s.Description, &s.Content,
	)
	return s, err
}

// UpdateSkill updates an existing skill.
func UpdateSkill(ctx context.Context, pool *pgxpool.Pool, id int64, name, description, content string) error {
	if pool == nil {
		return errors.New("database pool not available")
	}
	_, err := pool.Exec(ctx, `
		UPDATE `+tableSkills+`
		SET name = $2, description = $3, content = $4, updated_at = now()
		WHERE id = $1
	`, id, strings.TrimSpace(name), strings.TrimSpace(description), content)
	return err
}

// DeleteSkill deletes a skill by ID.
func DeleteSkill(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	if pool == nil {
		return errors.New("database pool not available")
	}
	_, err := pool.Exec(ctx, `DELETE FROM `+tableSkills+` WHERE id = $1`, id)
	return err
}

// ListSkillFileIDs returns linked VNode IDs for a skill.
func ListSkillFileIDs(ctx context.Context, pool *pgxpool.Pool, skillID int64) ([]int64, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT vnode_id FROM `+tableSkillFileLinks+` WHERE skill_id = $1 ORDER BY id ASC
	`, skillID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SetSkillFileIDs replaces the linked VNode IDs for a skill.
func SetSkillFileIDs(ctx context.Context, pool *pgxpool.Pool, skillID int64, vnodeIDs []int64) error {
	if pool == nil {
		return errors.New("database pool not available")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM `+tableSkillFileLinks+` WHERE skill_id = $1`, skillID); err != nil {
		return err
	}
	for _, vid := range vnodeIDs {
		if vid <= 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO `+tableSkillFileLinks+` (skill_id, vnode_id) VALUES ($1, $2) ON CONFLICT DO NOTHING
		`, skillID, vid); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func listSkillsTool() ToolDefinition {
	return ToolDefinition{
		Name:        "list_skills",
		Description: "List all assistant skills (id, name, description).",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Execute: func(ctx context.Context, app *core.App, _ ToolContext, _ json.RawMessage) (any, error) {
			pool, err := dbPool(app)
			if err != nil {
				return nil, err
			}
			skills, err := ListSkills(ctx, pool)
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(skills))
			for _, s := range skills {
				items = append(items, map[string]any{
					"id":          s.ID,
					"name":        s.Name,
					"description": s.Description,
				})
			}
			return map[string]any{"skills": items}, nil
		},
		FormatResponse: formatListSkillsResponse,
	}
}

func getSkillDetailTool() ToolDefinition {
	return ToolDefinition{
		Name:        "get_skill_detail",
		Description: "Load a skill's full instruction content and linked files by id.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"id"},
			"properties": map[string]any{
				"id": map[string]any{"type": "integer", "description": "Skill ID"},
			},
		},
		Execute: func(ctx context.Context, app *core.App, _ ToolContext, raw json.RawMessage) (any, error) {
			var args struct {
				ID int64 `json:"id"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			pool, err := dbPool(app)
			if err != nil {
				return nil, err
			}
			s, found, err := GetSkill(ctx, pool, args.ID)
			if err != nil {
				return nil, err
			}
			if !found {
				return nil, errors.New("skill not found")
			}
			fileIDs, _ := ListSkillFileIDs(ctx, pool, s.ID)
			var files []fsLib.NodeInfo
			for _, fid := range fileIDs {
				if info, ok, _ := fsGetNode(ctx, app, fid); ok {
					files = append(files, info)
				}
			}
			return map[string]any{
				"id":          s.ID,
				"name":        s.Name,
				"description": s.Description,
				"content":     s.Content,
				"files":       files,
			}, nil
		},
		FormatArgs:     formatGetSkillDetailArgs,
		FormatResponse: formatGetSkillDetailResponse,
	}
}

func createSkillTool() ToolDefinition {
	return ToolDefinition{
		Name:        "create_skill",
		Description: "Create a new reusable assistant skill.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"name", "description", "content"},
			"properties": map[string]any{
				"name":        map[string]any{"type": "string"},
				"description": map[string]any{"type": "string"},
				"content":     map[string]any{"type": "string"},
			},
		},
		Execute: func(ctx context.Context, app *core.App, _ ToolContext, raw json.RawMessage) (any, error) {
			var args struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Content     string `json:"content"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			if strings.TrimSpace(args.Name) == "" {
				return nil, errors.New("name is required")
			}
			pool, err := dbPool(app)
			if err != nil {
				return nil, err
			}
			s, err := CreateSkill(ctx, pool, args.Name, args.Description, args.Content)
			if err != nil {
				return nil, err
			}
			return map[string]any{"id": s.ID, "name": s.Name}, nil
		},
		FormatArgs:     formatCreateSkillArgs,
		FormatResponse: formatCreateSkillResponse,
	}
}

func editSkillTool() ToolDefinition {
	return ToolDefinition{
		Name:        "edit_skill",
		Description: "Update an existing assistant skill by id.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"id", "name", "description", "content"},
			"properties": map[string]any{
				"id":          map[string]any{"type": "integer"},
				"name":        map[string]any{"type": "string"},
				"description": map[string]any{"type": "string"},
				"content":     map[string]any{"type": "string"},
			},
		},
		Execute: func(ctx context.Context, app *core.App, _ ToolContext, raw json.RawMessage) (any, error) {
			var args struct {
				ID          int64  `json:"id"`
				Name        string `json:"name"`
				Description string `json:"description"`
				Content     string `json:"content"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			pool, err := dbPool(app)
			if err != nil {
				return nil, err
			}
			if err := UpdateSkill(ctx, pool, args.ID, args.Name, args.Description, args.Content); err != nil {
				return nil, err
			}
			return map[string]any{"id": args.ID, "updated": true}, nil
		},
		FormatArgs:     formatEditSkillArgs,
		FormatResponse: formatEditSkillResponse,
	}
}

package lib

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func getCurrentUserTool() ToolDefinition {
	return ToolDefinition{
		Name:        "get_current_user",
		Description: "Return profile details for the currently authenticated user (id, name, email, phone, role, is_superuser, timezone, last_login_time, created_at, updated_at).",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Execute: func(ctx context.Context, app *core.App, tc ToolContext, _ json.RawMessage) (any, error) {
			return execGetCurrentUser(ctx, app, tc)
		},
		FormatResponse: formatCurrentUserResponse,
	}
}

func execGetCurrentUser(ctx context.Context, app *core.App, tc ToolContext) (map[string]any, error) {
	ctxUser, hasCtxUser := usersLib.CurrentUser(ctx)
	userID := tc.UserID
	if userID <= 0 && hasCtxUser {
		userID = ctxUser.ID
	}
	if userID <= 0 {
		return nil, errors.New("no authenticated user in context")
	}

	var (
		name          string
		email         *string
		phone         string
		role          = tc.Role
		timezone      string
		lastLoginTime *time.Time
		createdAt     *time.Time
		updatedAt     *time.Time
		loadedFromDB  bool
	)
	if hasCtxUser && ctxUser.ID == userID {
		name = ctxUser.Name
		email = ctxUser.Email
		phone = string(ctxUser.Phone)
		if role == "" {
			role = ctxUser.Role
		}
		timezone = ctxUser.Timezone
		lastLoginTime = ctxUser.LastLoginTime
		createdAt = ctxUser.CreatedAt
		updatedAt = ctxUser.UpdatedAt
	}

	if pool, err := dbPool(app); err == nil && pool != nil {
		err = pool.QueryRow(ctx, `
			SELECT name, email, phone, role, timezone, last_login_time, created_at, updated_at
			FROM users.users
			WHERE id = $1
		`, userID).Scan(&name, &email, &phone, &role, &timezone, &lastLoginTime, &createdAt, &updatedAt)
		if err != nil {
			return nil, err
		}
		loadedFromDB = true
	}

	isSuperuser := usersLib.IsSuperuser(app, role)
	if !loadedFromDB && !isSuperuser && role == tc.Role {
		isSuperuser = tc.Superuser
	}

	var emailVal any
	if email != nil {
		emailVal = *email
	}
	return map[string]any{
		"id":              userID,
		"name":            name,
		"email":           emailVal,
		"phone":           phone,
		"role":            role,
		"is_superuser":    isSuperuser,
		"timezone":        timezone,
		"last_login_time": formatOptRFC3339(lastLoginTime),
		"created_at":      formatOptRFC3339(createdAt),
		"updated_at":      formatOptRFC3339(updatedAt),
	}, nil
}

func formatOptRFC3339(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339)
}

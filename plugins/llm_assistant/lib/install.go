package lib

import (
	"context"
	"encoding/json"
	"log"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers config defaults, TurnHub, models, bus services, built-in tools,
// script_env bindings, schema migrations, routes, launchpad tile, topbar button,
// and HTML fragments.
func Install(app *core.App) error {
	hub := NewTurnHub()
	app.SetItem(defaultConfig(), "config", "llm_assistant")
	app.SetItem(hub, busNamespace, busTurnHub)
	app.SetItem(RegisterToolFunc(func(def ToolDefinition) { RegisterTool(app, def) }), busNamespace, "services", "register_tool")
	installHITLHooks(app, hub)

	installModels(app)
	installBuiltinTools(app)
	installScriptBindings(app)

	if err := installMigration(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	if err := installTile(app); err != nil {
		return err
	}
	if err := installTopbarButton(app); err != nil {
		return err
	}
	return installFragments(app)
}

func installTile(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameHistory)
	if err != nil {
		return err
	}
	tile := dashboard.AppTile{
		Key:         "lariv.llm_assistant",
		VerboseName: "Assistant",
		Route:       key,
		Icon:        "sparkles",
		Type:        dashboard.PluginTypeApp,
		Roles:       []string{usersLib.RoleAdmin},
	}
	app.SetItem(tile, "dashboard", "apps", tile.Key)
	return nil
}

func installHITLHooks(app *core.App, hub *TurnHub) {
	setHooks, ok := app.GetItem[scriptenv.SetHITLHooksFunc]("script_env", "services", "set_hitl_hooks")
	if !ok || setHooks == nil {
		return
	}
	setHooks(scriptenv.HITLHooks{
		ExtractUserID: func(ctx context.Context) int64 {
			if u, ok := usersLib.CurrentUser(ctx); ok {
				return u.ID
			}
			return 0
		},
		OnCreate: func(ctx context.Context, req scriptenv.HITLRequest) error {
			pool, err := dbPool(app)
			if err != nil || pool == nil {
				return nil
			}
			argsBytes, _ := json.Marshal(req.Args)
			_, err = pool.Exec(ctx, `
				INSERT INTO `+tableHITLRequests+` (id, session_id, user_id, binding_name, args_json, html, status)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
			`, req.ID, req.SessionID, req.UserID, req.BindingName, argsBytes, req.HTML, req.Status)
			return err
		},
		OnStatus: func(ctx context.Context, req scriptenv.HITLRequest) {
			if hub != nil && req.Status != "pending" {
				hub.ClearPendingHITL(req.SessionID, req.ID)
			}
			pool, err := dbPool(app)
			if err != nil || pool == nil {
				return
			}
			if _, err := pool.Exec(ctx, `UPDATE `+tableHITLRequests+` SET status = $2, updated_at = now() WHERE id = $1`, req.ID, req.Status); err != nil {
				log.Printf("llm_assistant: update hitl_request %s status=%s: %v", req.ID, req.Status, err)
			}
		},
		OnEvent: func(ev scriptenv.HITLEvent) {
			if hub == nil {
				return
			}
			switch ev.Type {
			case "hitl_request":
				hub.Broadcast(ev.SessionID, TurnStreamMsg{
					Type: "hitl_request",
					Payload: map[string]any{
						"id":           ev.ID,
						"session_id":   ev.SessionID,
						"binding_name": ev.BindingName,
						"html":         ev.HTML,
						"args":         ev.Args,
					},
				})
			case "hitl_resolved":
				hub.Broadcast(ev.SessionID, TurnStreamMsg{
					Type: "hitl_resolved",
					Payload: map[string]any{
						"id":           ev.ID,
						"binding_name": ev.BindingName,
						"approved":     ev.Approved,
						"pending":      ev.Approved,
						"html":         ev.HTML,
						"args":         ev.Args,
					},
				})
			case "hitl_result":
				hub.Broadcast(ev.SessionID, TurnStreamMsg{
					Type: "hitl_result",
					Payload: map[string]any{
						"id":           ev.ID,
						"binding_name": ev.BindingName,
						"approved":     true,
						"pending":      false,
						"html":         ev.HTML,
						"args":         ev.Args,
						"result":       ev.Result,
						"error":        ev.Error,
					},
				})
			}
		},
	})
}

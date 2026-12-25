// Package lib implements the lariv.llm_assistant plugin: Gemini Interactions API
// streaming chat, WebSocket turn hub, human-in-the-loop (HITL) approvals,
// extensible function tools, Lua script_env bindings, reusable skills with zip
// import/export, session compaction, token usage tracking, and HTML fragments.
package lib

import (
	"context"
	"encoding/json"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
)

// Bus contract for lariv.llm_assistant.
//
// Consumed:
//   - config.llm_assistant                  *Config
//   - db.pg                                 *pgxpool.Pool
//   - migrations                            *migration.Registry
//   - routes                                *map[string]core.AppGetter[httplib.Route] (via httplib)
//   - html_frags                            *map[string]httplib.HTMLFrag (via httplib)
//   - web_components                        *map[string]webcomponents.Component (via webcomponents)
//   - dashboard.apps                        *map[string]any
//   - users.guards.auth                     func(*core.App, http.Handler) http.Handler
//   - users.current_user                    func(context.Context) (int64, string, bool, bool)
//   - filesystem.services.get_node          filesystem.GetNodeFunc
//   - filesystem.services.get_by_path       filesystem.GetNodeByPathFunc
//   - filesystem.services.open_node         filesystem.OpenNodeFunc
//   - filesystem.services.replace_content   filesystem.ReplaceContentFunc
//   - filesystem.services.create_file_at    filesystem.CreateFileAtFunc
//   - script_env.hitl                       *script_env.HITLHub
//   - script_env.services.register_contextual script_env.RegisterContextualFunc
//   - script_env.services.register_hitl     script_env.RegisterHITLFunc
//   - script_env.services.set_hitl_hooks    script_env.SetHITLHooksFunc
//   - script_env.services.resolve_hitl      script_env.ResolveHITLFunc
//   - script_env.services.run               script_env.RunFunc
//   - script_env.services.binding_docs      func() []string
//   - script_env.services.names             func() []string
//
// Published:
//   - config.llm_assistant                  *Config
//   - llm_assistant.tools                   *map[string]any (ToolDefinition values)
//   - llm_assistant.services.register_tool  RegisterToolFunc
//   - llm_assistant.turn_hub                *TurnHub
//   - models.llm_assistant.session          *pgdb.Model
//   - models.llm_assistant.skill            *pgdb.Model
//   - models.llm_assistant.token_usage      *pgdb.Model
//   - models.llm_assistant.preferences      *pgdb.Model
//   - dashboard.apps.lariv.llm_assistant    dashboard.AppTile
const (
	busNamespace = "llm_assistant"
	busTools     = "tools"
	busTurnHub   = "turn_hub"
)

// ToolFormatterFunc formats raw JSON arguments or response payloads into an HTML
// component for display in the chat transcript. Returning (nil, nil) falls back
// to the default JSON <pre> rendering.
type ToolFormatterFunc func(ctx context.Context, app *core.App, raw json.RawMessage) (templ.Component, error)

// ToolDefinition describes one LLM-callable function tool.
type ToolDefinition struct {
	Name           string
	Description    string
	Parameters     map[string]any
	Execute        func(ctx context.Context, app *core.App, tc ToolContext, args json.RawMessage) (any, error)
	FormatArgs     ToolFormatterFunc
	FormatResponse ToolFormatterFunc
}

// ToolContext carries per-turn execution context for tool calls.
type ToolContext struct {
	SessionID int64
	UserID    int64
	Role      string
	Superuser bool
}

// RegisterToolFunc registers or replaces an LLM tool on the bus.
type RegisterToolFunc = func(def ToolDefinition)

// SeedExtensions seeds the empty extension map on the bus during Provide.
func SeedExtensions(app *core.App) {
	app.SetItem(&map[string]any{}, busNamespace, busTools)
}

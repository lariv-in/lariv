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
//   - config.llm_assistant                *Config
//   - db.pg                               *pgxpool.Pool
//   - migrations                          *migration.Registry
//   - routes                              *map[string]core.AppGetter[httplib.Route]
//   - html_frags                          *map[string]httplib.HTMLFrag
//   - web_components                      *map[string]webcomponents.Component
//   - dashboard.apps                      *map[string]any
//   - users.guards.auth                   func(*core.App, http.Handler) http.Handler
//   - users.current_user                  func(context.Context) (int64, string, bool, bool)
//   - users.allowlists                    *allowlists (via users.SetAllowlist / users.Allowed)
//   - filesystem.services.get_node        filesystem.GetNodeFunc
//   - filesystem.services.get_by_path     filesystem.GetNodeByPathFunc
//   - filesystem.services.open_node       filesystem.OpenNodeFunc
//   - filesystem.services.replace_content filesystem.ReplaceContentFunc
//   - filesystem.services.create_file_at  filesystem.CreateFileAtFunc
//   - filesystem.services.get_store       filesystem.GetStoreFunc
//   - filesystem.services.authorize_change filesystem.AuthorizeChangeFunc
//   - script_env.services.register_contextual script_env.RegisterContextualFunc
//   - script_env.services.run             script_env.RunFunc
//   - script_env.services.binding_docs    func() []string
//   - script_env.services.names           func() []string
//
// Published:
//   - llm_assistant.tools                 *map[string]any (ToolDefinition values)
//   - llm_assistant.hitl                  *map[string]any (HITLBinding values)
//   - llm_assistant.services.register_tool RegisterToolFunc
//   - llm_assistant.services.register_hitl RegisterHITLFunc
//   - llm_assistant.turn_hub              *TurnHub
const (
	busNamespace = "llm_assistant"
	busTools     = "tools"
	busHITL      = "hitl"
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

// HITLBinding describes a script_env function that pauses for human approval in chat.
type HITLBinding struct {
	Name string
	Doc  string
	Run  func(ctx context.Context, app *core.App, sessionID *int64, args []any) (any, error)
}

// RegisterToolFunc registers or replaces an LLM tool on the bus.
type RegisterToolFunc = func(def ToolDefinition)

// RegisterHITLFunc registers or replaces a HITL-gated script binding on the bus.
type RegisterHITLFunc = func(b HITLBinding)

// SeedExtensions seeds the empty extension maps on the bus during Provide.
func SeedExtensions(app *core.App) {
	app.SetItem(&map[string]any{}, busNamespace, busTools)
	app.SetItem(&map[string]any{}, busNamespace, busHITL)
}

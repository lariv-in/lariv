package lib

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/lariv-in/lariv/core"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func runScriptTool() ToolDefinition {
	return ToolDefinition{
		Name:        "run_script",
		Description: "Execute a sandboxed Lua script against registered script_env bindings and return its return value.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"source"},
			"properties": map[string]any{
				"source": map[string]any{"type": "string", "description": "Lua script source (use `return ...` to return a value)"},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc ToolContext, raw json.RawMessage) (any, error) {
			var args struct {
				Source string `json:"source"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			if strings.TrimSpace(args.Source) == "" {
				return nil, errors.New("source is required")
			}
			runFn, ok := app.GetItem[scriptenv.RunFunc]("script_env", "services", "run")
			if !ok || runFn == nil {
				return nil, errors.New("script_env.services.run not found")
			}
			var sid *int64
			if tc.SessionID > 0 {
				sid = &tc.SessionID
			}
			ctx = usersLib.WithActor(ctx, usersLib.Actor{
				UserID:    tc.UserID,
				Role:      tc.Role,
				Superuser: tc.Superuser,
			})
			res, err := runFn(ctx, app, sid, args.Source)
			if err != nil {
				return nil, err
			}
			return map[string]any{"result": res}, nil
		},
		FormatArgs:     formatRunScriptArgs,
		FormatResponse: formatRunScriptResponse,
	}
}

// prefixLariv ensures script_env binding names match the Lua `lariv.` global table.
func prefixLariv(s string) string {
	if strings.HasPrefix(s, "lariv.") {
		return s
	}
	return "lariv." + s
}

func prefixLarivAll(items []string) []string {
	if len(items) == 0 {
		return items
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = prefixLariv(item)
	}
	return out
}

func listScriptEnvTool() ToolDefinition {
	return ToolDefinition{
		Name:        "list_script_env",
		Description: "List all available Lua script_env binding names and signatures (including HITL-gated bindings).",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Execute: func(_ context.Context, app *core.App, _ ToolContext, _ json.RawMessage) (any, error) {
			var names []string
			if fn, ok := app.GetItem[func() []string]("script_env", "services", "names"); ok && fn != nil {
				names = prefixLarivAll(fn())
			}
			var docs []string
			if fn, ok := app.GetItem[func() []string]("script_env", "services", "binding_docs"); ok && fn != nil {
				docs = prefixLarivAll(fn())
			}
			return map[string]any{
				"names": names,
				"docs":  docs,
			}, nil
		},
		FormatResponse: formatListScriptEnvResponse,
	}
}

func getScriptEnvTool() ToolDefinition {
	return ToolDefinition{
		Name:        "get_script_env",
		Description: "Look up documentation/signature for a specific script_env binding name.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"name"},
			"properties": map[string]any{
				"name": map[string]any{"type": "string", "description": "Binding name"},
			},
		},
		Execute: func(_ context.Context, app *core.App, _ ToolContext, raw json.RawMessage) (any, error) {
			var args struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			lookupName := strings.TrimPrefix(strings.TrimSpace(args.Name), "lariv.")
			if lookupName == "" {
				return nil, errors.New("binding not found")
			}
			var docs []string
			if fn, ok := app.GetItem[func() []string]("script_env", "services", "binding_docs"); ok && fn != nil {
				docs = fn()
			}
			matchedDoc := ""
			for _, d := range docs {
				if strings.HasPrefix(d, lookupName+"(") || strings.HasPrefix(d, lookupName+" ") || d == lookupName ||
					strings.HasPrefix(d, "lariv."+lookupName+"(") || strings.HasPrefix(d, "lariv."+lookupName+" ") || d == "lariv."+lookupName {
					matchedDoc = d
					break
				}
			}
			if matchedDoc == "" {
				for _, d := range docs {
					if strings.Contains(d, lookupName) {
						matchedDoc = d
						break
					}
				}
			}
			if matchedDoc == "" {
				return nil, errors.New("binding not found")
			}
			return map[string]any{"name": prefixLariv(lookupName), "doc": prefixLariv(matchedDoc)}, nil
		},
		FormatArgs:     formatGetScriptEnvArgs,
		FormatResponse: formatGetScriptEnvResponse,
	}
}

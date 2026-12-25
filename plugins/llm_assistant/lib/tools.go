package lib

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"slices"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	imodels "google.golang.org/genai/interactions/models/interactions"
)

// RegisterTool registers or replaces a ToolDefinition on the bus.
func RegisterTool(app *core.App, def ToolDefinition) {
	if app == nil || def.Name == "" || def.Execute == nil {
		return
	}
	m, ok := app.GetItem[*map[string]any](busNamespace, busTools)
	if !ok || m == nil {
		seeded := map[string]any{}
		m = &seeded
		app.SetItem(m, busNamespace, busTools)
	}
	(*m)[def.Name] = def
	if hub := GetTurnHub(app); hub != nil {
		hub.InvalidateCache()
	}
}

// GetTool returns one registered tool by name.
func GetTool(app *core.App, name string) (ToolDefinition, bool) {
	if app == nil {
		return ToolDefinition{}, false
	}
	m, ok := app.GetItem[*map[string]any](busNamespace, busTools)
	if !ok || m == nil {
		return ToolDefinition{}, false
	}
	v, ok := (*m)[name]
	if !ok {
		return ToolDefinition{}, false
	}
	def, ok := v.(ToolDefinition)
	return def, ok
}

func formatToolComponent(ctx context.Context, app *core.App, toolName string, isResponse bool, raw json.RawMessage) templ.Component {
	def, ok := GetTool(app, toolName)
	if !ok {
		return nil
	}
	fn := def.FormatArgs
	kind := "args"
	if isResponse {
		fn = def.FormatResponse
		kind = "response"
	}
	if fn == nil {
		return nil
	}
	comp, err := fn(ctx, app, raw)
	if err != nil {
		log.Printf("llm_assistant: format tool %s (%s): %v", toolName, kind, err)
		return nil
	}
	return comp
}

func renderToolHTML(ctx context.Context, app *core.App, toolName string, isResponse bool, raw json.RawMessage) string {
	comp := formatToolComponent(ctx, app, toolName, isResponse, raw)
	if comp == nil {
		return ""
	}
	var buf strings.Builder
	if err := comp.Render(ctx, &buf); err != nil {
		log.Printf("llm_assistant: render formatted tool %s: %v", toolName, err)
		return ""
	}
	return buf.String()
}

// ListTools returns all registered tools sorted by Name.
func ListTools(app *core.App) []ToolDefinition {
	if app == nil {
		return nil
	}
	m, ok := app.GetItem[*map[string]any](busNamespace, busTools)
	if !ok || m == nil {
		return nil
	}
	out := make([]ToolDefinition, 0, len(*m))
	for _, v := range *m {
		if def, ok := v.(ToolDefinition); ok {
			out = append(out, def)
		}
	}
	slices.SortFunc(out, func(a, b ToolDefinition) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return out
}

// BuildInteractionTools converts registered ToolDefinitions to Interactions API Tool declarations.
func BuildInteractionTools(app *core.App) []imodels.Tool {
	defs := ListTools(app)
	out := make([]imodels.Tool, 0, len(defs))
	for _, d := range defs {
		name := d.Name
		desc := d.Description
		fn := imodels.Function{
			Name:        &name,
			Description: &desc,
			Parameters:  d.Parameters,
		}
		out = append(out, imodels.NewTool(fn))
	}
	return out
}

func installBuiltinTools(app *core.App) {
	RegisterTool(app, getCurrentDatetimeTool())
	RegisterTool(app, getCurrentUserTool())
	RegisterTool(app, googleSearchTool())
	RegisterTool(app, readWebpageTool())
	RegisterTool(app, downloadFileTool())
	RegisterTool(app, listSkillsTool())
	RegisterTool(app, getSkillDetailTool())
	RegisterTool(app, createSkillTool())
	RegisterTool(app, editSkillTool())
	RegisterTool(app, runScriptTool())
	RegisterTool(app, listScriptEnvTool())
	RegisterTool(app, getScriptEnvTool())
	RegisterTool(app, getAttachedFilesTool())
}

// Bus helpers for filesystem services (type-only imports).

func fsGetNode(ctx context.Context, app *core.App, id int64) (fsLib.NodeInfo, bool, error) {
	fn, ok := app.GetItem[fsLib.GetNodeFunc]("filesystem", "services", "get_node")
	if !ok || fn == nil {
		return fsLib.NodeInfo{}, false, errors.New("filesystem.services.get_node not found")
	}
	return fn(ctx, id)
}

func fsGetByPath(ctx context.Context, app *core.App, slashPath string) (fsLib.NodeInfo, bool, error) {
	fn, ok := app.GetItem[fsLib.GetNodeByPathFunc]("filesystem", "services", "get_by_path")
	if !ok || fn == nil {
		return fsLib.NodeInfo{}, false, errors.New("filesystem.services.get_by_path not found")
	}
	return fn(ctx, slashPath)
}

func fsOpenNode(ctx context.Context, app *core.App, id int64) ([]byte, fsLib.NodeInfo, error) {
	fn, ok := app.GetItem[fsLib.OpenNodeFunc]("filesystem", "services", "open_node")
	if !ok || fn == nil {
		return nil, fsLib.NodeInfo{}, errors.New("filesystem.services.open_node not found")
	}
	rc, info, _, err := fn(ctx, id)
	if err != nil {
		return nil, fsLib.NodeInfo{}, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, MaxUploadBytes+1))
	if err != nil {
		return nil, fsLib.NodeInfo{}, err
	}
	return data, info, nil
}

func fsCreateFileAt(ctx context.Context, app *core.App, dirSegs []string, name string, data []byte, ownerID *int64, role *string) (fsLib.NodeInfo, error) {
	fn, ok := app.GetItem[fsLib.CreateFileAtFunc]("filesystem", "services", "create_file_at")
	if !ok || fn == nil {
		return fsLib.NodeInfo{}, errors.New("filesystem.services.create_file_at not found")
	}
	return fn(ctx, dirSegs, name, data, ownerID, role)
}

func getAttachedFilesTool() ToolDefinition {
	return ToolDefinition{
		Name:        "get_attached_files",
		Description: "List files attached in the current chat session (returns vnode_id, name, and mime_type for each).",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Execute: func(ctx context.Context, app *core.App, tc ToolContext, _ json.RawMessage) (any, error) {
			files, err := execGetAttachedFiles(ctx, app, tc.SessionID)
			if err != nil {
				return nil, err
			}
			return map[string]any{"files": files}, nil
		},
		FormatResponse: formatAttachedFilesResponse,
	}
}

func fsReplaceContent(ctx context.Context, app *core.App, id int64, data []byte) error {
	fn, ok := app.GetItem[fsLib.ReplaceContentFunc]("filesystem", "services", "replace_content")
	if !ok || fn == nil {
		return errors.New("filesystem.services.replace_content not found")
	}
	return fn(ctx, id, data)
}

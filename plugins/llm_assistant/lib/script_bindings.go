package lib

import (
	"context"
	"errors"
	"fmt"

	"github.com/lariv-in/lariv/core"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("stat_file", "stat_file(path_or_id) -> {id, name, path, is_directory}  // inspect VNode metadata", func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			if len(args) < 1 {
				return nil, errors.New("stat_file requires path or id")
			}
			info, err := resolveScriptVnodeArg(c.Context, c.App, args[0])
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"id":           info.ID,
				"name":         info.Name,
				"path":         info.SlashPath,
				"is_directory": info.IsDirectory,
			}, nil
		})
	})

	regCtx("read_vnode", "read_vnode(path_or_id) -> {id, name, path, content}  // read UTF-8 VNode and record read for edit_vnode", func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			if len(args) < 1 {
				return nil, errors.New("read_vnode requires path or id")
			}
			id, slashPath, err := parseVnodeTargetArg(args[0])
			if err != nil {
				return nil, err
			}
			return execReadVnode(c.Context, c.App, sessionIDValue(c.SessionID), id, slashPath)
		})
	})

	regCtx("create_vnode", "create_vnode(path, content) -> {id, name, path}  // create UTF-8 VNode file (creating missing parent folders)", func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			if len(args) < 2 {
				return nil, errors.New("create_vnode requires (path, content)")
			}
			slashPath, ok := args[0].(string)
			if !ok {
				return nil, errors.New("path must be a string")
			}
			content, ok := args[1].(string)
			if !ok {
				return nil, errors.New("content must be a string")
			}
			return execCreateVnode(c.Context, c.App, sessionIDValue(c.SessionID), 0, slashPath, content)
		})
	})

	regCtx("edit_vnode", "edit_vnode(path_or_id, old_text, new_text) -> {id, path, updated}  // replace exact substring in a previously read VNode", func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			if len(args) < 3 {
				return nil, errors.New("edit_vnode requires (path_or_id, old_text, new_text)")
			}
			id, slashPath, err := parseVnodeTargetArg(args[0])
			if err != nil {
				return nil, err
			}
			oldText, ok := args[1].(string)
			if !ok {
				return nil, errors.New("old_text must be a string")
			}
			newText, ok := args[2].(string)
			if !ok {
				return nil, errors.New("new_text must be a string")
			}
			return execEditVnode(c.Context, c.App, sessionIDValue(c.SessionID), id, slashPath, oldText, newText)
		})
	})

	regCtx("attach_vnode_to_context", "attach_vnode_to_context(path_or_id) -> {id, name, file_uri, mime_type} | {id, name, content}  // upload VNode to Gemini Files API or return UTF-8 text", func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			if len(args) < 1 {
				return nil, errors.New("attach_vnode_to_context requires path or id")
			}
			id, slashPath, err := parseVnodeTargetArg(args[0])
			if err != nil {
				return nil, err
			}
			return execAttachVnodeToContext(c.Context, c.App, id, slashPath)
		})
	})

	regCtx("get_attached_files", "get_attached_files() -> [{vnode_id, name, mime_type}]  // list files attached in this session", func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			return execGetAttachedFiles(c.Context, c.App, sessionIDValue(c.SessionID))
		})
	})

	// Bridge any HITL-gated bindings into script_env, pausing via TurnHub.RequestApproval.
	for _, b := range ListHITLBindings(app) {
		binding := b
		regCtx(binding.Name, binding.Doc+" (requires human approval)", func(_ scriptenv.Ctx) scriptenv.Binding {
			return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
				if c.SessionID == nil || *c.SessionID <= 0 {
					return nil, errors.New("HITL bindings require an interactive chat session")
				}
				hub := GetTurnHub(c.App)
				pool, _ := dbPool(c.App)
				approved, err := hub.RequestApproval(c.Context, pool, *c.SessionID, 0, binding.Name, args)
				if err != nil {
					return nil, err
				}
				if !approved {
					return nil, errors.New("action denied by user")
				}
				return binding.Run(c.Context, c.App, c.SessionID, args)
			})
		})
	}
}

func sessionIDValue(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func parseVnodeTargetArg(arg any) (*int64, string, error) {
	switch v := arg.(type) {
	case int64:
		return &v, "", nil
	case float64:
		id := int64(v)
		return &id, "", nil
	case string:
		return nil, v, nil
	default:
		return nil, "", fmt.Errorf("expected string path or integer id, got %T", arg)
	}
}

func resolveScriptVnodeArg(ctx context.Context, app *core.App, arg any) (resInfo struct {
	ID          int64
	Name        string
	SlashPath   string
	IsDirectory bool
}, err error) {
	switch v := arg.(type) {
	case int64:
		info, e := resolveVnode(ctx, app, &v, "")
		return struct {
			ID          int64
			Name        string
			SlashPath   string
			IsDirectory bool
		}{info.ID, info.Name, info.SlashPath, info.IsDirectory}, e
	case float64:
		id := int64(v)
		info, e := resolveVnode(ctx, app, &id, "")
		return struct {
			ID          int64
			Name        string
			SlashPath   string
			IsDirectory bool
		}{info.ID, info.Name, info.SlashPath, info.IsDirectory}, e
	case string:
		info, e := resolveVnode(ctx, app, nil, v)
		return struct {
			ID          int64
			Name        string
			SlashPath   string
			IsDirectory bool
		}{info.ID, info.Name, info.SlashPath, info.IsDirectory}, e
	default:
		return resInfo, fmt.Errorf("expected string path or integer id, got %T", arg)
	}
}

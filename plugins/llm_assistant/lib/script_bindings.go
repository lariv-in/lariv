package lib

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/lariv-in/lariv/core"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// installScriptBindings registers VNode/attachment Lua bindings and HITL-gated
// bindings in script_env.
func installScriptBindings(app *core.App) {
	if regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual"); ok && regCtx != nil {
		installContextualScriptBindings(regCtx)
	}
	if regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl"); ok && regHITL != nil {
		if err := regHITL(scriptenv.HITLBinding{
			Name:   "send_email",
			Doc:    "send_email({ to, cc?, bcc?, reply_to?, subject, body?, html?, attachments? }) -> { sent, from, to, cc, bcc, subject, attachments }  // send SMTP email (to/cc/bcc accept string or string[]; attachments accept VNode IDs or paths); requires human approval",
			Format: formatSendEmailHITL,
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				return execSendEmail(ctx, a, args)
			},
		}); err != nil {
			log.Printf("llm_assistant: register send_email HITL binding: %v", err)
		}
	}
}

func installContextualScriptBindings(regCtx scriptenv.RegisterContextualFunc) {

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

	regCtx("attach_vnode_to_context", "attach_vnode_to_context(path_or_id) -> {id, name, path, file_uri, mime_type} | {id, name, path, file_uri, mime_type, content}  // attach VNode to the current turn's context (inlines UTF-8 text, passes DocumentContent for binary files, and returns Gemini Files API file_uri)", func(_ scriptenv.Ctx) scriptenv.Binding {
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

	regCtx("get_current_user", "get_current_user() -> {id, name, email, phone, role, is_superuser, timezone, last_login_time, created_at, updated_at}  // return current authenticated user details", func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var tc ToolContext
			tc.SessionID = sessionIDValue(c.SessionID)
			if u, ok := usersLib.CurrentUser(c.Context); ok {
				tc.UserID = u.ID
				tc.Role = u.Role
				tc.Superuser = usersLib.IsSuperuser(c.App, u.Role)
			}
			return execGetCurrentUser(c.Context, c.App, tc)
		})
	})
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

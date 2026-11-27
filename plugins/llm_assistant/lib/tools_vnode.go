package lib

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"mime"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
)

func resolveVnode(ctx context.Context, app *core.App, id *int64, slashPath string) (fsLib.NodeInfo, error) {
	if id != nil && *id > 0 {
		info, found, err := fsGetNode(ctx, app, *id)
		if err != nil {
			return fsLib.NodeInfo{}, err
		}
		if !found {
			return fsLib.NodeInfo{}, fmt.Errorf("vnode %d not found", *id)
		}
		return info, nil
	}
	if strings.TrimSpace(slashPath) != "" {
		info, found, err := fsGetByPath(ctx, app, slashPath)
		if err != nil {
			return fsLib.NodeInfo{}, err
		}
		if !found {
			return fsLib.NodeInfo{}, fmt.Errorf("vnode at %q not found", slashPath)
		}
		return info, nil
	}
	return fsLib.NodeInfo{}, errors.New("provide either id or path")
}

func splitDirAndName(slashPath string) ([]string, string, error) {
	cleaned := path.Clean("/" + strings.TrimSpace(slashPath))
	if cleaned == "/" || cleaned == "." {
		return nil, "", errors.New("invalid file path")
	}
	dir, file := path.Split(cleaned)
	if file == "" || file == "." || file == ".." {
		return nil, "", errors.New("invalid filename")
	}
	dir = strings.Trim(dir, "/")
	var segs []string
	if dir != "" {
		segs = strings.Split(dir, "/")
	}
	return segs, file, nil
}

func execReadVnode(ctx context.Context, app *core.App, sessionID int64, id *int64, slashPath string) (map[string]any, error) {
	info, err := resolveVnode(ctx, app, id, slashPath)
	if err != nil {
		return nil, err
	}
	if info.IsDirectory {
		return nil, errors.New("cannot read a directory as text")
	}
	data, _, err := fsOpenNode(ctx, app, info.ID)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, errors.New("file is not valid UTF-8 text; use attach_vnode_to_context for binary/media files")
	}
	sum := sha256.Sum256(data)
	pool, _ := dbPool(app)
	_ = RecordVnodeRead(ctx, pool, sessionID, info.ID, nil, sum[:])
	return map[string]any{
		"id":      info.ID,
		"name":    info.Name,
		"path":    info.SlashPath,
		"content": string(data),
	}, nil
}

func execCreateVnode(ctx context.Context, app *core.App, sessionID, userID int64, slashPath, content string) (map[string]any, error) {
	segs, name, err := splitDirAndName(slashPath)
	if err != nil {
		return nil, err
	}
	var owner *int64
	if userID > 0 {
		owner = &userID
	}
	info, err := fsCreateFileAt(ctx, app, segs, name, []byte(content), owner, nil)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(content))
	pool, _ := dbPool(app)
	_ = RecordVnodeRead(ctx, pool, sessionID, info.ID, nil, sum[:])
	return map[string]any{
		"id":   info.ID,
		"name": info.Name,
		"path": info.SlashPath,
	}, nil
}

func execEditVnode(ctx context.Context, app *core.App, sessionID int64, id *int64, slashPath, oldText, newText string) (map[string]any, error) {
	info, err := resolveVnode(ctx, app, id, slashPath)
	if err != nil {
		return nil, err
	}
	pool, _ := dbPool(app)
	if sessionID > 0 && pool != nil {
		readOK, err := HasReadVnode(ctx, pool, sessionID, info.ID)
		if err != nil {
			return nil, err
		}
		if !readOK {
			return nil, errors.New("read_vnode must be called on this file in the current session before edit_vnode")
		}
	}
	data, _, err := fsOpenNode(ctx, app, info.ID)
	if err != nil {
		return nil, err
	}
	text := string(data)
	if !strings.Contains(text, oldText) {
		return nil, errors.New("old_text not found in file")
	}
	updated := strings.Replace(text, oldText, newText, 1)
	if err := fsReplaceContent(ctx, app, info.ID, []byte(updated)); err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(updated))
	_ = RecordVnodeRead(ctx, pool, sessionID, info.ID, nil, sum[:])
	return map[string]any{
		"id":      info.ID,
		"path":    info.SlashPath,
		"updated": true,
	}, nil
}

func execAttachVnodeToContext(ctx context.Context, app *core.App, id *int64, slashPath string) (map[string]any, error) {
	info, err := resolveVnode(ctx, app, id, slashPath)
	if err != nil {
		return nil, err
	}
	if info.IsDirectory {
		return nil, errors.New("cannot attach a directory")
	}
	data, _, err := fsOpenNode(ctx, app, info.ID)
	if err != nil {
		return nil, err
	}
	mimeType := mime.TypeByExtension(path.Ext(info.Name))
	if mimeType == "" {
		if utf8.Valid(data) {
			mimeType = "text/plain"
		} else {
			mimeType = "application/octet-stream"
		}
	}
	pool, _ := dbPool(app)
	prefs, _ := LoadPreferences(ctx, pool)
	client, err := NewInteractionsClient(ctx, ResolveAPIKey(prefs))
	if err != nil {
		if utf8.Valid(data) {
			return map[string]any{
				"id":      info.ID,
				"name":    info.Name,
				"content": string(data),
			}, nil
		}
		return nil, err
	}
	uploaded, err := EnsureGeminiFile(ctx, pool, client, info.ID, data, mimeType, info.Name)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":        info.ID,
		"name":      info.Name,
		"file_uri":  uploaded.URI,
		"mime_type": uploaded.MimeType,
	}, nil
}

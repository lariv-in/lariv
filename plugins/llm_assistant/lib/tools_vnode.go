package lib

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"crypto/sha256"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	imodels "google.golang.org/genai/interactions/models/interactions"
)

type turnClientContextKey struct{}

func withTurnClient(ctx context.Context, client InteractionsClient) context.Context {
	if client == nil {
		return ctx
	}
	return context.WithValue(ctx, turnClientContextKey{}, client)
}

func turnClientFromContext(ctx context.Context) InteractionsClient {
	if ctx == nil {
		return nil
	}
	c, _ := ctx.Value(turnClientContextKey{}).(InteractionsClient)
	return c
}

type attachedVnodeItem struct {
	subcontent imodels.FunctionResultSubcontent
	part       FunctionResponsePart
}

type attachedFilesCollector struct {
	mu    sync.Mutex
	items []attachedVnodeItem
}

func (c *attachedFilesCollector) Add(sub imodels.FunctionResultSubcontent, part FunctionResponsePart) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.items = append(c.items, attachedVnodeItem{subcontent: sub, part: part})
	c.mu.Unlock()
}

func (c *attachedFilesCollector) Items() []attachedVnodeItem {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) == 0 {
		return nil
	}
	out := make([]attachedVnodeItem, len(c.items))
	copy(out, c.items)
	return out
}

type attachedFilesCollectorKey struct{}

func withAttachedFilesCollector(ctx context.Context, c *attachedFilesCollector) context.Context {
	if c == nil {
		return ctx
	}
	return context.WithValue(ctx, attachedFilesCollectorKey{}, c)
}

func attachedFilesCollectorFromContext(ctx context.Context) *attachedFilesCollector {
	if ctx == nil {
		return nil
	}
	c, _ := ctx.Value(attachedFilesCollectorKey{}).(*attachedFilesCollector)
	return c
}

// detectVnodeMimeType matches RunTurn's MIME detection: extension lookup (stripped
// of parameters) with http.DetectContentType fallback.
func detectVnodeMimeType(name string, data []byte) string {
	mimeType := mime.TypeByExtension(path.Ext(name))
	if media, _, err := mime.ParseMediaType(mimeType); err == nil && media != "" {
		mimeType = media
	}
	if mimeType == "" {
		detected := http.DetectContentType(data)
		if media, _, err := mime.ParseMediaType(detected); err == nil && media != "" {
			mimeType = media
		} else {
			mimeType = detected
		}
	}
	return mimeType
}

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

// splitDirAndName normalizes slashPath relative to "/" and splits it into parent
// directory segments and a validated leaf filename for filesystem.services.create_file_at.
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

// execEditVnode enforces read-before-edit within a session and replaces only the
// first occurrence of oldText in the target VNode.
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
	if int64(len(data)) > MaxUploadBytes {
		return nil, fmt.Errorf("file exceeds %d bytes", MaxUploadBytes)
	}
	mimeType := detectVnodeMimeType(info.Name, data)
	pool, _ := dbPool(app)
	hub := GetTurnHub(app)
	client := turnClientFromContext(ctx)
	var clientErr error
	if client == nil {
		var prefs Preferences
		if hub != nil && pool != nil {
			prefs, _ = hub.GetPreferences(ctx, pool)
		} else {
			prefs, _ = LoadPreferences(ctx, pool)
		}
		apiKey := ResolveAPIKey(prefs)
		if hub != nil {
			client, clientErr = hub.GetClient(ctx, apiKey)
		} else {
			client, clientErr = NewInteractionsClient(ctx, apiKey)
		}
	}

	collector := attachedFilesCollectorFromContext(ctx)
	vid := info.ID
	if utf8.Valid(data) {
		var fileURI string
		finalMime := mimeType
		if client != nil {
			if uploaded, err := EnsureGeminiFile(ctx, pool, client, info.ID, data, mimeType, info.Name); err == nil {
				fileURI = uploaded.URI
				if uploaded.MimeType != "" {
					finalMime = uploaded.MimeType
				}
			}
		}
		if collector != nil {
			txt := fmt.Sprintf("Attached file %s (vnode_id=%d):\n```\n%s\n```", info.SlashPath, info.ID, string(data))
			sub := imodels.NewFunctionResultSubcontent(imodels.TextContent{Text: txt})
			var part FunctionResponsePart
			if fileURI != "" {
				part = FunctionResponsePart{
					Kind: PartKindFileData,
					FileData: &FunctionResponseFileData{
						DisplayName: info.Name,
						FileURI:     fileURI,
						MimeType:    finalMime,
						VNodeID:     &vid,
					},
				}
			} else {
				part = FunctionResponsePart{
					Kind: PartKindInlineData,
					Blob: &FunctionResponseBlob{
						MimeType:    "text/plain",
						Data:        data,
						DisplayName: info.Name,
					},
				}
			}
			collector.Add(sub, part)
		}
		return map[string]any{
			"id":        info.ID,
			"name":      info.Name,
			"path":      info.SlashPath,
			"mime_type": finalMime,
			"file_uri":  fileURI,
			"content":   string(data),
		}, nil
	}

	if client == nil {
		if clientErr != nil {
			return nil, clientErr
		}
		return nil, errors.New("interactions client not available")
	}
	uploaded, err := EnsureGeminiFile(ctx, pool, client, info.ID, data, mimeType, info.Name)
	if err != nil {
		return nil, err
	}
	if collector != nil {
		uri := uploaded.URI
		sub := imodels.NewFunctionResultSubcontent(imodels.DocumentContent{URI: &uri})
		part := FunctionResponsePart{
			Kind: PartKindFileData,
			FileData: &FunctionResponseFileData{
				DisplayName: info.Name,
				FileURI:     uploaded.URI,
				MimeType:    uploaded.MimeType,
				VNodeID:     &vid,
			},
		}
		collector.Add(sub, part)
	}
	return map[string]any{
		"id":        info.ID,
		"name":      info.Name,
		"path":      info.SlashPath,
		"file_uri":  uploaded.URI,
		"mime_type": uploaded.MimeType,
	}, nil
}

func execGetAttachedFiles(ctx context.Context, app *core.App, sessionID int64) ([]map[string]any, error) {
	if sessionID <= 0 {
		return nil, errors.New("session_id is required")
	}
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("database pool not available")
	}
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT vnode_id, COALESCE(display_name, ''), COALESCE(mime_type, '')
		FROM (
			SELECT pid.vnode_id, pid.display_name, pid.mime_type
			FROM `+tablePartInlineData+` pid
			JOIN `+tableMessageParts+` p ON p.id = pid.part_id
			JOIN `+tableSessionMessages+` m ON m.id = p.message_id
			WHERE m.session_id = $1 AND pid.vnode_id IS NOT NULL
			UNION ALL
			SELECT pfd.vnode_id, pfd.display_name, pfd.mime_type
			FROM `+tablePartFileData+` pfd
			JOIN `+tableMessageParts+` p ON p.id = pfd.part_id
			JOIN `+tableSessionMessages+` m ON m.id = p.message_id
			WHERE m.session_id = $1 AND pfd.vnode_id IS NOT NULL
			UNION ALL
			SELECT frfd.vnode_id, frfd.display_name, frfd.mime_type
			FROM `+tablePartFRFileData+` frfd
			JOIN `+tablePartFRParts+` frp ON frp.id = frfd.function_response_part_id
			JOIN `+tablePartFunctionResps+` fr ON fr.id = frp.function_response_id
			JOIN `+tableMessageParts+` p ON p.id = fr.part_id
			JOIN `+tableSessionMessages+` m ON m.id = p.message_id
			WHERE m.session_id = $1 AND frfd.vnode_id IS NOT NULL
		) attached
		ORDER BY vnode_id ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var vnodeID int64
		var name, mimeType string
		if err := rows.Scan(&vnodeID, &name, &mimeType); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"vnode_id":  vnodeID,
			"name":      name,
			"mime_type": mimeType,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out, nil
}

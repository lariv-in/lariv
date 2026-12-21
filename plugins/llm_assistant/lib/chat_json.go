package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const chatExportFormatVersion = 1

// ChatExport is the portable JSON representation of a chat session.
type ChatExport struct {
	Version       int                    `json:"version"`
	ExportedAt    time.Time              `json:"exported_at"`
	Title         string                 `json:"title"`
	ContextTokens int32                  `json:"context_tokens"`
	Messages      []ChatExportMessage    `json:"messages"`
	Compactions   []ChatExportCompaction `json:"compactions,omitempty"`
}

// ChatExportCompaction stores a compaction summary linked to an exported message index.
type ChatExportCompaction struct {
	ThroughMessageIndex int    `json:"through_message_index"`
	Summary             string `json:"summary"`
}

// ChatExportMessage represents one message in an exported chat session.
type ChatExportMessage struct {
	Role          string           `json:"role"`
	InteractionID *string          `json:"interaction_id,omitempty"`
	CreatedAt     time.Time        `json:"created_at,omitempty"`
	Parts         []ChatExportPart `json:"parts"`
}

// ChatExportVideoMetadata stores optional video clipping/sampling metadata.
type ChatExportVideoMetadata struct {
	StartOffset int64    `json:"start_offset"`
	EndOffset   int64    `json:"end_offset"`
	FPS         *float64 `json:"fps,omitempty"`
}

// ChatExportText stores text part content.
type ChatExportText struct {
	Text string `json:"text"`
}

// ChatExportInlineData stores inline binary attachment data.
type ChatExportInlineData struct {
	MimeType    string `json:"mime_type"`
	Data        []byte `json:"data"`
	DisplayName string `json:"display_name,omitempty"`
	VNodeID     *int64 `json:"vnode_id,omitempty"`
}

// ChatExportFileData stores external or cached file reference data.
type ChatExportFileData struct {
	DisplayName string `json:"display_name,omitempty"`
	FileURI     string `json:"file_uri"`
	MimeType    string `json:"mime_type"`
	VNodeID     *int64 `json:"vnode_id,omitempty"`
}

// ChatExportFunctionCall stores a model function call payload.
type ChatExportFunctionCall struct {
	FunctionCallID string         `json:"function_call_id,omitempty"`
	Name           string         `json:"name,omitempty"`
	Args           map[string]any `json:"args,omitempty"`
	WillContinue   *bool          `json:"will_continue,omitempty"`
}

// ChatExportFunctionResponseBlob stores an inline blob nested inside a function response.
type ChatExportFunctionResponseBlob struct {
	MimeType    string `json:"mime_type"`
	Data        []byte `json:"data"`
	DisplayName string `json:"display_name,omitempty"`
}

// ChatExportFunctionResponseFileData stores a file reference nested inside a function response.
type ChatExportFunctionResponseFileData struct {
	FileURI     string `json:"file_uri"`
	MimeType    string `json:"mime_type"`
	DisplayName string `json:"display_name,omitempty"`
	VNodeID     *int64 `json:"vnode_id,omitempty"`
}

// ChatExportFunctionResponsePart stores a nested attachment inside a function response.
type ChatExportFunctionResponsePart struct {
	Kind     PartKind                            `json:"kind"`
	Blob     *ChatExportFunctionResponseBlob     `json:"blob,omitempty"`
	FileData *ChatExportFunctionResponseFileData `json:"file_data,omitempty"`
}

// ChatExportFunctionResponse stores a function response payload.
type ChatExportFunctionResponse struct {
	WillContinue       *bool                            `json:"will_continue,omitempty"`
	Scheduling         string                           `json:"scheduling,omitempty"`
	FunctionResponseID string                           `json:"function_response_id,omitempty"`
	Name               string                           `json:"name"`
	Response           json.RawMessage                  `json:"response,omitempty"`
	Parts              []ChatExportFunctionResponsePart `json:"parts,omitempty"`
}

// ChatExportExecutableCode stores generated executable code.
type ChatExportExecutableCode struct {
	Code             string `json:"code,omitempty"`
	Language         string `json:"language,omitempty"`
	ExecutableCodeID string `json:"executable_code_id,omitempty"`
}

// ChatExportCodeExecutionResult stores the output of executed code.
type ChatExportCodeExecutionResult struct {
	Outcome          string `json:"outcome"`
	Output           string `json:"output,omitempty"`
	ExecutableCodeID string `json:"executable_code_id,omitempty"`
}

// ChatExportToolCall stores a built-in tool call.
type ChatExportToolCall struct {
	ToolCallID string          `json:"tool_call_id,omitempty"`
	ToolType   string          `json:"tool_type,omitempty"`
	Args       json.RawMessage `json:"args,omitempty"`
}

// ChatExportToolResponse stores a built-in tool response.
type ChatExportToolResponse struct {
	ToolCallID string          `json:"tool_call_id,omitempty"`
	ToolType   string          `json:"tool_type,omitempty"`
	Response   json.RawMessage `json:"response,omitempty"`
}

// ChatExportMediaResolution stores media resolution metadata.
type ChatExportMediaResolution struct {
	Level     string `json:"level"`
	NumTokens *int32 `json:"num_tokens,omitempty"`
}

// ChatExportPart represents one typed message part in an exported chat.
type ChatExportPart struct {
	Kind             PartKind                 `json:"kind"`
	Thought          bool                     `json:"thought,omitempty"`
	ThoughtSignature []byte                   `json:"thought_signature,omitempty"`
	VideoMetadata    *ChatExportVideoMetadata `json:"video_metadata,omitempty"`
	PartMetadata     json.RawMessage          `json:"part_metadata,omitempty"`

	Text                *ChatExportText                `json:"text,omitempty"`
	InlineData          *ChatExportInlineData          `json:"inline_data,omitempty"`
	FileData            *ChatExportFileData            `json:"file_data,omitempty"`
	FunctionCall        *ChatExportFunctionCall        `json:"function_call,omitempty"`
	FunctionResponse    *ChatExportFunctionResponse    `json:"function_response,omitempty"`
	ExecutableCode      *ChatExportExecutableCode      `json:"executable_code,omitempty"`
	CodeExecutionResult *ChatExportCodeExecutionResult `json:"code_execution_result,omitempty"`
	ToolCall            *ChatExportToolCall            `json:"tool_call,omitempty"`
	ToolResponse        *ChatExportToolResponse        `json:"tool_response,omitempty"`
	MediaResolution     *ChatExportMediaResolution     `json:"media_resolution,omitempty"`
}

func buildChatExport(sess Session, msgs []MessageWithParts, compactions []SessionCompaction) ChatExport {
	exp := ChatExport{
		Version:       chatExportFormatVersion,
		ExportedAt:    time.Now().UTC(),
		Title:         sess.Title,
		ContextTokens: sess.ContextTokens,
		Messages:      make([]ChatExportMessage, 0, len(msgs)),
	}
	for _, m := range msgs {
		em := ChatExportMessage{
			Role:          m.Message.Role,
			InteractionID: m.Message.InteractionID,
			CreatedAt:     m.Message.CreatedAt,
			Parts:         make([]ChatExportPart, 0, len(m.Parts)),
		}
		for _, p := range m.Parts {
			ep := ChatExportPart{
				Kind:             p.Kind,
				Thought:          p.Thought,
				ThoughtSignature: p.ThoughtSignature,
				PartMetadata:     p.PartMetadata,
			}
			if p.VideoMetadata != nil {
				ep.VideoMetadata = &ChatExportVideoMetadata{
					StartOffset: p.VideoMetadata.StartOffset,
					EndOffset:   p.VideoMetadata.EndOffset,
					FPS:         p.VideoMetadata.FPS,
				}
			}
			if p.Text != nil {
				ep.Text = &ChatExportText{Text: p.Text.Text}
			}
			if p.InlineData != nil {
				ep.InlineData = &ChatExportInlineData{
					MimeType:    p.InlineData.MimeType,
					Data:        p.InlineData.Data,
					DisplayName: p.InlineData.DisplayName,
					VNodeID:     p.InlineData.VNodeID,
				}
			}
			if p.FileData != nil {
				ep.FileData = &ChatExportFileData{
					DisplayName: p.FileData.DisplayName,
					FileURI:     p.FileData.FileURI,
					MimeType:    p.FileData.MimeType,
					VNodeID:     p.FileData.VNodeID,
				}
			}
			if p.FunctionCall != nil {
				ep.FunctionCall = &ChatExportFunctionCall{
					FunctionCallID: p.FunctionCall.FunctionCallID,
					Name:           p.FunctionCall.Name,
					Args:           p.FunctionCall.Args,
					WillContinue:   p.FunctionCall.WillContinue,
				}
			}
			if p.FunctionResponse != nil {
				fr := &ChatExportFunctionResponse{
					WillContinue:       p.FunctionResponse.WillContinue,
					Scheduling:         p.FunctionResponse.Scheduling,
					FunctionResponseID: p.FunctionResponse.FunctionResponseID,
					Name:               p.FunctionResponse.Name,
					Response:           p.FunctionResponse.Response,
				}
				if len(p.FunctionResponse.Parts) > 0 {
					fr.Parts = make([]ChatExportFunctionResponsePart, 0, len(p.FunctionResponse.Parts))
					for _, frp := range p.FunctionResponse.Parts {
						efrp := ChatExportFunctionResponsePart{Kind: frp.Kind}
						if frp.Blob != nil {
							efrp.Blob = &ChatExportFunctionResponseBlob{
								MimeType:    frp.Blob.MimeType,
								Data:        frp.Blob.Data,
								DisplayName: frp.Blob.DisplayName,
							}
						}
						if frp.FileData != nil {
							efrp.FileData = &ChatExportFunctionResponseFileData{
								FileURI:     frp.FileData.FileURI,
								MimeType:    frp.FileData.MimeType,
								DisplayName: frp.FileData.DisplayName,
								VNodeID:     frp.FileData.VNodeID,
							}
						}
						fr.Parts = append(fr.Parts, efrp)
					}
				}
				ep.FunctionResponse = fr
			}
			if p.ExecutableCode != nil {
				ep.ExecutableCode = &ChatExportExecutableCode{
					Code:             p.ExecutableCode.Code,
					Language:         p.ExecutableCode.Language,
					ExecutableCodeID: p.ExecutableCode.ExecutableCodeID,
				}
			}
			if p.CodeExecutionResult != nil {
				ep.CodeExecutionResult = &ChatExportCodeExecutionResult{
					Outcome:          p.CodeExecutionResult.Outcome,
					Output:           p.CodeExecutionResult.Output,
					ExecutableCodeID: p.CodeExecutionResult.ExecutableCodeID,
				}
			}
			if p.ToolCall != nil {
				ep.ToolCall = &ChatExportToolCall{
					ToolCallID: p.ToolCall.ToolCallID,
					ToolType:   p.ToolCall.ToolType,
					Args:       p.ToolCall.Args,
				}
			}
			if p.ToolResponse != nil {
				ep.ToolResponse = &ChatExportToolResponse{
					ToolCallID: p.ToolResponse.ToolCallID,
					ToolType:   p.ToolResponse.ToolType,
					Response:   p.ToolResponse.Response,
				}
			}
			if p.MediaResolution != nil {
				ep.MediaResolution = &ChatExportMediaResolution{
					Level:     p.MediaResolution.Level,
					NumTokens: p.MediaResolution.NumTokens,
				}
			}
			em.Parts = append(em.Parts, ep)
		}
		exp.Messages = append(exp.Messages, em)
	}

	if len(compactions) > 0 && len(msgs) > 0 {
		for _, c := range compactions {
			idx := -1
			for i, m := range msgs {
				if m.Message.ID == c.ThroughMessageID {
					idx = i
					break
				}
				if m.Message.ID < c.ThroughMessageID {
					idx = i
				}
			}
			if idx >= 0 && c.Summary != "" {
				exp.Compactions = append(exp.Compactions, ChatExportCompaction{
					ThroughMessageIndex: idx,
					Summary:             c.Summary,
				})
			}
		}
	}
	return exp
}

func chatExportFilename(sess Session) string {
	raw := strings.ToLower(strings.TrimSpace(sess.Title))
	var b strings.Builder
	prevDash := false
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if b.Len() > 0 && !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = fmt.Sprintf("chat-%d", sess.ID)
	}
	return slug + ".json"
}

func (ep ChatExportPart) toModelPart() SessionMessagePart {
	p := SessionMessagePart{
		Kind:             ep.Kind,
		Thought:          ep.Thought,
		ThoughtSignature: ep.ThoughtSignature,
		PartMetadata:     ep.PartMetadata,
	}
	if ep.VideoMetadata != nil {
		p.VideoMetadata = &VideoMetadata{
			StartOffset: ep.VideoMetadata.StartOffset,
			EndOffset:   ep.VideoMetadata.EndOffset,
			FPS:         ep.VideoMetadata.FPS,
		}
	}
	if ep.Text != nil {
		p.Text = &PartText{Text: ep.Text.Text}
	}
	if ep.InlineData != nil {
		p.InlineData = &PartInlineData{
			MimeType:    ep.InlineData.MimeType,
			Data:        ep.InlineData.Data,
			DisplayName: ep.InlineData.DisplayName,
			VNodeID:     ep.InlineData.VNodeID,
		}
	}
	if ep.FileData != nil {
		p.FileData = &PartFileData{
			DisplayName: ep.FileData.DisplayName,
			FileURI:     ep.FileData.FileURI,
			MimeType:    ep.FileData.MimeType,
			VNodeID:     ep.FileData.VNodeID,
		}
	}
	if ep.FunctionCall != nil {
		p.FunctionCall = &PartFunctionCall{
			FunctionCallID: ep.FunctionCall.FunctionCallID,
			Name:           ep.FunctionCall.Name,
			Args:           ep.FunctionCall.Args,
			WillContinue:   ep.FunctionCall.WillContinue,
		}
	}
	if ep.FunctionResponse != nil {
		fr := &PartFunctionResponse{
			WillContinue:       ep.FunctionResponse.WillContinue,
			Scheduling:         ep.FunctionResponse.Scheduling,
			FunctionResponseID: ep.FunctionResponse.FunctionResponseID,
			Name:               ep.FunctionResponse.Name,
			Response:           ep.FunctionResponse.Response,
		}
		if len(ep.FunctionResponse.Parts) > 0 {
			fr.Parts = make([]FunctionResponsePart, 0, len(ep.FunctionResponse.Parts))
			for _, efrp := range ep.FunctionResponse.Parts {
				frp := FunctionResponsePart{Kind: efrp.Kind}
				if efrp.Blob != nil {
					frp.Blob = &FunctionResponseBlob{
						MimeType:    efrp.Blob.MimeType,
						Data:        efrp.Blob.Data,
						DisplayName: efrp.Blob.DisplayName,
					}
				}
				if efrp.FileData != nil {
					frp.FileData = &FunctionResponseFileData{
						FileURI:     efrp.FileData.FileURI,
						MimeType:    efrp.FileData.MimeType,
						DisplayName: efrp.FileData.DisplayName,
						VNodeID:     efrp.FileData.VNodeID,
					}
				}
				fr.Parts = append(fr.Parts, frp)
			}
		}
		p.FunctionResponse = fr
	}
	if ep.ExecutableCode != nil {
		p.ExecutableCode = &PartExecutableCode{
			Code:             ep.ExecutableCode.Code,
			Language:         ep.ExecutableCode.Language,
			ExecutableCodeID: ep.ExecutableCode.ExecutableCodeID,
		}
	}
	if ep.CodeExecutionResult != nil {
		p.CodeExecutionResult = &PartCodeExecutionResult{
			Outcome:          ep.CodeExecutionResult.Outcome,
			Output:           ep.CodeExecutionResult.Output,
			ExecutableCodeID: ep.CodeExecutionResult.ExecutableCodeID,
		}
	}
	if ep.ToolCall != nil {
		p.ToolCall = &PartToolCall{
			ToolCallID: ep.ToolCall.ToolCallID,
			ToolType:   ep.ToolCall.ToolType,
			Args:       ep.ToolCall.Args,
		}
	}
	if ep.ToolResponse != nil {
		p.ToolResponse = &PartToolResponse{
			ToolCallID: ep.ToolResponse.ToolCallID,
			ToolType:   ep.ToolResponse.ToolType,
			Response:   ep.ToolResponse.Response,
		}
	}
	if ep.MediaResolution != nil {
		p.MediaResolution = &PartMediaResolution{
			Level:     ep.MediaResolution.Level,
			NumTokens: ep.MediaResolution.NumTokens,
		}
	}
	return p
}

func parseChatExport(data []byte) (ChatExport, error) {
	if len(strings.TrimSpace(string(data))) == 0 {
		return ChatExport{}, errors.New("chat JSON file is empty")
	}
	var exp ChatExport
	if err := json.Unmarshal(data, &exp); err != nil {
		return ChatExport{}, fmt.Errorf("invalid chat JSON: %w", err)
	}
	if exp.Version > chatExportFormatVersion {
		return ChatExport{}, fmt.Errorf("unsupported chat export version %d", exp.Version)
	}
	for i, m := range exp.Messages {
		if strings.TrimSpace(m.Role) == "" {
			return ChatExport{}, fmt.Errorf("message %d is missing role", i)
		}
		for j, ep := range m.Parts {
			p := ep.toModelPart()
			kind, err := ClassifyPartKind(p)
			if err != nil {
				return ChatExport{}, fmt.Errorf("message %d part %d: %w", i, j, err)
			}
			if err := validatePartPayload(kind, p); err != nil {
				return ChatExport{}, fmt.Errorf("message %d part %d: %w", i, j, err)
			}
		}
	}
	return exp, nil
}

func validatePartPayload(kind PartKind, p SessionMessagePart) error {
	switch kind {
	case PartKindText:
		return nil
	case PartKindInlineData:
		if p.InlineData == nil {
			return errors.New("missing inline_data payload")
		}
	case PartKindFileData:
		if p.FileData == nil {
			return errors.New("missing file_data payload")
		}
	case PartKindFunctionCall:
		if p.FunctionCall == nil {
			return errors.New("missing function_call payload")
		}
	case PartKindFunctionResponse:
		if p.FunctionResponse == nil {
			return errors.New("missing function_response payload")
		}
		for _, frp := range p.FunctionResponse.Parts {
			switch frp.Kind {
			case "":
				if frp.Blob == nil && frp.FileData == nil {
					return errors.New("unknown function response part kind")
				}
			case PartKindInlineData:
				if frp.Blob == nil {
					return errors.New("missing function response blob payload")
				}
			case PartKindFileData:
				if frp.FileData == nil {
					return errors.New("missing function response file_data payload")
				}
			default:
				return fmt.Errorf("unsupported function response part kind %q", frp.Kind)
			}
		}
	case PartKindExecutableCode:
		if p.ExecutableCode == nil {
			return errors.New("missing executable_code payload")
		}
	case PartKindCodeExecutionResult:
		if p.CodeExecutionResult == nil {
			return errors.New("missing code_execution_result payload")
		}
	case PartKindToolCall:
		if p.ToolCall == nil {
			return errors.New("missing tool_call payload")
		}
	case PartKindToolResponse:
		if p.ToolResponse == nil {
			return errors.New("missing tool_response payload")
		}
	case PartKindMediaResolution:
		if p.MediaResolution == nil {
			return errors.New("missing media_resolution payload")
		}
	default:
		return fmt.Errorf("unknown session message part kind %q", kind)
	}
	return nil
}

// ExportChatJSON serializes a session, its full messages/parts, and compactions to JSON.
func ExportChatJSON(ctx context.Context, pool *pgxpool.Pool, sessionID, userID int64, superuser bool) ([]byte, string, bool, error) {
	sess, found, err := GetSession(ctx, pool, sessionID, userID, superuser)
	if err != nil {
		return nil, "", false, err
	}
	if !found {
		return nil, "", false, nil
	}
	msgs, err := LoadSessionMessages(ctx, pool, sessionID)
	if err != nil {
		return nil, "", false, err
	}
	var compactions []SessionCompaction
	rows, err := pool.Query(ctx, `
		SELECT id, created_at, updated_at, session_id, through_message_id, summary
		FROM `+tableCompactions+`
		WHERE session_id = $1
		ORDER BY id ASC
	`, sessionID)
	if err != nil {
		return nil, "", false, err
	}
	defer rows.Close()
	for rows.Next() {
		var c SessionCompaction
		if err := rows.Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt, &c.SessionID, &c.ThroughMessageID, &c.Summary); err != nil {
			return nil, "", false, err
		}
		compactions = append(compactions, c)
	}
	if err := rows.Err(); err != nil {
		return nil, "", false, err
	}
	exp := buildChatExport(sess, msgs, compactions)
	data, err := json.MarshalIndent(exp, "", "  ")
	if err != nil {
		return nil, "", false, err
	}
	return data, chatExportFilename(sess), true, nil
}

// ImportChatJSON creates a new session owned by userID from an exported chat JSON payload.
func ImportChatJSON(ctx context.Context, pool *pgxpool.Pool, userID int64, data []byte) (Session, error) {
	exp, err := parseChatExport(data)
	if err != nil {
		return Session{}, err
	}
	return importChatExport(ctx, pool, userID, exp)
}

func importChatExport(ctx context.Context, pool *pgxpool.Pool, userID int64, exp ChatExport) (Session, error) {
	if pool == nil {
		return Session{}, errors.New("database pool not available")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback(ctx)

	var sess Session
	if err := tx.QueryRow(ctx, `
		INSERT INTO `+tableSessions+` (user_id, title, context_tokens)
		VALUES ($1, $2, $3)
		RETURNING id, created_at, updated_at, title, user_id, context_tokens
	`, userID, strings.TrimSpace(stripNUL(exp.Title)), exp.ContextTokens).Scan(
		&sess.ID, &sess.CreatedAt, &sess.UpdatedAt, &sess.Title, &sess.UserID, &sess.ContextTokens,
	); err != nil {
		return Session{}, err
	}

	// Collect referenced vnode IDs so dangling IDs from other deployments become NULL.
	vnodeSet := map[int64]bool{}
	for _, em := range exp.Messages {
		for _, ep := range em.Parts {
			if ep.InlineData != nil && ep.InlineData.VNodeID != nil && *ep.InlineData.VNodeID > 0 {
				vnodeSet[*ep.InlineData.VNodeID] = false
			}
			if ep.FileData != nil && ep.FileData.VNodeID != nil && *ep.FileData.VNodeID > 0 {
				vnodeSet[*ep.FileData.VNodeID] = false
			}
			if ep.FunctionResponse != nil {
				for _, frp := range ep.FunctionResponse.Parts {
					if frp.FileData != nil && frp.FileData.VNodeID != nil && *frp.FileData.VNodeID > 0 {
						vnodeSet[*frp.FileData.VNodeID] = false
					}
				}
			}
		}
	}
	if len(vnodeSet) > 0 {
		ids := make([]int64, 0, len(vnodeSet))
		for id := range vnodeSet {
			ids = append(ids, id)
		}
		rows, err := tx.Query(ctx, `SELECT id FROM filesystem.filesystem_nodes WHERE id = ANY($1)`, ids)
		if err != nil {
			return Session{}, err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return Session{}, err
			}
			vnodeSet[id] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return Session{}, err
		}
		rows.Close()
	}
	filterVNode := func(id *int64) *int64 {
		if id == nil || *id <= 0 {
			return nil
		}
		if !vnodeSet[*id] {
			return nil
		}
		v := *id
		return &v
	}

	msgIDs := make([]int64, len(exp.Messages))
	for i, em := range exp.Messages {
		var interactionID *string
		if em.InteractionID != nil && *em.InteractionID != "" {
			v := stripNUL(*em.InteractionID)
			interactionID = &v
		}
		var msgID int64
		if !em.CreatedAt.IsZero() {
			err = tx.QueryRow(ctx, `
				INSERT INTO `+tableSessionMessages+` (session_id, role, interaction_id, created_at)
				VALUES ($1, $2, $3, $4)
				RETURNING id
			`, sess.ID, stripNUL(em.Role), interactionID, em.CreatedAt).Scan(&msgID)
		} else {
			err = tx.QueryRow(ctx, `
				INSERT INTO `+tableSessionMessages+` (session_id, role, interaction_id)
				VALUES ($1, $2, $3)
				RETURNING id
			`, sess.ID, stripNUL(em.Role), interactionID).Scan(&msgID)
		}
		if err != nil {
			return Session{}, err
		}
		msgIDs[i] = msgID

		for j, ep := range em.Parts {
			p := ep.toModelPart()
			if p.InlineData != nil {
				p.InlineData.VNodeID = filterVNode(p.InlineData.VNodeID)
			}
			if p.FileData != nil {
				p.FileData.VNodeID = filterVNode(p.FileData.VNodeID)
			}
			if p.FunctionResponse != nil {
				for k := range p.FunctionResponse.Parts {
					if p.FunctionResponse.Parts[k].FileData != nil {
						p.FunctionResponse.Parts[k].FileData.VNodeID = filterVNode(p.FunctionResponse.Parts[k].FileData.VNodeID)
					}
				}
			}

			kind, err := ClassifyPartKind(p)
			if err != nil {
				return Session{}, err
			}

			var vmID *int64
			if p.VideoMetadata != nil {
				var id int64
				if err := tx.QueryRow(ctx, `
					INSERT INTO `+tableVideoMetadata+` (start_offset, end_offset, fps)
					VALUES ($1, $2, $3)
					RETURNING id
				`, p.VideoMetadata.StartOffset, p.VideoMetadata.EndOffset, p.VideoMetadata.FPS).Scan(&id); err != nil {
					return Session{}, err
				}
				vmID = &id
			}

			thought := p.Thought || len(p.ThoughtSignature) > 0
			var thoughtSig []byte
			if len(p.ThoughtSignature) > 0 {
				thoughtSig = p.ThoughtSignature
			}

			var partID int64
			if err := tx.QueryRow(ctx, `
				INSERT INTO `+tableMessageParts+` (message_id, part_order, kind, thought, thought_signature, video_metadata_id, part_metadata)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
				RETURNING id
			`, msgID, j, string(kind), thought, thoughtSig, vmID, sanitizeJSONB(p.PartMetadata)).Scan(&partID); err != nil {
				return Session{}, err
			}
			if err := savePartPayload(ctx, tx, partID, kind, p); err != nil {
				return Session{}, err
			}
		}
	}

	for _, c := range exp.Compactions {
		if c.ThroughMessageIndex < 0 || c.ThroughMessageIndex >= len(msgIDs) {
			continue
		}
		summary := strings.TrimSpace(stripNUL(c.Summary))
		if summary == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO `+tableCompactions+` (session_id, through_message_id, summary)
			VALUES ($1, $2, $3)
		`, sess.ID, msgIDs[c.ThroughMessageIndex], summary); err != nil {
			return Session{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Session{}, err
	}
	return sess, nil
}

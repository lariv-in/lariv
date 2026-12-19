package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CreateSession inserts a new chat session for userID.
func CreateSession(ctx context.Context, pool *pgxpool.Pool, userID int64, title string) (Session, error) {
	if pool == nil {
		return Session{}, errors.New("database pool not available")
	}
	var s Session
	err := pool.QueryRow(ctx, `
		INSERT INTO `+tableSessions+` (user_id, title)
		VALUES ($1, $2)
		RETURNING id, created_at, updated_at, title, user_id, context_tokens
	`, userID, strings.TrimSpace(title)).Scan(
		&s.ID, &s.CreatedAt, &s.UpdatedAt, &s.Title, &s.UserID, &s.ContextTokens,
	)
	return s, err
}

// GetSession loads a session by ID, verifying ownership unless superuser is true.
func GetSession(ctx context.Context, pool *pgxpool.Pool, id, userID int64, superuser bool) (Session, bool, error) {
	if pool == nil {
		return Session{}, false, errors.New("database pool not available")
	}
	var s Session
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, title, user_id, context_tokens
		FROM `+tableSessions+` WHERE id = $1
	`, id).Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt, &s.Title, &s.UserID, &s.ContextTokens)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	if !superuser && s.UserID != userID {
		return Session{}, false, nil
	}
	return s, true, nil
}

// UpdateSessionTitle overwrites a session's title and bumps updated_at.
func UpdateSessionTitle(ctx context.Context, pool *pgxpool.Pool, id int64, title string) error {
	if pool == nil {
		return nil
	}
	_, err := pool.Exec(ctx, `
		UPDATE `+tableSessions+` SET title = $2, updated_at = now() WHERE id = $1
	`, id, title)
	return err
}

// UpdateSessionContextTokens updates context_tokens on a session.
func UpdateSessionContextTokens(ctx context.Context, pool *pgxpool.Pool, id int64, tokens int32) error {
	if pool == nil {
		return nil
	}
	_, err := pool.Exec(ctx, `
		UPDATE `+tableSessions+` SET context_tokens = $2, updated_at = now() WHERE id = $1
	`, id, tokens)
	return err
}

// ListRecentSessions returns the most recent sessions for userID.
func ListRecentSessions(ctx context.Context, pool *pgxpool.Pool, userID int64, limit int) ([]Session, error) {
	if pool == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 30
	}
	rows, err := pool.Query(ctx, `
		SELECT id, created_at, updated_at, title, user_id, context_tokens
		FROM `+tableSessions+`
		WHERE user_id = $1
		ORDER BY updated_at DESC, id DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var s Session
		if err := rows.Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt, &s.Title, &s.UserID, &s.ContextTokens); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// DeleteSession deletes a session owned by userID (or any if superuser).
func DeleteSession(ctx context.Context, pool *pgxpool.Pool, id, userID int64, superuser bool) error {
	if pool == nil {
		return errors.New("database pool not available")
	}
	if superuser {
		_, err := pool.Exec(ctx, `DELETE FROM `+tableSessions+` WHERE id = $1`, id)
		return err
	}
	_, err := pool.Exec(ctx, `DELETE FROM `+tableSessions+` WHERE id = $1 AND user_id = $2`, id, userID)
	return err
}

// MessageWithParts bundles a SessionMessage with its ordered parts.
type MessageWithParts struct {
	Message SessionMessage
	Parts   []SessionMessagePart
}

// stripNUL removes raw NUL bytes because PostgreSQL text columns reject 0x00.
func stripNUL(s string) string {
	return strings.ReplaceAll(s, "\x00", "")
}

func nullableStr(s string) *string {
	if s == "" {
		return nil
	}
	v := stripNUL(s)
	return &v
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func positiveID(p *int64) *int64 {
	if p == nil || *p <= 0 {
		return nil
	}
	v := *p
	return &v
}

// sanitizeJSONB strips \u0000 escapes and raw NUL bytes rejected by PostgreSQL jsonb.
func sanitizeJSONB(raw json.RawMessage) any {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	cleaned := bytes.ReplaceAll(trimmed, []byte(`\u0000`), nil)
	cleaned = bytes.ReplaceAll(cleaned, []byte{0}, nil)
	return cleaned
}

// AppendMessage inserts a SessionMessage and its ordered normalized parts in a transaction.
func AppendMessage(ctx context.Context, pool *pgxpool.Pool, sessionID int64, role string, interactionID *string, parts []SessionMessagePart) (SessionMessage, error) {
	if pool == nil {
		return SessionMessage{}, errors.New("database pool not available")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return SessionMessage{}, err
	}
	defer tx.Rollback(ctx)

	var msg SessionMessage
	err = tx.QueryRow(ctx, `
		INSERT INTO `+tableSessionMessages+` (session_id, role, interaction_id)
		VALUES ($1, $2, $3)
		RETURNING id, created_at, updated_at, session_id, role, interaction_id
	`, sessionID, role, interactionID).Scan(
		&msg.ID, &msg.CreatedAt, &msg.UpdatedAt, &msg.SessionID, &msg.Role, &msg.InteractionID,
	)
	if err != nil {
		return SessionMessage{}, err
	}

	for i, p := range parts {
		kind, err := ClassifyPartKind(p)
		if err != nil {
			return SessionMessage{}, err
		}

		var vmID *int64
		if p.VideoMetadata != nil {
			var id int64
			if err := tx.QueryRow(ctx, `
				INSERT INTO `+tableVideoMetadata+` (start_offset, end_offset, fps)
				VALUES ($1, $2, $3)
				RETURNING id
			`, p.VideoMetadata.StartOffset, p.VideoMetadata.EndOffset, p.VideoMetadata.FPS).Scan(&id); err != nil {
				return SessionMessage{}, err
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
		`, msg.ID, i, string(kind), thought, thoughtSig, vmID, sanitizeJSONB(p.PartMetadata)).Scan(&partID); err != nil {
			return SessionMessage{}, err
		}

		if err := savePartPayload(ctx, tx, partID, kind, p); err != nil {
			return SessionMessage{}, err
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE `+tableSessions+` SET updated_at = now() WHERE id = $1`, sessionID); err != nil {
		return SessionMessage{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return SessionMessage{}, err
	}
	return msg, nil
}

func savePartPayload(ctx context.Context, tx pgx.Tx, partID int64, kind PartKind, p SessionMessagePart) error {
	switch kind {
	case PartKindText:
		var text string
		if p.Text != nil {
			text = stripNUL(p.Text.Text)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO `+tablePartTexts+` (part_id, text)
			VALUES ($1, $2)
		`, partID, text)
		return err

	case PartKindInlineData:
		if p.InlineData == nil {
			return errors.New("missing inline_data payload")
		}
		data := p.InlineData.Data
		if data == nil {
			data = []byte{}
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO `+tablePartInlineData+` (part_id, mime_type, data, display_name, vnode_id)
			VALUES ($1, $2, $3, $4, $5)
		`, partID, p.InlineData.MimeType, data, nullableStr(p.InlineData.DisplayName), positiveID(p.InlineData.VNodeID))
		return err

	case PartKindFileData:
		if p.FileData == nil {
			return errors.New("missing file_data payload")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO `+tablePartFileData+` (part_id, display_name, file_uri, mime_type, vnode_id)
			VALUES ($1, $2, $3, $4, $5)
		`, partID, nullableStr(p.FileData.DisplayName), p.FileData.FileURI, p.FileData.MimeType, positiveID(p.FileData.VNodeID))
		return err

	case PartKindFunctionCall:
		if p.FunctionCall == nil {
			return errors.New("missing function_call payload")
		}
		var argsJSON any
		if p.FunctionCall.Args != nil {
			b, err := json.Marshal(p.FunctionCall.Args)
			if err != nil {
				return err
			}
			argsJSON = sanitizeJSONB(b)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO `+tablePartFunctionCalls+` (part_id, function_call_id, name, args, will_continue)
			VALUES ($1, $2, $3, $4, $5)
		`, partID, nullableStr(p.FunctionCall.FunctionCallID), nullableStr(p.FunctionCall.Name), argsJSON, p.FunctionCall.WillContinue)
		return err

	case PartKindFunctionResponse:
		if p.FunctionResponse == nil {
			return errors.New("missing function_response payload")
		}
		scheduling := p.FunctionResponse.Scheduling
		if scheduling == "" {
			scheduling = "WHEN_IDLE"
		}
		var frID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO `+tablePartFunctionResps+` (part_id, will_continue, scheduling, function_response_id, name, response)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id
		`, partID, p.FunctionResponse.WillContinue, scheduling, nullableStr(p.FunctionResponse.FunctionResponseID), stripNUL(p.FunctionResponse.Name), sanitizeJSONB(p.FunctionResponse.Response)).Scan(&frID); err != nil {
			return err
		}
		for _, frp := range p.FunctionResponse.Parts {
			if err := saveFRPart(ctx, tx, frID, frp); err != nil {
				return err
			}
		}
		return nil

	case PartKindExecutableCode:
		if p.ExecutableCode == nil {
			return errors.New("missing executable_code payload")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO `+tablePartExecutableCodes+` (part_id, code, language, executable_code_id)
			VALUES ($1, $2, $3, $4)
		`, partID, nullableStr(p.ExecutableCode.Code), nullableStr(p.ExecutableCode.Language), nullableStr(p.ExecutableCode.ExecutableCodeID))
		return err

	case PartKindCodeExecutionResult:
		if p.CodeExecutionResult == nil {
			return errors.New("missing code_execution_result payload")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO `+tablePartCodeExecResults+` (part_id, outcome, output, executable_code_id)
			VALUES ($1, $2, $3, $4)
		`, partID, stripNUL(p.CodeExecutionResult.Outcome), nullableStr(p.CodeExecutionResult.Output), nullableStr(p.CodeExecutionResult.ExecutableCodeID))
		return err

	case PartKindToolCall:
		if p.ToolCall == nil {
			return errors.New("missing tool_call payload")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO `+tablePartToolCalls+` (part_id, tool_call_id, tool_type, args)
			VALUES ($1, $2, $3, $4)
		`, partID, nullableStr(p.ToolCall.ToolCallID), nullableStr(p.ToolCall.ToolType), sanitizeJSONB(p.ToolCall.Args))
		return err

	case PartKindToolResponse:
		if p.ToolResponse == nil {
			return errors.New("missing tool_response payload")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO `+tablePartToolResponses+` (part_id, tool_call_id, tool_type, response)
			VALUES ($1, $2, $3, $4)
		`, partID, nullableStr(p.ToolResponse.ToolCallID), nullableStr(p.ToolResponse.ToolType), sanitizeJSONB(p.ToolResponse.Response))
		return err

	case PartKindMediaResolution:
		if p.MediaResolution == nil {
			return errors.New("missing media_resolution payload")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO `+tablePartMediaRes+` (part_id, level, num_tokens)
			VALUES ($1, $2, $3)
		`, partID, stripNUL(p.MediaResolution.Level), p.MediaResolution.NumTokens)
		return err

	default:
		return fmt.Errorf("unknown session message part kind %q", kind)
	}
}

func saveFRPart(ctx context.Context, tx pgx.Tx, frID int64, frp FunctionResponsePart) error {
	kind := frp.Kind
	if kind == "" {
		switch {
		case frp.Blob != nil:
			kind = PartKindInlineData
		case frp.FileData != nil:
			kind = PartKindFileData
		default:
			return errors.New("unknown function response part kind")
		}
	}
	var frpID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO `+tablePartFRParts+` (function_response_id, kind)
		VALUES ($1, $2)
		RETURNING id
	`, frID, string(kind)).Scan(&frpID); err != nil {
		return err
	}
	switch kind {
	case PartKindInlineData:
		if frp.Blob == nil {
			return errors.New("missing function response blob payload")
		}
		data := frp.Blob.Data
		if data == nil {
			data = []byte{}
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO `+tablePartFRBlobs+` (function_response_part_id, mime_type, data, display_name)
			VALUES ($1, $2, $3, $4)
		`, frpID, frp.Blob.MimeType, data, nullableStr(frp.Blob.DisplayName))
		return err
	case PartKindFileData:
		if frp.FileData == nil {
			return errors.New("missing function response file_data payload")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO `+tablePartFRFileData+` (function_response_part_id, file_uri, mime_type, display_name, vnode_id)
			VALUES ($1, $2, $3, $4, $5)
		`, frpID, frp.FileData.FileURI, frp.FileData.MimeType, nullableStr(frp.FileData.DisplayName), positiveID(frp.FileData.VNodeID))
		return err
	default:
		return fmt.Errorf("unsupported function response part kind %q", kind)
	}
}

type partLoc struct {
	msgIdx  int
	partIdx int
}

// LoadSessionWithMessages loads the session and its ordered messages + parts for history display in a single SQL query.
func LoadSessionWithMessages(ctx context.Context, pool *pgxpool.Pool, sessionID, userID int64, superuser bool) (Session, []MessageWithParts, bool, error) {
	if pool == nil {
		return Session{}, nil, false, errors.New("database pool not available")
	}
	rows, err := pool.Query(ctx, `
		SELECT
			s.id, s.created_at, s.updated_at, s.title, s.user_id, s.context_tokens,
			m.id, m.role,
			p.id, p.kind, p.thought, p.thought_signature,
			pt.text,
			pid.display_name, pid.mime_type, pid.vnode_id,
			pfd.display_name, pfd.file_uri, pfd.mime_type, pfd.vnode_id,
			pfc.function_call_id, pfc.name, pfc.args,
			pfr.function_response_id, pfr.name, pfr.response
		FROM `+tableSessions+` s
		LEFT JOIN `+tableSessionMessages+` m ON m.session_id = s.id
		LEFT JOIN `+tableMessageParts+` p ON p.message_id = m.id
		LEFT JOIN `+tablePartTexts+` pt ON pt.part_id = p.id
		LEFT JOIN `+tablePartInlineData+` pid ON pid.part_id = p.id
		LEFT JOIN `+tablePartFileData+` pfd ON pfd.part_id = p.id
		LEFT JOIN `+tablePartFunctionCalls+` pfc ON pfc.part_id = p.id
		LEFT JOIN `+tablePartFunctionResps+` pfr ON pfr.part_id = p.id
		WHERE s.id = $1 AND ($2 OR s.user_id = $3)
		ORDER BY m.id ASC, p.part_order ASC, p.id ASC
	`, sessionID, superuser, userID)
	if err != nil {
		return Session{}, nil, false, err
	}
	defer rows.Close()

	var sess Session
	var found bool
	var msgs []MessageWithParts
	byMsgID := map[int64]int{}

	for rows.Next() {
		var (
			msgID, partID            *int64
			msgRole, partKind        *string
			partThought              *bool
			partThoughtSig           []byte
			ptText                   *string
			pidDisp, pidMime         *string
			pidVNode                 *int64
			pfdDisp, pfdURI, pfdMime *string
			pfdVNode                 *int64
			pfcID, pfcName           *string
			pfcArgs                  []byte
			pfrID, pfrName           *string
			pfrResp                  []byte
		)
		if err := rows.Scan(
			&sess.ID, &sess.CreatedAt, &sess.UpdatedAt, &sess.Title, &sess.UserID, &sess.ContextTokens,
			&msgID, &msgRole,
			&partID, &partKind, &partThought, &partThoughtSig,
			&ptText,
			&pidDisp, &pidMime, &pidVNode,
			&pfdDisp, &pfdURI, &pfdMime, &pfdVNode,
			&pfcID, &pfcName, &pfcArgs,
			&pfrID, &pfrName, &pfrResp,
		); err != nil {
			return Session{}, nil, false, err
		}
		found = true
		if msgID == nil {
			continue
		}
		idx, ok := byMsgID[*msgID]
		if !ok {
			idx = len(msgs)
			byMsgID[*msgID] = idx
			msgs = append(msgs, MessageWithParts{
				Message: SessionMessage{
					ID:        *msgID,
					SessionID: sess.ID,
					Role:      derefStr(msgRole),
				},
			})
		}
		if partID == nil || partKind == nil {
			continue
		}
		p := SessionMessagePart{
			ID:        *partID,
			MessageID: *msgID,
			Kind:      PartKind(*partKind),
			Thought:   (partThought != nil && *partThought) || len(partThoughtSig) > 0,
		}
		switch p.Kind {
		case PartKindText:
			if ptText != nil {
				p.Text = &PartText{PartID: p.ID, Text: *ptText}
			}
		case PartKindInlineData:
			p.InlineData = &PartInlineData{
				PartID:      p.ID,
				DisplayName: derefStr(pidDisp),
				MimeType:    derefStr(pidMime),
				VNodeID:     pidVNode,
			}
		case PartKindFileData:
			p.FileData = &PartFileData{
				PartID:      p.ID,
				DisplayName: derefStr(pfdDisp),
				FileURI:     derefStr(pfdURI),
				MimeType:    derefStr(pfdMime),
				VNodeID:     pfdVNode,
			}
		case PartKindFunctionCall:
			var args map[string]any
			if len(pfcArgs) > 0 {
				_ = json.Unmarshal(pfcArgs, &args)
			}
			p.FunctionCall = &PartFunctionCall{
				PartID:         p.ID,
				FunctionCallID: derefStr(pfcID),
				Name:           derefStr(pfcName),
				Args:           args,
			}
		case PartKindFunctionResponse:
			var resp json.RawMessage
			if len(pfrResp) > 0 {
				resp = json.RawMessage(pfrResp)
			}
			p.FunctionResponse = &PartFunctionResponse{
				PartID:             p.ID,
				FunctionResponseID: derefStr(pfrID),
				Name:               derefStr(pfrName),
				Response:           resp,
			}
		}
		msgs[idx].Parts = append(msgs[idx].Parts, p)
	}
	if err := rows.Err(); err != nil {
		return Session{}, nil, false, err
	}
	return sess, msgs, found, nil
}

// LoadSessionMessages returns all messages and normalized parts for sessionID in chronological order.
func LoadSessionMessages(ctx context.Context, pool *pgxpool.Pool, sessionID int64) ([]MessageWithParts, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT id, created_at, updated_at, session_id, role, interaction_id
		FROM `+tableSessionMessages+`
		WHERE session_id = $1
		ORDER BY id ASC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []MessageWithParts
	byMsgID := map[int64]int{}
	for rows.Next() {
		var m SessionMessage
		if err := rows.Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt, &m.SessionID, &m.Role, &m.InteractionID); err != nil {
			return nil, err
		}
		byMsgID[m.ID] = len(msgs)
		msgs = append(msgs, MessageWithParts{Message: m})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(msgs) == 0 {
		return msgs, nil
	}

	prows, err := pool.Query(ctx, `
		SELECT p.id, p.created_at, p.updated_at, p.message_id, p.part_order, p.kind,
		       p.thought, p.thought_signature, p.video_metadata_id, p.part_metadata
		FROM `+tableMessageParts+` p
		JOIN `+tableSessionMessages+` m ON m.id = p.message_id
		WHERE m.session_id = $1
		ORDER BY p.message_id ASC, p.part_order ASC, p.id ASC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer prows.Close()

	locs := map[int64]partLoc{}
	idsByKind := map[PartKind][]int64{}
	var vmIDs []int64
	vmByPart := map[int64][]int64{} // video_metadata_id -> []part_id

	for prows.Next() {
		var p SessionMessagePart
		var kind string
		var meta []byte
		if err := prows.Scan(
			&p.ID, &p.CreatedAt, &p.UpdatedAt, &p.MessageID, &p.PartOrder, &kind,
			&p.Thought, &p.ThoughtSignature, &p.VideoMetadataID, &meta,
		); err != nil {
			return nil, err
		}
		p.Kind = PartKind(kind)
		if len(p.ThoughtSignature) > 0 {
			p.Thought = true
		}
		if len(meta) > 0 {
			p.PartMetadata = json.RawMessage(meta)
		}
		msgIdx, ok := byMsgID[p.MessageID]
		if !ok {
			continue
		}
		partIdx := len(msgs[msgIdx].Parts)
		msgs[msgIdx].Parts = append(msgs[msgIdx].Parts, p)
		locs[p.ID] = partLoc{msgIdx: msgIdx, partIdx: partIdx}
		idsByKind[p.Kind] = append(idsByKind[p.Kind], p.ID)
		if p.VideoMetadataID != nil {
			if _, seen := vmByPart[*p.VideoMetadataID]; !seen {
				vmIDs = append(vmIDs, *p.VideoMetadataID)
			}
			vmByPart[*p.VideoMetadataID] = append(vmByPart[*p.VideoMetadataID], p.ID)
		}
	}
	if err := prows.Err(); err != nil {
		return nil, err
	}

	partAt := func(partID int64) *SessionMessagePart {
		loc, ok := locs[partID]
		if !ok {
			return nil
		}
		return &msgs[loc.msgIdx].Parts[loc.partIdx]
	}

	if len(vmIDs) > 0 {
		r, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, start_offset, end_offset, fps
			FROM `+tableVideoMetadata+`
			WHERE id = ANY($1)
		`, vmIDs)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var vm VideoMetadata
			if err := r.Scan(&vm.ID, &vm.CreatedAt, &vm.UpdatedAt, &vm.StartOffset, &vm.EndOffset, &vm.FPS); err != nil {
				r.Close()
				return nil, err
			}
			for _, pid := range vmByPart[vm.ID] {
				if p := partAt(pid); p != nil {
					vmCopy := vm
					p.VideoMetadata = &vmCopy
				}
			}
		}
		if err := r.Err(); err != nil {
			r.Close()
			return nil, err
		}
		r.Close()
	}

	if ids := idsByKind[PartKindText]; len(ids) > 0 {
		r, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, part_id, text
			FROM `+tablePartTexts+`
			WHERE part_id = ANY($1)
		`, ids)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var row PartText
			if err := r.Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.PartID, &row.Text); err != nil {
				r.Close()
				return nil, err
			}
			if p := partAt(row.PartID); p != nil {
				p.Text = &row
			}
		}
		if err := r.Err(); err != nil {
			r.Close()
			return nil, err
		}
		r.Close()
	}

	if ids := idsByKind[PartKindInlineData]; len(ids) > 0 {
		r, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, part_id, mime_type, data, display_name, vnode_id
			FROM `+tablePartInlineData+`
			WHERE part_id = ANY($1)
		`, ids)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var row PartInlineData
			var disp *string
			if err := r.Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.PartID, &row.MimeType, &row.Data, &disp, &row.VNodeID); err != nil {
				r.Close()
				return nil, err
			}
			row.DisplayName = derefStr(disp)
			if p := partAt(row.PartID); p != nil {
				p.InlineData = &row
			}
		}
		if err := r.Err(); err != nil {
			r.Close()
			return nil, err
		}
		r.Close()
	}

	if ids := idsByKind[PartKindFileData]; len(ids) > 0 {
		r, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, part_id, display_name, file_uri, mime_type, vnode_id
			FROM `+tablePartFileData+`
			WHERE part_id = ANY($1)
		`, ids)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var row PartFileData
			var disp *string
			if err := r.Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.PartID, &disp, &row.FileURI, &row.MimeType, &row.VNodeID); err != nil {
				r.Close()
				return nil, err
			}
			row.DisplayName = derefStr(disp)
			if p := partAt(row.PartID); p != nil {
				p.FileData = &row
			}
		}
		if err := r.Err(); err != nil {
			r.Close()
			return nil, err
		}
		r.Close()
	}

	if ids := idsByKind[PartKindFunctionCall]; len(ids) > 0 {
		r, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, part_id, function_call_id, name, args, will_continue
			FROM `+tablePartFunctionCalls+`
			WHERE part_id = ANY($1)
		`, ids)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var row PartFunctionCall
			var fcID, name *string
			var argsRaw []byte
			if err := r.Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.PartID, &fcID, &name, &argsRaw, &row.WillContinue); err != nil {
				r.Close()
				return nil, err
			}
			row.FunctionCallID = derefStr(fcID)
			row.Name = derefStr(name)
			if len(argsRaw) > 0 {
				var args map[string]any
				if json.Unmarshal(argsRaw, &args) == nil {
					row.Args = args
				}
			}
			if p := partAt(row.PartID); p != nil {
				p.FunctionCall = &row
			}
		}
		if err := r.Err(); err != nil {
			r.Close()
			return nil, err
		}
		r.Close()
	}

	if ids := idsByKind[PartKindFunctionResponse]; len(ids) > 0 {
		r, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, part_id, will_continue, scheduling, function_response_id, name, response
			FROM `+tablePartFunctionResps+`
			WHERE part_id = ANY($1)
		`, ids)
		if err != nil {
			return nil, err
		}
		frByID := map[int64]*PartFunctionResponse{}
		var frIDs []int64
		for r.Next() {
			var row PartFunctionResponse
			var sched, frCallID *string
			var respRaw []byte
			if err := r.Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.PartID, &row.WillContinue, &sched, &frCallID, &row.Name, &respRaw); err != nil {
				r.Close()
				return nil, err
			}
			row.Scheduling = derefStr(sched)
			if row.Scheduling == "" {
				row.Scheduling = "WHEN_IDLE"
			}
			row.FunctionResponseID = derefStr(frCallID)
			if len(respRaw) > 0 {
				row.Response = json.RawMessage(respRaw)
			}
			if p := partAt(row.PartID); p != nil {
				p.FunctionResponse = &row
				frByID[row.ID] = p.FunctionResponse
				frIDs = append(frIDs, row.ID)
			}
		}
		if err := r.Err(); err != nil {
			r.Close()
			return nil, err
		}
		r.Close()

		if len(frIDs) > 0 {
			if err := loadFRParts(ctx, pool, frIDs, frByID); err != nil {
				return nil, err
			}
		}
	}

	if ids := idsByKind[PartKindExecutableCode]; len(ids) > 0 {
		r, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, part_id, code, language, executable_code_id
			FROM `+tablePartExecutableCodes+`
			WHERE part_id = ANY($1)
		`, ids)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var row PartExecutableCode
			var code, lang, ecID *string
			if err := r.Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.PartID, &code, &lang, &ecID); err != nil {
				r.Close()
				return nil, err
			}
			row.Code = derefStr(code)
			row.Language = derefStr(lang)
			row.ExecutableCodeID = derefStr(ecID)
			if p := partAt(row.PartID); p != nil {
				p.ExecutableCode = &row
			}
		}
		if err := r.Err(); err != nil {
			r.Close()
			return nil, err
		}
		r.Close()
	}

	if ids := idsByKind[PartKindCodeExecutionResult]; len(ids) > 0 {
		r, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, part_id, outcome, output, executable_code_id
			FROM `+tablePartCodeExecResults+`
			WHERE part_id = ANY($1)
		`, ids)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var row PartCodeExecutionResult
			var output, ecID *string
			if err := r.Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.PartID, &row.Outcome, &output, &ecID); err != nil {
				r.Close()
				return nil, err
			}
			row.Output = derefStr(output)
			row.ExecutableCodeID = derefStr(ecID)
			if p := partAt(row.PartID); p != nil {
				p.CodeExecutionResult = &row
			}
		}
		if err := r.Err(); err != nil {
			r.Close()
			return nil, err
		}
		r.Close()
	}

	if ids := idsByKind[PartKindToolCall]; len(ids) > 0 {
		r, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, part_id, tool_call_id, tool_type, args
			FROM `+tablePartToolCalls+`
			WHERE part_id = ANY($1)
		`, ids)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var row PartToolCall
			var tcID, tcType *string
			var argsRaw []byte
			if err := r.Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.PartID, &tcID, &tcType, &argsRaw); err != nil {
				r.Close()
				return nil, err
			}
			row.ToolCallID = derefStr(tcID)
			row.ToolType = derefStr(tcType)
			if len(argsRaw) > 0 {
				row.Args = json.RawMessage(argsRaw)
			}
			if p := partAt(row.PartID); p != nil {
				p.ToolCall = &row
			}
		}
		if err := r.Err(); err != nil {
			r.Close()
			return nil, err
		}
		r.Close()
	}

	if ids := idsByKind[PartKindToolResponse]; len(ids) > 0 {
		r, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, part_id, tool_call_id, tool_type, response
			FROM `+tablePartToolResponses+`
			WHERE part_id = ANY($1)
		`, ids)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var row PartToolResponse
			var tcID, tcType *string
			var respRaw []byte
			if err := r.Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.PartID, &tcID, &tcType, &respRaw); err != nil {
				r.Close()
				return nil, err
			}
			row.ToolCallID = derefStr(tcID)
			row.ToolType = derefStr(tcType)
			if len(respRaw) > 0 {
				row.Response = json.RawMessage(respRaw)
			}
			if p := partAt(row.PartID); p != nil {
				p.ToolResponse = &row
			}
		}
		if err := r.Err(); err != nil {
			r.Close()
			return nil, err
		}
		r.Close()
	}

	if ids := idsByKind[PartKindMediaResolution]; len(ids) > 0 {
		r, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, part_id, level, num_tokens
			FROM `+tablePartMediaRes+`
			WHERE part_id = ANY($1)
		`, ids)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var row PartMediaResolution
			if err := r.Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.PartID, &row.Level, &row.NumTokens); err != nil {
				r.Close()
				return nil, err
			}
			if p := partAt(row.PartID); p != nil {
				p.MediaResolution = &row
			}
		}
		if err := r.Err(); err != nil {
			r.Close()
			return nil, err
		}
		r.Close()
	}

	return msgs, nil
}

func loadFRParts(ctx context.Context, pool *pgxpool.Pool, frIDs []int64, frByID map[int64]*PartFunctionResponse) error {
	r, err := pool.Query(ctx, `
		SELECT id, created_at, updated_at, function_response_id, kind
		FROM `+tablePartFRParts+`
		WHERE function_response_id = ANY($1)
		ORDER BY id ASC
	`, frIDs)
	if err != nil {
		return err
	}
	type frpLoc struct {
		frID int64
		idx  int
	}
	locs := map[int64]frpLoc{}
	var blobIDs, fileIDs []int64
	for r.Next() {
		var row FunctionResponsePart
		var kind string
		if err := r.Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.FunctionResponseID, &kind); err != nil {
			r.Close()
			return err
		}
		row.Kind = PartKind(kind)
		fr := frByID[row.FunctionResponseID]
		if fr == nil {
			continue
		}
		idx := len(fr.Parts)
		fr.Parts = append(fr.Parts, row)
		locs[row.ID] = frpLoc{frID: row.FunctionResponseID, idx: idx}
		switch row.Kind {
		case PartKindInlineData:
			blobIDs = append(blobIDs, row.ID)
		case PartKindFileData:
			fileIDs = append(fileIDs, row.ID)
		}
	}
	if err := r.Err(); err != nil {
		r.Close()
		return err
	}
	r.Close()

	if len(blobIDs) > 0 {
		br, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, function_response_part_id, mime_type, data, display_name
			FROM `+tablePartFRBlobs+`
			WHERE function_response_part_id = ANY($1)
		`, blobIDs)
		if err != nil {
			return err
		}
		for br.Next() {
			var b FunctionResponseBlob
			var disp *string
			if err := br.Scan(&b.ID, &b.CreatedAt, &b.UpdatedAt, &b.FunctionResponsePartID, &b.MimeType, &b.Data, &disp); err != nil {
				br.Close()
				return err
			}
			b.DisplayName = derefStr(disp)
			if loc, ok := locs[b.FunctionResponsePartID]; ok {
				frByID[loc.frID].Parts[loc.idx].Blob = &b
			}
		}
		if err := br.Err(); err != nil {
			br.Close()
			return err
		}
		br.Close()
	}

	if len(fileIDs) > 0 {
		frr, err := pool.Query(ctx, `
			SELECT id, created_at, updated_at, function_response_part_id, file_uri, mime_type, display_name, vnode_id
			FROM `+tablePartFRFileData+`
			WHERE function_response_part_id = ANY($1)
		`, fileIDs)
		if err != nil {
			return err
		}
		for frr.Next() {
			var fd FunctionResponseFileData
			var disp *string
			if err := frr.Scan(&fd.ID, &fd.CreatedAt, &fd.UpdatedAt, &fd.FunctionResponsePartID, &fd.FileURI, &fd.MimeType, &disp, &fd.VNodeID); err != nil {
				frr.Close()
				return err
			}
			fd.DisplayName = derefStr(disp)
			if loc, ok := locs[fd.FunctionResponsePartID]; ok {
				frByID[loc.frID].Parts[loc.idx].FileData = &fd
			}
		}
		if err := frr.Err(); err != nil {
			frr.Close()
			return err
		}
		frr.Close()
	}

	return nil
}

// LastInteractionID returns the most recent non-empty interaction_id for sessionID.
func LastInteractionID(ctx context.Context, pool *pgxpool.Pool, sessionID int64) string {
	if pool == nil {
		return ""
	}
	var id *string
	err := pool.QueryRow(ctx, `
		SELECT interaction_id
		FROM `+tableSessionMessages+`
		WHERE session_id = $1 AND interaction_id IS NOT NULL AND interaction_id <> ''
		ORDER BY id DESC
		LIMIT 1
	`, sessionID).Scan(&id)
	if err != nil || id == nil {
		return ""
	}
	return *id
}

// RecordVnodeRead records that a session read vnodeID with contentSHA256.
func RecordVnodeRead(ctx context.Context, pool *pgxpool.Pool, sessionID, vnodeID int64, vnodeUpdatedAt *time.Time, contentSHA256 []byte) error {
	if pool == nil || sessionID <= 0 || vnodeID <= 0 {
		return nil
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO `+tableVnodeReads+` (session_id, vnode_id, read_at, vnode_updated_at, content_sha256)
		VALUES ($1, $2, now(), $3, $4)
		ON CONFLICT (session_id, vnode_id) DO UPDATE SET
			read_at = now(),
			vnode_updated_at = EXCLUDED.vnode_updated_at,
			content_sha256 = EXCLUDED.content_sha256,
			updated_at = now()
	`, sessionID, vnodeID, vnodeUpdatedAt, contentSHA256)
	return err
}

// HasReadVnode reports whether sessionID has a recorded read for vnodeID.
func HasReadVnode(ctx context.Context, pool *pgxpool.Pool, sessionID, vnodeID int64) (bool, error) {
	if pool == nil {
		return false, nil
	}
	var count int
	err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM `+tableVnodeReads+` WHERE session_id = $1 AND vnode_id = $2
	`, sessionID, vnodeID).Scan(&count)
	return count > 0, err
}

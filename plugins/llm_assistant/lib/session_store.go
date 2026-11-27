package lib

import (
	"context"
	"encoding/json"
	"errors"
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

// UpdateSessionTitle updates a session's title if empty or explicitly requested.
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

// AppendMessage inserts a SessionMessage and its ordered parts in a transaction.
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
		payload := p.Payload
		if len(payload) == 0 {
			payload = json.RawMessage(`{}`)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO `+tableMessageParts+` (message_id, part_order, kind, payload)
			VALUES ($1, $2, $3, $4)
		`, msg.ID, i, string(p.Kind), payload); err != nil {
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

// LoadSessionMessages returns all messages and parts for sessionID in chronological order.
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
	byID := map[int64]int{}
	for rows.Next() {
		var m SessionMessage
		if err := rows.Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt, &m.SessionID, &m.Role, &m.InteractionID); err != nil {
			return nil, err
		}
		byID[m.ID] = len(msgs)
		msgs = append(msgs, MessageWithParts{Message: m})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(msgs) == 0 {
		return msgs, nil
	}

	prows, err := pool.Query(ctx, `
		SELECT p.id, p.created_at, p.updated_at, p.message_id, p.part_order, p.kind, p.payload
		FROM `+tableMessageParts+` p
		JOIN `+tableSessionMessages+` m ON m.id = p.message_id
		WHERE m.session_id = $1
		ORDER BY p.message_id ASC, p.part_order ASC, p.id ASC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer prows.Close()
	for prows.Next() {
		var p SessionMessagePart
		var kind string
		if err := prows.Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt, &p.MessageID, &p.PartOrder, &kind, &p.Payload); err != nil {
			return nil, err
		}
		p.Kind = PartKind(kind)
		if idx, ok := byID[p.MessageID]; ok {
			msgs[idx].Parts = append(msgs[idx].Parts, p)
		}
	}
	return msgs, prows.Err()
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

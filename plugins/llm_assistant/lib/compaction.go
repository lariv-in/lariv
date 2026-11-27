package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

const compactionSystemPrompt = `Summarize the conversation concisely so a fresh model session can continue seamlessly. Preserve key user goals, decisions, file paths, VNode IDs, tool outputs, and open questions.`

// LatestCompaction returns the most recent compaction fence for sessionID, if any.
func LatestCompaction(ctx context.Context, pool *pgxpool.Pool, sessionID int64) (SessionCompaction, bool, error) {
	if pool == nil {
		return SessionCompaction{}, false, nil
	}
	var c SessionCompaction
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, session_id, through_message_id, summary
		FROM `+tableCompactions+`
		WHERE session_id = $1
		ORDER BY id DESC
		LIMIT 1
	`, sessionID).Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt, &c.SessionID, &c.ThroughMessageID, &c.Summary)
	if errors.Is(err, pgx.ErrNoRows) {
		return SessionCompaction{}, false, nil
	}
	if err != nil {
		return SessionCompaction{}, false, err
	}
	return c, true, nil
}

// CompactSessionIfNeeded checks context fill against preferences.CompactionThresholdPct and compacts if needed.
func CompactSessionIfNeeded(ctx context.Context, app *core.App, pool *pgxpool.Pool, client InteractionsClient, prefs Preferences, session Session, inputLimit uint32) (bool, error) {
	if session.ContextTokens <= 0 || client == nil || pool == nil {
		return false, nil
	}
	usage := NewContextUsageView(uint32(session.ContextTokens), inputLimit)
	threshold := uint32(prefs.CompactionThresholdPct)
	if threshold == 0 {
		threshold = DefaultCompactionThresholdPct
	}
	if !usage.AtOrOverThreshold(threshold) {
		return false, nil
	}
	return CompactSession(ctx, app, pool, client, prefs, session)
}

// CompactSession summarizes uncompacted messages in session and records a SessionCompaction fence.
func CompactSession(ctx context.Context, app *core.App, pool *pgxpool.Pool, client InteractionsClient, prefs Preferences, session Session) (bool, error) {
	if pool == nil || client == nil {
		return false, nil
	}
	msgs, err := LoadSessionMessages(ctx, pool, session.ID)
	if err != nil {
		return false, err
	}
	if len(msgs) == 0 {
		return false, nil
	}
	prev, hasPrev, err := LatestCompaction(ctx, pool, session.ID)
	if err != nil {
		return false, err
	}

	var sb strings.Builder
	if hasPrev && prev.Summary != "" {
		sb.WriteString("Previous summary:\n")
		sb.WriteString(prev.Summary)
		sb.WriteString("\n\nNew messages:\n")
	}
	var lastMsgID int64
	count := 0
	for _, m := range msgs {
		if hasPrev && m.Message.ID <= prev.ThroughMessageID {
			continue
		}
		lastMsgID = m.Message.ID
		count++
		sb.WriteString(fmt.Sprintf("[%s]: ", m.Message.Role))
		for _, p := range m.Parts {
			switch p.Kind {
			case PartKindText:
				var tp struct {
					Text string `json:"text"`
				}
				if json.Unmarshal(p.Payload, &tp) == nil && tp.Text != "" {
					sb.WriteString(tp.Text)
					sb.WriteByte('\n')
				}
			case PartKindFunctionCall:
				var fc FunctionCallData
				if json.Unmarshal(p.Payload, &fc) == nil {
					sb.WriteString(fmt.Sprintf("(called %s)\n", fc.Name))
				}
			case PartKindFunctionResponse:
				var fr struct {
					Name string `json:"name"`
				}
				if json.Unmarshal(p.Payload, &fr) == nil {
					sb.WriteString(fmt.Sprintf("(result from %s)\n", fr.Name))
				}
			}
		}
	}
	if count == 0 || lastMsgID == 0 {
		return false, nil
	}

	model := ResolveCompactorModel(app, prefs)
	summary, usage, err := client.CreateModelInteractionText(ctx, model, compactionSystemPrompt, sb.String(), CompactionMaxOutputTokens)
	if err != nil {
		return false, err
	}
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return false, nil
	}
	if usage != nil && usage.TotalTokens > 0 {
		_ = RecordTokenUsage(ctx, pool, session.UserID, model, int64(usage.TotalTokens))
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO `+tableCompactions+` (session_id, through_message_id, summary)
		VALUES ($1, $2, $3)
	`, session.ID, lastMsgID, summary)
	if err != nil {
		return false, err
	}
	// Reset context_tokens estimate after compaction.
	_ = UpdateSessionContextTokens(ctx, pool, session.ID, 0)
	return true, nil
}

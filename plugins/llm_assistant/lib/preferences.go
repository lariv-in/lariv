package lib

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// LoadPreferences fetches the singleton preferences row (id = 1).
func LoadPreferences(ctx context.Context, pool *pgxpool.Pool) (Preferences, error) {
	if pool == nil {
		return defaultPreferences(), errors.New("database pool not available")
	}
	var p Preferences
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, api_key, chat_model, cse_api_key, cse_cx,
		       chat_attachments_parent_id, compactor_model, compaction_threshold_percent, max_output_tokens,
		       smtp_host, smtp_port, smtp_username, smtp_password, smtp_from
		FROM `+tablePreferences+` WHERE id = 1`).Scan(
		&p.ID, &p.CreatedAt, &p.UpdatedAt, &p.APIKey, &p.ChatModel, &p.CSEAPIKey, &p.CSECX,
		&p.ChatAttachmentsParentID, &p.CompactorModel, &p.CompactionThresholdPct, &p.MaxOutputTokens,
		&p.SMTPHost, &p.SMTPPort, &p.SMTPUsername, &p.SMTPPassword, &p.SMTPFrom,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultPreferences(), nil
	}
	if err != nil {
		return Preferences{}, err
	}
	if p.CompactionThresholdPct <= 0 {
		p.CompactionThresholdPct = DefaultCompactionThresholdPct
	}
	if p.MaxOutputTokens <= 0 {
		p.MaxOutputTokens = DefaultChatMaxOutputTokens
	}
	return p, nil
}

func defaultPreferences() Preferences {
	return Preferences{
		ID:                     1,
		ChatModel:              DefaultChatModel,
		CompactionThresholdPct: DefaultCompactionThresholdPct,
		MaxOutputTokens:        DefaultChatMaxOutputTokens,
	}
}

// SavePreferences updates the singleton preferences row.
func SavePreferences(ctx context.Context, pool *pgxpool.Pool, p Preferences) error {
	if pool == nil {
		return errors.New("database pool not available")
	}
	threshold := p.CompactionThresholdPct
	if threshold < 1 {
		threshold = 1
	} else if threshold > 100 {
		threshold = 100
	}
	maxOut := p.MaxOutputTokens
	if maxOut < 1 {
		maxOut = DefaultChatMaxOutputTokens
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO `+tablePreferences+` (
			id, api_key, chat_model, cse_api_key, cse_cx,
			chat_attachments_parent_id, compactor_model, compaction_threshold_percent, max_output_tokens,
			smtp_host, smtp_port, smtp_username, smtp_password, smtp_from, updated_at
		) VALUES (1, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, now())
		ON CONFLICT (id) DO UPDATE SET
			api_key = EXCLUDED.api_key,
			chat_model = EXCLUDED.chat_model,
			cse_api_key = EXCLUDED.cse_api_key,
			cse_cx = EXCLUDED.cse_cx,
			chat_attachments_parent_id = EXCLUDED.chat_attachments_parent_id,
			compactor_model = EXCLUDED.compactor_model,
			compaction_threshold_percent = EXCLUDED.compaction_threshold_percent,
			max_output_tokens = EXCLUDED.max_output_tokens,
			smtp_host = EXCLUDED.smtp_host,
			smtp_port = EXCLUDED.smtp_port,
			smtp_username = EXCLUDED.smtp_username,
			smtp_password = EXCLUDED.smtp_password,
			smtp_from = EXCLUDED.smtp_from,
			updated_at = now()
	`, p.APIKey, p.ChatModel, p.CSEAPIKey, p.CSECX, p.ChatAttachmentsParentID, p.CompactorModel, threshold, maxOut,
		p.SMTPHost, p.SMTPPort, p.SMTPUsername, p.SMTPPassword, p.SMTPFrom)
	return err
}

// ResolveAPIKey returns the configured Gemini API key or falls back to GEMINI_API_KEY.
func ResolveAPIKey(p Preferences) string {
	if k := strings.TrimSpace(p.APIKey); k != "" {
		return k
	}
	return strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
}

// ResolveDummyAPIKey returns ResolveAPIKey(p) if configured, otherwise falling
// back to [llm_assistant].dummyGeminiApiKey (0-budget key used only for
// fetching the models list, never for LLM calls).
func ResolveDummyAPIKey(app *core.App, p Preferences) string {
	if k := ResolveAPIKey(p); k != "" {
		return k
	}
	return strings.TrimSpace(GetConfig(app).DummyGeminiAPIKey)
}

// ResolveChatModel returns the configured model or falls back to [llm_assistant].chatModel.
func ResolveChatModel(app *core.App, p Preferences) string {
	if m := strings.TrimSpace(p.ChatModel); m != "" {
		return m
	}
	if m := strings.TrimSpace(GetConfig(app).ChatModel); m != "" {
		return m
	}
	return DefaultChatModel
}

// ResolveCompactorModel returns the configured compactor model or falls back to the chat model.
func ResolveCompactorModel(app *core.App, p Preferences) string {
	if m := strings.TrimSpace(p.CompactorModel); m != "" {
		return m
	}
	return ResolveChatModel(app, p)
}

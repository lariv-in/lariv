package lib

import (
	"github.com/lariv-in/lariv/core"
)

// Default model, compaction, tool-loop, web-fetch, and upload limits.
const (
	// DefaultChatModel is used when neither Preferences nor [llm_assistant].chatModel specifies a model.
	DefaultChatModel = "gemini-2.5-flash"
	// DefaultCompactionThresholdPct is the default context-window fill percentage that triggers compaction.
	DefaultCompactionThresholdPct = 80
	// DefaultChatMaxOutputTokens is the default per-interaction output token cap for chat turns.
	DefaultChatMaxOutputTokens = 65536
	// CompactionMaxOutputTokens caps the output tokens requested for session summarization.
	CompactionMaxOutputTokens = 8192
	// AssistantToolRounds bounds consecutive model-tool round trips within a single RunTurn call.
	AssistantToolRounds = 128
	// DefaultInputTokenLimit is the fallback context window size when Models.Get is unavailable.
	DefaultInputTokenLimit = 1048576
	// GoogleSearchResultLimitCap is the maximum requested result count accepted by google_search
	// (the CSE HTTP call further caps per-request num to 10).
	GoogleSearchResultLimitCap = 20
	// WebpageTextCharLimit truncates extracted plain text returned by read_webpage.
	WebpageTextCharLimit = 50000
	// MaxUploadBytes caps chat uploads, downloaded files, VNode reads, and skill archive imports/entries (25 MiB).
	MaxUploadBytes = 25 << 20
)

// Config configures the [llm_assistant] section of config.toml.
type Config struct {
	ChatModel         string `toml:"chatModel" json:"chatModel"`
	DummyGeminiAPIKey string `toml:"dummyGeminiApiKey" json:"dummyGeminiApiKey"`
}

func defaultConfig() *Config {
	return &Config{
		ChatModel: DefaultChatModel,
	}
}

// GetConfig returns the live Config pointer from the app bus.
func GetConfig(app *core.App) *Config {
	if app != nil {
		if cfg, ok := app.GetItem[*Config]("config", "llm_assistant"); ok && cfg != nil {
			return cfg
		}
	}
	return defaultConfig()
}

package lib

import (
	"github.com/lariv-in/lariv/core"
)

const (
	DefaultChatModel              = "gemini-2.5-flash"
	DefaultCompactionThresholdPct = 80
	DefaultChatMaxOutputTokens    = 65536
	CompactionMaxOutputTokens     = 8192
	AssistantToolRounds           = 128
	DefaultInputTokenLimit        = 1048576
	GoogleSearchResultLimitCap    = 20
	WebpageTextCharLimit          = 50000
	MaxUploadBytes                = 25 << 20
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

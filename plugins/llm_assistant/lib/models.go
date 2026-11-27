package lib

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

const (
	tablePreferences     = "llm_assistant.preferences"
	tableSessions        = "llm_assistant.sessions"
	tableSessionMessages = "llm_assistant.session_messages"
	tableMessageParts    = "llm_assistant.session_message_parts"
	tableSkills          = "llm_assistant.skills"
	tableSkillFileLinks  = "llm_assistant.skill_file_links"
	tableTokenUsage      = "llm_assistant.token_usage"
	tableCompactions     = "llm_assistant.session_compactions"
	tableVnodeReads      = "llm_assistant.session_vnode_reads"
	tableGeminiFileCache = "llm_assistant.gemini_file_cache"
	tableHITLRequests    = "llm_assistant.hitl_requests"
)

// PartKind classifies a persisted message part.
type PartKind string

const (
	PartKindText             PartKind = "text"
	PartKindThought          PartKind = "thought"
	PartKindFunctionCall     PartKind = "function_call"
	PartKindFunctionResponse PartKind = "function_response"
	PartKindFileData         PartKind = "file_data"
	PartKindInlineData       PartKind = "inline_data"
	PartKindHITLRequest      PartKind = "hitl_request"
)

// Preferences is the singleton settings row (id = 1).
type Preferences struct {
	ID                      int64
	CreatedAt               time.Time
	UpdatedAt               time.Time
	APIKey                  string
	ChatModel               string
	CSEAPIKey               string
	CSECX                   string
	ChatAttachmentsParentID *int64
	CompactorModel          string
	CompactionThresholdPct  int32
	MaxOutputTokens         int32
}

// Session is one chat conversation owned by a user.
type Session struct {
	ID            int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Title         string
	UserID        int64
	ContextTokens int32
}

// SessionMessage is one turn message inside a session.
type SessionMessage struct {
	ID            int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
	SessionID     int64
	Role          string
	InteractionID *string
}

// SessionMessagePart is one typed part inside a SessionMessage.
type SessionMessagePart struct {
	ID        int64
	CreatedAt time.Time
	UpdatedAt time.Time
	MessageID int64
	PartOrder int32
	Kind      PartKind
	Payload   json.RawMessage
}

// Skill is a custom instruction template for the assistant.
type Skill struct {
	ID          int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Name        string
	Description string
	Content     string
}

// SkillFileLink links a Skill to a filesystem VNode.
type SkillFileLink struct {
	ID        int64
	CreatedAt time.Time
	UpdatedAt time.Time
	SkillID   int64
	VNodeID   int64
}

// TokenUsage records billed tokens for one Gemini interaction request.
type TokenUsage struct {
	ID        int64
	CreatedAt time.Time
	UpdatedAt time.Time
	UserID    int64
	UsedAt    time.Time
	Model     string
	Tokens    int64
}

// SessionCompaction records a compaction summary fence for a session.
type SessionCompaction struct {
	ID               int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
	SessionID        int64
	ThroughMessageID int64
	Summary          string
}

// GeminiFileCache caches an uploaded Gemini Files API URI per VNode SHA-256.
type GeminiFileCache struct {
	ID            int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
	VNodeID       int64
	ContentSHA256 []byte
	FileURI       string
	FileName      string
	MimeType      string
	DisplayName   string
	ExpiresAt     *time.Time
}

// HITLRequest represents a pending/resolved human-in-the-loop approval request.
type HITLRequest struct {
	ID          string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	SessionID   int64
	UserID      int64
	BindingName string
	ArgsJSON    json.RawMessage
	Status      string
}

func installModels(app *core.App) {
	sessionModel := &pgdb.Model{
		Schema:             "llm_assistant",
		Table:              "sessions",
		DefaultSearchField: "title",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", HasDef: true},
			&pgdb.Field[time.Time]{Column: "created_at", HasDef: true},
			&pgdb.Field[time.Time]{Column: "updated_at", HasDef: true},
			&pgdb.Field[string]{Column: "title", Required: true},
			&pgdb.Field[int64]{Column: "user_id", Required: true},
			&pgdb.Field[int32]{Column: "context_tokens", HasDef: true},
		},
	}
	skillModel := &pgdb.Model{
		Schema:             "llm_assistant",
		Table:              "skills",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", HasDef: true},
			&pgdb.Field[time.Time]{Column: "created_at", HasDef: true},
			&pgdb.Field[time.Time]{Column: "updated_at", HasDef: true},
			&pgdb.Field[string]{Column: "name", Required: true},
			&pgdb.Field[string]{Column: "description", Required: true},
			&pgdb.Field[string]{Column: "content", Required: true},
		},
	}
	usageModel := &pgdb.Model{
		Schema:             "llm_assistant",
		Table:              "token_usage",
		DefaultSearchField: "model",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", HasDef: true},
			&pgdb.Field[time.Time]{Column: "created_at", HasDef: true},
			&pgdb.Field[time.Time]{Column: "updated_at", HasDef: true},
			&pgdb.Field[int64]{Column: "user_id", Required: true},
			&pgdb.Field[time.Time]{Column: "used_at", HasDef: true},
			&pgdb.Field[string]{Column: "model", Required: true},
			&pgdb.Field[int64]{Column: "tokens", Required: true},
		},
	}
	prefsModel := &pgdb.Model{
		Schema:             "llm_assistant",
		Table:              "preferences",
		DefaultSearchField: "chat_model",
		LuceneExclude:      []string{"api_key", "cse_api_key"},
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", HasDef: true},
			&pgdb.Field[string]{Column: "api_key"},
			&pgdb.Field[string]{Column: "chat_model"},
			&pgdb.Field[string]{Column: "cse_api_key"},
			&pgdb.Field[string]{Column: "cse_cx"},
			&pgdb.Field[*int64]{Column: "chat_attachments_parent_id"},
			&pgdb.Field[string]{Column: "compactor_model"},
			&pgdb.Field[int32]{Column: "compaction_threshold_percent"},
			&pgdb.Field[int32]{Column: "max_output_tokens"},
		},
	}

	app.SetItem(sessionModel, "models", busNamespace, "session")
	app.SetItem(skillModel, "models", busNamespace, "skill")
	app.SetItem(usageModel, "models", busNamespace, "token_usage")
	app.SetItem(prefsModel, "models", busNamespace, "preferences")
}

func sessionModel(app *core.App) (*pgdb.Model, error) {
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "session")
	if !ok || m == nil {
		return nil, errors.New("llm_assistant session model not found")
	}
	return m, nil
}

func skillModel(app *core.App) (*pgdb.Model, error) {
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "skill")
	if !ok || m == nil {
		return nil, errors.New("llm_assistant skill model not found")
	}
	return m, nil
}

package lib

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

const (
	tablePreferences         = "llm_assistant.preferences"
	tableSessions            = "llm_assistant.sessions"
	tableSessionMessages     = "llm_assistant.session_messages"
	tableVideoMetadata       = "llm_assistant.video_metadata"
	tableMessageParts        = "llm_assistant.session_message_parts"
	tablePartTexts           = "llm_assistant.session_message_texts"
	tablePartInlineData      = "llm_assistant.session_message_inline_data"
	tablePartFileData        = "llm_assistant.session_message_file_data"
	tablePartFunctionCalls   = "llm_assistant.session_message_function_calls"
	tablePartFunctionResps   = "llm_assistant.session_message_function_responses"
	tablePartFRParts         = "llm_assistant.session_message_function_response_parts"
	tablePartFRBlobs         = "llm_assistant.session_message_function_response_blobs"
	tablePartFRFileData      = "llm_assistant.session_message_function_response_file_data"
	tablePartExecutableCodes = "llm_assistant.session_message_executable_codes"
	tablePartCodeExecResults = "llm_assistant.session_message_code_execution_results"
	tablePartToolCalls       = "llm_assistant.session_message_tool_calls"
	tablePartToolResponses   = "llm_assistant.session_message_tool_responses"
	tablePartMediaRes        = "llm_assistant.session_message_media_resolutions"
	tableSkills              = "llm_assistant.skills"
	tableSkillFileLinks      = "llm_assistant.skill_file_links"
	tableTokenUsage          = "llm_assistant.token_usage"
	tableCompactions         = "llm_assistant.session_compactions"
	tableVnodeReads          = "llm_assistant.session_vnode_reads"
	tableGeminiFileCache     = "llm_assistant.gemini_file_cache"
	tableHITLRequests        = "llm_assistant.hitl_requests"
)

// PartKind classifies a persisted message part.
type PartKind string

// Known PartKind values stored in session_message_parts.kind.
const (
	PartKindText                PartKind = "text"
	PartKindInlineData          PartKind = "inline_data"
	PartKindFileData            PartKind = "file_data"
	PartKindFunctionCall        PartKind = "function_call"
	PartKindFunctionResponse    PartKind = "function_response"
	PartKindExecutableCode      PartKind = "executable_code"
	PartKindCodeExecutionResult PartKind = "code_execution_result"
	PartKindToolCall            PartKind = "tool_call"
	PartKindToolResponse        PartKind = "tool_response"
	PartKindMediaResolution     PartKind = "media_resolution"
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
	SMTPHost                string
	SMTPPort                string
	SMTPUsername            string
	SMTPPassword            string
	SMTPFrom                string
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

// VideoMetadata stores optional video clipping/sampling metadata for a message part.
type VideoMetadata struct {
	ID          int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	StartOffset int64 // nanoseconds
	EndOffset   int64 // nanoseconds
	FPS         *float64
}

// PartText is the normalized payload row in session_message_texts.
type PartText struct {
	ID        int64
	CreatedAt time.Time
	UpdatedAt time.Time
	PartID    int64
	Text      string
}

// PartInlineData is the normalized payload row in session_message_inline_data.
type PartInlineData struct {
	ID          int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	PartID      int64
	MimeType    string
	Data        []byte
	DisplayName string
	VNodeID     *int64
}

// PartFileData is the normalized payload row in session_message_file_data.
type PartFileData struct {
	ID          int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	PartID      int64
	DisplayName string
	FileURI     string
	MimeType    string
	VNodeID     *int64
}

// PartFunctionCall is the normalized payload row in session_message_function_calls.
type PartFunctionCall struct {
	ID             int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
	PartID         int64
	FunctionCallID string
	Name           string
	Args           map[string]any
	WillContinue   *bool
}

// PartFunctionResponse is the normalized payload row in session_message_function_responses.
type PartFunctionResponse struct {
	ID                 int64
	CreatedAt          time.Time
	UpdatedAt          time.Time
	PartID             int64
	WillContinue       *bool
	Scheduling         string
	FunctionResponseID string
	Name               string
	Response           json.RawMessage
	Parts              []FunctionResponsePart
}

// FunctionResponsePart is a nested attachment row in session_message_function_response_parts.
type FunctionResponsePart struct {
	ID                 int64
	CreatedAt          time.Time
	UpdatedAt          time.Time
	FunctionResponseID int64
	Kind               PartKind // PartKindInlineData or PartKindFileData
	Blob               *FunctionResponseBlob
	FileData           *FunctionResponseFileData
}

// FunctionResponseBlob is the payload row in session_message_function_response_blobs.
type FunctionResponseBlob struct {
	ID                     int64
	CreatedAt              time.Time
	UpdatedAt              time.Time
	FunctionResponsePartID int64
	MimeType               string
	Data                   []byte
	DisplayName            string
}

// FunctionResponseFileData is the payload row in session_message_function_response_file_data.
type FunctionResponseFileData struct {
	ID                     int64
	CreatedAt              time.Time
	UpdatedAt              time.Time
	FunctionResponsePartID int64
	FileURI                string
	MimeType               string
	DisplayName            string
	VNodeID                *int64
}

// PartExecutableCode is the normalized payload row in session_message_executable_codes.
type PartExecutableCode struct {
	ID               int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
	PartID           int64
	Code             string
	Language         string
	ExecutableCodeID string
}

// PartCodeExecutionResult is the normalized payload row in session_message_code_execution_results.
type PartCodeExecutionResult struct {
	ID               int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
	PartID           int64
	Outcome          string
	Output           string
	ExecutableCodeID string
}

// PartToolCall is the normalized payload row in session_message_tool_calls.
type PartToolCall struct {
	ID         int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	PartID     int64
	ToolCallID string
	ToolType   string
	Args       json.RawMessage
}

// PartToolResponse is the normalized payload row in session_message_tool_responses.
type PartToolResponse struct {
	ID         int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	PartID     int64
	ToolCallID string
	ToolType   string
	Response   json.RawMessage
}

// PartMediaResolution is the normalized payload row in session_message_media_resolutions.
type PartMediaResolution struct {
	ID        int64
	CreatedAt time.Time
	UpdatedAt time.Time
	PartID    int64
	Level     string
	NumTokens *int32
}

// SessionMessagePart is one typed part inside a SessionMessage, with its normalized child payload.
type SessionMessagePart struct {
	ID               int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
	MessageID        int64
	PartOrder        int32
	Kind             PartKind
	Thought          bool
	ThoughtSignature []byte
	VideoMetadataID  *int64
	VideoMetadata    *VideoMetadata
	PartMetadata     json.RawMessage

	Text                *PartText
	InlineData          *PartInlineData
	FileData            *PartFileData
	FunctionCall        *PartFunctionCall
	FunctionResponse    *PartFunctionResponse
	ExecutableCode      *PartExecutableCode
	CodeExecutionResult *PartCodeExecutionResult
	ToolCall            *PartToolCall
	ToolResponse        *PartToolResponse
	MediaResolution     *PartMediaResolution
}

// ClassifyPartKind returns p.Kind if set, or infers the kind from the populated payload field.
func ClassifyPartKind(p SessionMessagePart) (PartKind, error) {
	if p.Kind != "" {
		return p.Kind, nil
	}
	switch {
	case p.InlineData != nil:
		return PartKindInlineData, nil
	case p.FunctionResponse != nil:
		return PartKindFunctionResponse, nil
	case p.MediaResolution != nil:
		return PartKindMediaResolution, nil
	case p.CodeExecutionResult != nil:
		return PartKindCodeExecutionResult, nil
	case p.ExecutableCode != nil:
		return PartKindExecutableCode, nil
	case p.ToolCall != nil:
		return PartKindToolCall, nil
	case p.FileData != nil:
		return PartKindFileData, nil
	case p.FunctionCall != nil:
		return PartKindFunctionCall, nil
	case p.ToolResponse != nil:
		return PartKindToolResponse, nil
	case p.Text != nil || p.Thought || len(p.ThoughtSignature) > 0:
		return PartKindText, nil
	default:
		return "", errors.New("unknown session message part kind")
	}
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
	HTML        string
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

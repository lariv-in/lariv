# `lariv.llm_assistant`

`lariv.llm_assistant` (`v0.0.1`, fingerprint `3240a284-125c-4873-8112-cbf265b98a59`) provides a Gemini Interactions API–backed AI assistant with streaming WebSocket chat, an extensible function tool registry, host hooks for `script_env` human-in-the-loop (HITL) approvals, reusable skills with zip import/export, session history with automatic compaction, Gemini Files API caching, and per-user token usage tracking.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    subgraph Deps["Upstream Phases"]
        CFG["lariv.config.provide"]
        DB["lariv.pgdb.{provide,register_config}"]
        MIG["lariv.migration.provide"]
        CMD["lariv.commands.provide"]
        HTTP["lariv.http_server.{provide_routes,provide_html_frags}"]
        WC["lariv.web_components.{provide,register_route}"]
        USR["lariv.users.register"]
        FS["lariv.filesystem.{provide,register}"]
        DASH["lariv.dashboard.{provide_apps,register}"]
        SE["lariv.script_env.register"]
        CM["lariv.codemirror.{provide,register}"]
        TYP["lariv.typst.{register_route,register_component}"]
    end

    subgraph Provide
        P1["lariv.llm_assistant.provide<br/>(SeedExtensions,<br/>RegisterComponents)"]
    end

    subgraph Register
        R1["lariv.llm_assistant.register<br/>(Install: config, TurnHub, services,<br/>models, tools, script bindings,<br/>migration, routes, tile, topbar, frags)"]
    end

    subgraph Teardown["End (LIFO)"]
        E1["register.End (no-op)"]
        E2["provide.End<br/>(delete llm_assistant namespace)"]
    end

    P1 --> R1
    Deps --> R1
    R1 --> E1 --> E2
```

Phase metadata exported from `plugins/llm_assistant/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `ProvidePhaseMeta` | `lariv.llm_assistant.provide` | Provide | `9304457b-a113-420c-ac9b-ddb525277dc4` |
| `RegisterPhaseMeta` | `lariv.llm_assistant.register` | Register | `18b3ed5e-eff0-473c-b483-302c932d590a` |

Plugin dependencies declared by `GetPlugin()`:

| Plugin | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.net_rpc` | `v0.0.1` | `faf3d80d-aacd-476f-a7fb-fba8b870069a` |
| `lariv.config` | `v0.0.1` | `8f8349e5-1d0e-4265-86b9-1ae4db49919d` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.commands` | `v0.0.1` | `ca7b6fc1-8851-4afb-adb1-90b76a3ac672` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.filesystem` | `v0.0.1` | `9d9d86f2-a618-42a3-a86a-f21c0d409fcb` |
| `lariv.dashboard` | `v0.0.1` | `cd33d91e-9170-4796-9cd0-7f71a9b6dd3e` |
| `lariv.script_env` | `v0.0.1` | `78e58945-58c0-41e5-936b-2f3415654750` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.typst` | `v0.0.1` | `577a6b92-f242-4cc7-a70f-76b7a5a428bf` |
| `lariv.markdown` | `v0.0.1` | `478366aa-2a57-4073-9c73-2251e6ed8be9` |

## Bus Keys

| Key Path | Go Type | Access | Stage |
| --- | --- | --- | --- |
| `llm_assistant.tools` | `*map[string]any` (`ToolDefinition` values) | Published (seeded), Read/Write, Deleted | Provide `Begin` seeds; `RegisterTool` writes & invalidates `TurnHub` cache; Provide `End` deletes `llm_assistant` |
| `llm_assistant.tools` | `*map[string]any` (`ToolDefinition` values) | Published (seeded), Read/Write, Deleted | Provide `Begin` seeds; `RegisterTool` writes; Provide `End` deletes `llm_assistant` |
| `llm_assistant.services.register_tool` | `RegisterToolFunc` | Published | Register `Begin` (`Install`) |
| `llm_assistant.turn_hub` | `*TurnHub` | Published, Read | Register `Begin` (`Install`) |
| `config.llm_assistant` | `*Config` | Published (default), Read | Register `Begin` stores default; `GetConfig` reads live pointer |
| `models.llm_assistant.{session,skill,token_usage,preferences}` | `*pgdb.Model` | Published, Read | Register `Begin` (`installModels`) |
| `dashboard.apps.lariv.llm_assistant` | `dashboard.AppTile` | Published | Register `Begin` (`installTile`, `Roles: [RoleAdmin]`) |
| `db.pg` | `*pgxpool.Pool` | Consumed | Handlers, stores, tools |
| `migrations` | `*migration.Registry` | Consumed | Register `Begin` (`installMigration`) |
| `routes` / `html_frags` | `*map[string]core.AppGetter[httplib.Route]` / `*map[string]httplib.HTMLFrag` | Consumed (via `httplib`) | Register `Begin` |
| `web_components` | `*map[string]webcomponents.Component` | Consumed (via `webcomponents`) | Provide `Begin` (`RegisterComponents`), Register `Begin` (`installTopbarButton`) |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Consumed | Route middleware in `authHandler` |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Consumed | Handlers & topbar button |
| `filesystem.services.{get_node,get_by_path,open_node,replace_content,create_file_at}` | `filesystem.*Func` | Consumed | Attachments, VNode script bindings, `download_file`, skill zip import/export |
| `script_env.services.{register_contextual,register_hitl,set_hitl_hooks,resolve_hitl,run,binding_docs,names}` | `script_env.*Func` / `func() []string` | Consumed | `installScriptBindings`, `installHITLHooks`, `SessionChat.Send`, `run_script`/`list_script_env`/`get_script_env` tools, skill form hint |

## Surface Area

### Configuration (`[llm_assistant]`)

| Field | TOML / JSON Key | Default / Notes |
| --- | --- | --- |
| `Config.ChatModel` | `chatModel` | `DefaultChatModel` (`"gemini-2.5-flash"`). Fallback when `preferences.chat_model` is empty. |
| `Config.DummyGeminiAPIKey` | `dummyGeminiApiKey` | `""`. Zero-budget key used **only** by `ResolveDummyAPIKey` for listing Gemini models; never used by `ResolveAPIKey` for LLM inference. |

Key constants in `config.go`: `DefaultChatModel` (`"gemini-2.5-flash"`), `DefaultCompactionThresholdPct` (`80`), `DefaultChatMaxOutputTokens` (`65536`), `CompactionMaxOutputTokens` (`8192`), `AssistantToolRounds` (`128`), `DefaultInputTokenLimit` (`1048576`), `GoogleSearchResultLimitCap` (`20`), `WebpageTextCharLimit` (`50000`), `MaxUploadBytes` (`25 << 20`, 25 MiB).

### HTTP & WebSocket Routes (owner: `llm_assistant`)

Every route is wrapped by `authHandler` (applies `users.guards.auth` when installed and rejects non-superuser `RoleUnassigned` with HTTP 403). `GET` routes also mount `/partials/...` and `/nav/...` siblings; `QUERY` routes also mount `/partials/...`.

| Route Name | Method | Path | Access / Behavior |
| --- | --- | --- | --- |
| `chat` | `GET` | `/dashboard/llm-assistant` | Redirects (`303`) to History; interactive chat lives in the sidebar drawer |
| `ws` | `GET` | `/dashboard/llm-assistant/ws/{id}` | WebSocket via `webcomponents.ChatWSHandler(NewSessionChat(...))` (owner or superuser) |
| `chat_upload` | `POST` | `/dashboard/llm-assistant/chat-upload` | Multipart `file` (≤ `MaxUploadBytes`) saved under `chat_attachments/session_<id>` or `general`; returns `{id, name, path}` |
| `refresh_cache` | `POST` | `/dashboard/llm-assistant/refresh-cache` | Calls `TurnHub.InvalidateCache()`; returns `204` |
| `history_panel` | `GET` | `/dashboard/llm-assistant/history-panel` | Renders sidebar drawer panel with most recent (or newly created) session |
| `sidebar_session` | `GET` | `/dashboard/llm-assistant/sidebar-chat/{id}` | Renders drawer chat view for session `{id}` (`0` creates a new session) |
| `history` / `history_query` | `GET` / `QUERY` | `/dashboard/llm-assistant/history` | Lucene-searchable, paginated list of caller's sessions |
| `session_delete` | `DELETE` | `/dashboard/llm-assistant/history/{id}` | Deletes session (owner or superuser), redirects to History |
| `skills` / `skills_query` | `GET` / `QUERY` | `/dashboard/llm-assistant/skills` | Lucene-searchable, paginated skills table |
| `skill_create` / `skill_create_post` | `GET` / `POST` | `/dashboard/llm-assistant/skills/new` | Admin or superuser (`canMutateSkills`) |
| `skill_import` / `skill_import_post` | `GET` / `POST` | `/dashboard/llm-assistant/skills/import` | Admin or superuser; imports zip containing `skill.json` or `SKILL.md` (and optional `files/*`) |
| `skill_detail` | `GET` | `/dashboard/llm-assistant/skills/{id}` | Skill instructions and linked VNodes |
| `skill_edit` / `skill_edit_post` | `GET` / `PUT` | `/dashboard/llm-assistant/skills/{id}/edit` | Admin or superuser |
| `skill_delete` / `skill_delete_post` | `GET` / `DELETE` | `/dashboard/llm-assistant/skills/{id}/delete` | Admin or superuser |
| `skill_export` | `GET` | `/dashboard/llm-assistant/skills/{id}/export` | Downloads `<slug>.zip` containing `skill.json`, `SKILL.md`, and `files/*` |
| `preferences` / `preferences_post` | `GET` / `PUT` | `/dashboard/llm-assistant/preferences` | **Superuser only**; saves singleton row (`id = 1`) and invalidates `TurnHub` cache |
| `usage` / `usage_calendar` | `GET` | `/dashboard/llm-assistant/usage` (`/calendar`) | **Superuser only**; Monday-first UTC token usage calendar (`?year=&month=`) |

### Commands

This plugin registers **no** CLI commands.

### Models & Migrations

Migration `llm_assistant` v1 (`create_llm_assistant`) creates 25 tables in the active `search_path` (set by `lariv.migration`), enables `pg_trgm` in `public`, creates trigram GIN indexes on `sessions.title`, `skills.name`, and `skills.description`, and seeds `preferences (id = 1)`.

- **Core tables**: `preferences`, `sessions`, `session_messages`, `video_metadata`, `session_message_parts`, `skills`, `skill_file_links`, `token_usage`, `session_compactions`, `session_vnode_reads`, `gemini_file_cache`, `hitl_requests`.
- **Normalized part payload tables**: `session_message_texts`, `session_message_inline_data`, `session_message_file_data`, `session_message_function_calls`, `session_message_function_responses`, `session_message_function_response_parts`, `session_message_function_response_blobs`, `session_message_function_response_file_data`, `session_message_executable_codes`, `session_message_code_execution_results`, `session_message_tool_calls`, `session_message_tool_responses`, `session_message_media_resolutions`.
- **`*pgdb.Model` entries on bus** (`Schema: "llm_assistant"`):
  - `session` (`sessions`, default search `title`)
  - `skill` (`skills`, default search `name`)
  - `token_usage` (`token_usage`, default search `model`)
  - `preferences` (`preferences`, default search `chat_model`, `LuceneExclude: ["api_key", "cse_api_key"]`)

### Built-in Tools & Script Bindings

**LLM Function Tools** (`llm_assistant.tools`, all with custom HTML formatters via `ToolFormatterFunc`):

| Tool | Purpose |
| --- | --- |
| `get_current_datetime` | Current UTC and local server time in RFC 3339 |
| `get_current_user` | Profile details for the currently authenticated user (`id`, `name`, `email`, `phone`, `role`, `is_superuser`, `timezone`, `last_login_time`, `created_at`, `updated_at`) |
| `google_search` | Google Custom Search (`prefs.CSEAPIKey`, `prefs.CSECX`; `num` capped at `20` in arg validation and `10` per CSE request) |
| `read_webpage` | Fetches HTTP/HTTPS page (2 MiB read cap, 20s timeout), strips HTML, truncates at `WebpageTextCharLimit` |
| `download_file` | Downloads HTTP/HTTPS URL (≤ `MaxUploadBytes`, 30s timeout) into virtual filesystem |
| `list_skills` / `get_skill_detail` / `create_skill` / `edit_skill` | CRUD access to assistant skills and linked VNode metadata |
| `run_script` | Executes sandboxed Lua via `script_env.services.run` with caller actor context propagated |
| `list_script_env` / `get_script_env` | Lists and inspects `script_env` bindings (prefixed with `lariv.`) |
| `get_attached_files` | Lists VNodes attached in the current chat session |

**Lua `script_env` Bindings** (`installScriptBindings`): `stat_file`, `read_vnode`, `create_vnode`, `edit_vnode` (requires prior `read_vnode` in the same session), `attach_vnode_to_context` (attaches VNode to the current turn's `FunctionResultStep` — inlining UTF-8 text, passing `DocumentContent` for binary files, persisting `session_message_function_response_parts` so `get_attached_files` includes it, and returning `file_uri`), `get_attached_files`, `get_current_user`, plus the HITL-gated `send_email` binding (registered via `script_env.services.register_hitl`, using SMTP settings from Assistant Preferences and supporting `to`, `cc`, `bcc`, `reply_to`, `subject`, `body`, `html`, and VNode `attachments`). Additional HITL-gated bindings may be registered directly on `lariv.script_env` via `script_env.services.register_hitl`.

### Providers, Web Components & Fragments

- **LLM Provider**: Gemini Interactions API (`google.golang.org/genai/interactions`, `v1beta`) for streaming and text compaction, plus `google.golang.org/genai` for `Files.Upload`, `Models.Get`, and `Models.List`. Abstracted behind `InteractionsClient` (`NewInteractionsClient`).
- **Gemini File Cache**: `EnsureGeminiFile` caches uploaded Gemini Files API URIs keyed by `(vnode_id, content_sha256)` with a 47-hour TTL (`geminiFileCacheTTL`, considered stale 5 minutes before expiry).
- **Web Component**: Embeds `lib/js/lariv-llm-chat-toggle.js` and registers custom element `<lariv-llm-chat-toggle>` via `RegisterComponents`.
- **Topbar & Dashboard**: Registers fragment `lariv.llm_assistant.topbar_button` (order `10`, shown to admin/superuser) and dashboard tile `lariv.llm_assistant` (`RoleAdmin`).
- **HTML Fragments** (`lib/fragments`): `FragDocument` (`lariv.llm_assistant.document`), `FragNav` (`lariv.llm_assistant.nav`), `FragBody` (`lariv.llm_assistant.body`).
- **Dynamic plugin export**: `plugins/llm_assistant/main.go` exports `GetPlugin() core.Plugin` for `.so` loading.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres or API key required).

### 1. Context usage summary and compaction threshold

```go
cu := llmlib.NewContextUsageView(800_000, 1_000_000)
payload := llmlib.ContextUsagePayload(7, cu.Used, cu.Max)

fmt.Println("used:", llmlib.FormatTokenCount(cu.Used))
fmt.Println("max:", llmlib.FormatTokenCount(cu.Max))
fmt.Println("percent:", cu.Percent())
fmt.Println("class:", cu.ProgressClass())
fmt.Println("compact:", cu.AtOrOverThreshold(llmlib.DefaultCompactionThresholdPct))
fmt.Println("payload_used:", payload["used"], "payload_max:", payload["max"])
```

Output:

```text
used: 800k
max: 1M
percent: 80
class: progress-warning
compact: true
payload_used: 800k payload_max: 1M
```

### 2. Registering and listing LLM tools

```go
app := &core.App{}
llmlib.SeedExtensions(app)

noop := func(context.Context, *core.App, llmlib.ToolContext, json.RawMessage) (any, error) {
	return map[string]any{"ok": true}, nil
}
llmlib.RegisterTool(app, llmlib.ToolDefinition{Name: "zeta", Description: "Second", Execute: noop})
llmlib.RegisterTool(app, llmlib.ToolDefinition{Name: "alpha", Description: "First", Execute: noop})

defs := llmlib.ListTools(app)
fmt.Println("first:", defs[0].Name, "second:", defs[1].Name)
fmt.Println("api_tools:", len(llmlib.BuildInteractionTools(app)))
_, found := llmlib.GetTool(app, "alpha")
fmt.Println("found_alpha:", found)
```

Output:

```text
first: alpha second: zeta
api_tools: 2
found_alpha: true
```

### 3. Inferring `PartKind` from a message part payload

```go
textKind, err1 := llmlib.ClassifyPartKind(llmlib.SessionMessagePart{
	Text: &llmlib.PartText{Text: "hello"},
})
fnKind, err2 := llmlib.ClassifyPartKind(llmlib.SessionMessagePart{
	FunctionCall: &llmlib.PartFunctionCall{Name: "run_script"},
})
_, emptyErr := llmlib.ClassifyPartKind(llmlib.SessionMessagePart{})
```

Output:

```text
text <nil>
function_call <nil>
empty_err: true
```

### 4. Model and dummy API key resolution

```go
app := &core.App{}
app.SetItem(&llmlib.Config{
	ChatModel:         "gemini-2.5-pro",
	DummyGeminiAPIKey: "models-only-key",
}, "config", "llm_assistant")

prefs := llmlib.Preferences{}
fmt.Println("chat:", llmlib.ResolveChatModel(app, prefs))
fmt.Println("compactor:", llmlib.ResolveCompactorModel(app, prefs))
fmt.Println("inference_key_empty:", llmlib.ResolveAPIKey(prefs) == "")
fmt.Println("models_key:", llmlib.ResolveDummyAPIKey(app, prefs))
```

Output:

```text
chat: gemini-2.5-pro
compactor: gemini-2.5-pro
inference_key_empty: true
models_key: models-only-key
```

## Key Design Decisions

- **Normalized part schema**: Message parts are split across `session_message_parts` and per-kind payload tables (with nested `session_message_function_response_parts` blobs/file data), avoiding wide sparse rows and enabling single-query transcript loading (`LoadSessionWithMessages`) alongside full multi-query hydration (`LoadSessionMessages`).
- **Interactions API chaining + compaction fence**: `RunTurn` chains turns via `PreviousInteractionID` (`LastInteractionID`). When context fill hits `compaction_threshold_percent`, `CompactSession` writes a `session_compactions` summary fence and resets `context_tokens` to `0`; the summary is injected into `SystemInstruction` whenever `prevID == ""`.
- **Dummy key isolation**: `ResolveDummyAPIKey` falls back to `[llm_assistant].dummyGeminiApiKey` strictly for `ListGeminiModels`; `ResolveAPIKey` checks only `preferences.api_key` and `GEMINI_API_KEY` so inference traffic never hits the zero-budget key.
- **Single-flight `TurnHub` caching & detached turns**: `TurnHub` caches preferences, the `InteractionsClient`, converted tool declarations, and model input token limits (invalidated by `RegisterTool`, `SavePreferences`, or `POST /refresh-cache`). `SessionChat.Send` runs `RunTurn` with `context.WithoutCancel(ctx)` so closing a WebSocket does not cancel an in-flight turn; stopping requires `SessionChat.Stop` (`TurnHub.Cancel`).
- **HITL hook wiring**: HITL binding registration and pending-request coordination live in `lariv.script_env` (`HITLHub`). During `Install`, `lariv.llm_assistant` wires `script_env.services.set_hitl_hooks` to extract the acting user via `users.CurrentUser`, persist audit rows in `llm_assistant.hitl_requests` (failing closed on `INSERT` errors and logging `UPDATE` errors), and broadcast `hitl_request`/`hitl_resolved` events (with `binding_name`) through `TurnHub`. When a pending request is canceled, `OnStatus` updates `hitl_requests.status = 'expired'` using `context.Background()`.
- **80 ms markdown coalescing**: `SessionChat.Stream` buffers `thought_delta` and `text_delta` chunks, re-rendering through `larivmarkdown.RenderSafe` at most once every 80 ms, and flushes with `Partial: false` before tool calls, errors, or `turn_done`.
- **Read-before-edit VNode guard**: `execEditVnode` checks `session_vnode_reads` (`HasReadVnode`) before replacing the first occurrence of `old_text` in a VNode. `execReadVnode` and `execCreateVnode` both record the read SHA-256.
- **In-memory skill archive extraction**: `ImportSkillZip` uses `hashicorp/go-extract` with a custom `skillArchiveTarget`, denying symlinks and enforcing `MaxUploadBytes` without writing temporary files to disk.
- **PostgreSQL NUL sanitization**: `stripNUL` and `sanitizeJSONB` remove raw `0x00` bytes and `\u0000` escapes before inserting into PostgreSQL `text` and `jsonb` columns.

package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivmarkdown "github.com/lariv-in/lariv/plugins/lariv_markdown/lib"
	"github.com/lariv-in/lariv/plugins/llm_assistant/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const (
	fragAssistantTopbarButton = "lariv.llm_assistant.topbar_button"
	assistantTopbarButtonKey  = "llm_assistant.chat"
)

func installTopbarButton(app *core.App) error {
	if err := httplib.Register(app, fragAssistantTopbarButton, httplib.HTMLFragFunc(renderAssistantTopbarButton)); err != nil {
		return err
	}
	return webcomponents.AddTopbarButton(app, webcomponents.TopbarButton{
		Key:      assistantTopbarButtonKey,
		Fragment: fragAssistantTopbarButton,
		Order:    10,
	})
}

func renderAssistantTopbarButton(app *core.App, ctx context.Context) templ.Component {
	fn, ok := app.GetItem[func(context.Context) (int64, string, bool, bool)]("users", "current_user")
	if !ok || fn == nil {
		return nil
	}
	_, role, superuser, signedIn := fn(ctx)
	if !signedIn || (!superuser && role != usersLib.RoleAdmin) {
		return nil
	}
	panelURL := routeHref(app, nameHistoryPanel)
	if panelURL == "" {
		return nil
	}
	var scriptSrc string
	if reg, err := webcomponents.FromApp(app); err == nil {
		if comp, ok := reg["lariv-llm-chat-init"]; ok {
			if src, err := webcomponents.ScriptPath(app, comp); err == nil {
				scriptSrc = src
			}
		}
	}
	return fragments.AssistantTopbarButton(panelURL, scriptSrc)
}

// handleChat redirects to History since the full-page chat UI moved to the sidebar drawer.
func handleChat(app *core.App, w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, routeHref(app, nameHistory), http.StatusSeeOther)
}

func buildChatView(ctx context.Context, app *core.App, pool *pgxpool.Pool, actor usersLib.Actor, sid int64) (*fragments.ChatView, bool, error) {
	var sess Session
	var messages []fragments.ChatMessageView
	if sid > 0 {
		s, rawMsgs, found, err := LoadSessionWithMessages(ctx, pool, sid, actor.UserID, actor.Superuser)
		if err != nil {
			return nil, false, err
		}
		if !found {
			return nil, false, nil
		}
		sess = s
		messages = toChatMessageViews(ctx, app, rawMsgs)
	} else {
		s, err := CreateSession(ctx, pool, actor.UserID, "")
		if err != nil {
			return nil, false, err
		}
		sess = s
	}

	cu := NewContextUsageView(uint32(sess.ContextTokens), DefaultInputTokenLimit)
	hub := GetTurnHub(app)
	running := hub != nil && hub.IsRunning(sess.ID)
	title := strings.TrimSpace(sess.Title)
	if title == "" {
		title = "New Chat"
	}

	return &fragments.ChatView{
		SessionTitle:    title,
		WSURL:           routeHref(app, nameChatWS, sess.ID),
		UploadURL:       routeHref(app, nameChatUpload),
		ExportURL:       routeHref(app, nameSessionExport, sess.ID),
		HistoryPanelURL: routeHref(app, nameHistoryPanel),
		ContextUsed:     FormatTokenCount(cu.Used),
		ContextMax:      FormatTokenCount(cu.Max),
		ContextPercent:  int(cu.Percent()),
		ContextClass:    cu.ProgressClass(),
		Running:         running,
		Messages:        messages,
	}, true, nil
}

// toChatMessageViews converts stored messages into transcript view structs,
// folding consecutive tool-only messages into the preceding model turn so work
// items render together.
func toChatMessageViews(ctx context.Context, app *core.App, raw []MessageWithParts) []fragments.ChatMessageView {
	out := make([]fragments.ChatMessageView, 0, len(raw))
	for _, m := range raw {
		v := fragments.ChatMessageView{
			ID:   m.Message.ID,
			Role: m.Message.Role,
		}
		var thoughtBuf strings.Builder
		var textBuf strings.Builder
		for _, p := range m.Parts {
			switch p.Kind {
			case PartKindText:
				if p.Text == nil || p.Text.Text == "" {
					continue
				}
				if p.Thought {
					thoughtBuf.WriteString(p.Text.Text)
				} else {
					textBuf.WriteString(p.Text.Text)
				}
			case PartKindInlineData:
				if p.InlineData != nil && p.InlineData.DisplayName != "" {
					v.Files = append(v.Files, p.InlineData.DisplayName)
				}
			case PartKindFileData:
				if p.FileData != nil && p.FileData.DisplayName != "" {
					v.Files = append(v.Files, p.FileData.DisplayName)
				}
			case PartKindFunctionCall:
				if p.FunctionCall != nil && p.FunctionCall.Name != "" {
					var rawArgs json.RawMessage
					if p.FunctionCall.Args != nil {
						if b, err := json.Marshal(p.FunctionCall.Args); err == nil {
							rawArgs = b
						}
					}
					body := formatToolComponent(ctx, app, p.FunctionCall.Name, false, rawArgs)
					argsJSON := ""
					if body == nil {
						argsJSON = "{}"
						if len(p.FunctionCall.Args) > 0 {
							if b, err := json.MarshalIndent(p.FunctionCall.Args, "", "  "); err == nil {
								argsJSON = string(b)
							}
						}
					}
					v.Tools = append(v.Tools, fragments.ToolItemView{
						Kind:        "call",
						Name:        p.FunctionCall.Name,
						CallID:      p.FunctionCall.FunctionCallID,
						PayloadJSON: argsJSON,
						Body:        body,
					})
				}
			case PartKindFunctionResponse:
				if p.FunctionResponse != nil && p.FunctionResponse.Name != "" {
					body := formatToolComponent(ctx, app, p.FunctionResponse.Name, true, p.FunctionResponse.Response)
					resText := ""
					if body == nil {
						resText = string(p.FunctionResponse.Response)
						var parsed any
						if json.Unmarshal(p.FunctionResponse.Response, &parsed) == nil {
							if b, err := json.MarshalIndent(parsed, "", "  "); err == nil {
								resText = string(b)
							}
						}
					}
					v.Tools = append(v.Tools, fragments.ToolItemView{
						Kind:        "response",
						Name:        p.FunctionResponse.Name,
						CallID:      p.FunctionResponse.FunctionResponseID,
						PayloadJSON: resText,
						Body:        body,
					})
				}
			}
		}
		if thoughtBuf.Len() > 0 {
			v.Thought = larivmarkdown.RenderSafe(thoughtBuf.String())
		}
		if textBuf.Len() > 0 {
			if v.Role == "user" {
				v.Text = textBuf.String()
			} else {
				v.Text = larivmarkdown.RenderSafe(textBuf.String())
			}
		}
		if v.Text != "" || v.Thought != "" || len(v.Tools) > 0 || len(v.Files) > 0 {
			if len(v.Tools) > 0 && v.Text == "" && v.Thought == "" && len(v.Files) == 0 {
				if len(out) > 0 && out[len(out)-1].Role == "model" {
					out[len(out)-1].Tools = append(out[len(out)-1].Tools, v.Tools...)
					continue
				}
				v.Role = "model"
			}
			out = append(out, v)
		}
	}
	return out
}

func handleHistoryPanel(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	recent, err := ListRecentSessions(r.Context(), pool, actor.UserID, 1)
	if err != nil {
		serverError(w, err)
		return
	}
	var sid int64
	if len(recent) > 0 {
		sid = recent[0].ID
	}
	chatView, found, err := buildChatView(r.Context(), app, pool, actor, sid)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found {
		chatView, _, err = buildChatView(r.Context(), app, pool, actor, 0)
		if err != nil {
			serverError(w, err)
			return
		}
	}
	draftURL := routeHref(app, nameSidebarSession, 0)
	prefix := strings.TrimSuffix(draftURL, "0")
	var prefsURL string
	if actor.Superuser {
		prefsURL = routeHref(app, namePreferences)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Assistant",
		HistoryPanel: &fragments.HistoryPanelView{
			PreferencesURL:    prefsURL,
			SidebarChatPrefix: prefix,
			DraftURL:          draftURL,
			RefreshCacheURL:   routeHref(app, nameRefreshCache),
			Chat:              chatView,
		},
	})
}

func handleSidebarSession(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var sid int64
	if raw := strings.TrimSpace(r.PathValue("id")); raw != "" && raw != "0" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 0 {
			http.Error(w, "invalid session id", http.StatusBadRequest)
			return
		}
		sid = id
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	chatView, found, err := buildChatView(r.Context(), app, pool, actor, sid)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: chatView.SessionTitle,
		Chat:  chatView,
	})
}

func handleChatUpload(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if err := r.ParseMultipartForm(MaxUploadBytes); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "file field is required", http.StatusBadRequest)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxUploadBytes+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(data) > MaxUploadBytes {
		http.Error(w, "file too large", http.StatusRequestEntityTooLarge)
		return
	}
	folder := "general"
	if sid := strings.TrimSpace(r.FormValue("session_id")); sid != "" && sid != "0" {
		folder = "session_" + sid
	}
	name := filepath.Base(header.Filename)
	if name == "" || name == "." {
		name = "upload.bin"
	}
	uid := actor.UserID
	info, err := fsCreateFileAt(r.Context(), app, []string{"chat_attachments", folder}, name, data, &uid, nil)
	if err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":   info.ID,
		"name": info.Name,
		"path": info.SlashPath,
	})
}

var historyColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "title", Label: "Title", Default: true},
	{Key: "updated", Label: "Updated"},
}

func handleRefreshCache(app *core.App, w http.ResponseWriter, r *http.Request) {
	if _, ok := currentActor(app, r); !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if hub := GetTurnHub(app); hub != nil {
		hub.InvalidateCache()
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleHistoryList(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	vals, err := requestValues(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	query := strings.TrimSpace(vals.Get("q"))
	pageNum := webcomponents.ParsePage(vals.Get("page"))
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), historyColumnSpecs)

	m, err := sessionModel(app)
	if err != nil {
		serverError(w, err)
		return
	}
	schema, _ := m.LuceneSchema()

	view := &fragments.HistoryView{
		ActionURL:  routeHref(app, nameHistory),
		NewChatURL: routeHref(app, nameChat),
		ImportURL:  routeHref(app, nameSessionImportGet),
		Query:      query,
		SchemaJSON: schema,
		Columns:    colOpts,
		Enabled:    colEnabled,
		Page:       pageNum,
		PageSize:   pageSize,
		PageHref:   func(p int) string { return listPageHref(routeHref(app, nameHistory), query, colEncoded, p, pageSize) },
	}

	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}

	whereSQL := "TRUE"
	var args []any
	if query != "" {
		pred, err := m.EvaluateLuceneQuery(r.Context(), pool, query)
		if err != nil {
			view.Error = err.Error()
			renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
				Title:        "Chat History",
				Breadcrumbs:  []fragments.Breadcrumb{{Label: "Assistant", Href: routeHref(app, nameChat)}, {Label: "History"}},
				SidebarMenus: buildSidebarMenus(app, actor, "history"),
				History:      view,
			})
			return
		}
		if idField, ok := m.Field("id"); ok {
			subSQL, subArgs, err := m.Select(idField).Where(pred).SQL()
			if err != nil {
				serverError(w, err)
				return
			}
			whereSQL = "id IN (" + subSQL + ")"
			args = append(args, subArgs...)
		}
	}
	args = append(args, actor.UserID)
	whereSQL += fmt.Sprintf(" AND user_id = $%d", len(args))

	var total int
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM `+tableSessions+` WHERE `+whereSQL, args...).Scan(&total); err != nil {
		serverError(w, err)
		return
	}
	totalPages := webcomponents.PageCount(int64(total), pageSize)
	if pageNum > totalPages {
		pageNum = totalPages
	}
	offset := (pageNum - 1) * pageSize

	selectCols := []string{"id"}
	if colEnabled["title"] {
		selectCols = append(selectCols, "title")
	}
	if colEnabled["updated"] {
		selectCols = append(selectCols, "updated_at")
	}
	listArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := pool.Query(r.Context(), fmt.Sprintf(`
		SELECT %s
		FROM %s
		WHERE %s
		ORDER BY updated_at DESC, id DESC
		LIMIT $%d OFFSET $%d
	`, strings.Join(selectCols, ", "), tableSessions, whereSQL, len(args)+1, len(args)+2), listArgs...)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()

	chatBase := routeHref(app, nameChat)
	for rows.Next() {
		var id int64
		var title string
		var updatedAt Session
		dests := []any{&id}
		if colEnabled["title"] {
			dests = append(dests, &title)
		}
		if colEnabled["updated"] {
			dests = append(dests, &updatedAt.UpdatedAt)
		}
		if err := rows.Scan(dests...); err != nil {
			serverError(w, err)
			return
		}
		if colEnabled["title"] && strings.TrimSpace(title) == "" {
			title = fmt.Sprintf("Session #%d", id)
		}
		view.Rows = append(view.Rows, fragments.SessionRowView{
			ID:        id,
			Title:     title,
			UpdatedAt: updatedAt.UpdatedAt,
			Href:      fmt.Sprintf("%s?session=%d", chatBase, id),
			DeleteURL: routeHref(app, nameSessionDelete, id),
		})
	}
	view.Page = pageNum
	view.TotalPages = totalPages
	view.TotalCount = total

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:        "Chat History",
		Breadcrumbs:  []fragments.Breadcrumb{{Label: "Assistant", Href: routeHref(app, nameChat)}, {Label: "History"}},
		SidebarMenus: buildSidebarMenus(app, actor, "history"),
		History:      view,
	})
}

func handleSessionDelete(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := DeleteSession(r.Context(), pool, id, actor.UserID, actor.Superuser); err != nil {
		serverError(w, err)
		return
	}
	http.Redirect(w, r, routeHref(app, nameHistory), http.StatusSeeOther)
}

func handleChatExport(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	data, filename, found, err := ExportChatJSON(r.Context(), pool, id, actor.UserID, actor.Superuser)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	_, _ = w.Write(data)
}

func handleChatImportGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Import Chat",
		Modal: true,
		Breadcrumbs: []fragments.Breadcrumb{
			{Label: "Assistant", Href: routeHref(app, nameChat)},
			{Label: "History", Href: routeHref(app, nameHistory)},
			{Label: "Import"},
		},
		SidebarMenus: buildSidebarMenus(app, actor, "history"),
		ChatImport: &fragments.ChatImportView{
			ActionURL: routeHref(app, nameSessionImportPost),
		},
	})
}

func handleChatImportPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	view := &fragments.ChatImportView{ActionURL: routeHref(app, nameSessionImportPost)}
	renderErr := func(msg string) {
		view.Error = msg
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Import Chat",
			Breadcrumbs: []fragments.Breadcrumb{
				{Label: "Assistant", Href: routeHref(app, nameChat)},
				{Label: "History", Href: routeHref(app, nameHistory)},
				{Label: "Import"},
			},
			SidebarMenus: buildSidebarMenus(app, actor, "history"),
			ChatImport:   view,
		})
	}
	if err := r.ParseMultipartForm(MaxUploadBytes); err != nil {
		renderErr(err.Error())
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		renderErr("Please select a JSON file.")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxUploadBytes+1))
	if err != nil {
		renderErr(err.Error())
		return
	}
	if len(data) > MaxUploadBytes {
		renderErr("File is too large.")
		return
	}
	exp, err := parseChatExport(data)
	if err != nil {
		renderErr(err.Error())
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if _, err := importChatExport(r.Context(), pool, actor.UserID, exp); err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routeHref(app, nameHistory), http.StatusSeeOther)
}

var _ = httplib.MethodQuery

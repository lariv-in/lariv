package lib

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "llm_assistant"

const (
	nameChat            = "chat"
	nameChatWS          = "ws"
	nameChatUpload      = "chat_upload"
	nameRefreshCache    = "refresh_cache"
	nameHistoryPanel    = "history_panel"
	nameSidebarSession  = "sidebar_session"
	nameHistory         = "history"
	nameHistoryQuery    = "history_query"
	nameSessionDelete     = "session_delete"
	nameSessionExport     = "session_export"
	nameSessionImportGet  = "session_import"
	nameSessionImportPost = "session_import_post"
	nameSkills          = "skills"
	nameSkillsQuery     = "skills_query"
	nameSkillCreateGet  = "skill_create"
	nameSkillCreatePost = "skill_create_post"
	nameSkillImportGet  = "skill_import"
	nameSkillImportPost = "skill_import_post"
	nameSkillDetail     = "skill_detail"
	nameSkillEditGet    = "skill_edit"
	nameSkillEditPost   = "skill_edit_post"
	nameSkillDeleteGet  = "skill_delete"
	nameSkillDeletePost = "skill_delete_post"
	nameSkillExport     = "skill_export"
	namePreferences     = "preferences"
	namePreferencesPost = "preferences_post"
	nameUsage           = "usage"
	nameUsageCalendar   = "usage_calendar"
)

type routeHandlerFunc func(*core.App, http.ResponseWriter, *http.Request)

type routeSpec struct {
	name    string
	method  string
	path    string
	handler func(*core.App) (http.Handler, error)
}

// authHandler wraps fn with users.guards.auth (if installed) and rejects
// non-superuser accounts whose role is still RoleUnassigned.
func authHandler(fn routeHandlerFunc) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if actor, ok := currentActor(a, r); ok && !actor.Superuser && actor.Role == usersLib.RoleUnassigned {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			fn(a, w, r)
		})
		if ok && guard != nil {
			return guard(a, inner), nil
		}
		return inner, nil
	}
}

func routeSpecs() []routeSpec {
	return []routeSpec{
		{nameChat, http.MethodGet, "/dashboard/llm-assistant", authHandler(handleChat)},
		{nameChatWS, http.MethodGet, "/dashboard/llm-assistant/ws/{id}", authHandler(handleWS)},
		{nameChatUpload, http.MethodPost, "/dashboard/llm-assistant/chat-upload", authHandler(handleChatUpload)},
		{nameRefreshCache, http.MethodPost, "/dashboard/llm-assistant/refresh-cache", authHandler(handleRefreshCache)},
		{nameHistoryPanel, http.MethodGet, "/dashboard/llm-assistant/history-panel", authHandler(handleHistoryPanel)},
		{nameSidebarSession, http.MethodGet, "/dashboard/llm-assistant/sidebar-chat/{id}", authHandler(handleSidebarSession)},
		{nameHistory, http.MethodGet, "/dashboard/llm-assistant/history", authHandler(handleHistoryList)},
		{nameHistoryQuery, httplib.MethodQuery, "/dashboard/llm-assistant/history", authHandler(handleHistoryList)},
		{nameSessionDelete, http.MethodDelete, "/dashboard/llm-assistant/history/{id}", authHandler(handleSessionDelete)},
		{nameSessionImportGet, http.MethodGet, "/dashboard/llm-assistant/history/import", authHandler(handleChatImportGet)},
		{nameSessionImportPost, http.MethodPost, "/dashboard/llm-assistant/history/import", authHandler(handleChatImportPost)},
		{nameSessionExport, http.MethodGet, "/dashboard/llm-assistant/history/{id}/export", authHandler(handleChatExport)},
		{nameSkills, http.MethodGet, "/dashboard/llm-assistant/skills", authHandler(handleSkillsList)},
		{nameSkillsQuery, httplib.MethodQuery, "/dashboard/llm-assistant/skills", authHandler(handleSkillsList)},
		{nameSkillCreateGet, http.MethodGet, "/dashboard/llm-assistant/skills/new", authHandler(handleSkillCreateGet)},
		{nameSkillCreatePost, http.MethodPost, "/dashboard/llm-assistant/skills/new", authHandler(handleSkillCreatePost)},
		{nameSkillImportGet, http.MethodGet, "/dashboard/llm-assistant/skills/import", authHandler(handleSkillImportGet)},
		{nameSkillImportPost, http.MethodPost, "/dashboard/llm-assistant/skills/import", authHandler(handleSkillImportPost)},
		{nameSkillDetail, http.MethodGet, "/dashboard/llm-assistant/skills/{id}", authHandler(handleSkillDetail)},
		{nameSkillEditGet, http.MethodGet, "/dashboard/llm-assistant/skills/{id}/edit", authHandler(handleSkillEditGet)},
		{nameSkillEditPost, http.MethodPut, "/dashboard/llm-assistant/skills/{id}/edit", authHandler(handleSkillEditPost)},
		{nameSkillDeleteGet, http.MethodGet, "/dashboard/llm-assistant/skills/{id}/delete", authHandler(handleSkillDeleteGet)},
		{nameSkillDeletePost, http.MethodDelete, "/dashboard/llm-assistant/skills/{id}/delete", authHandler(handleSkillDeletePost)},
		{nameSkillExport, http.MethodGet, "/dashboard/llm-assistant/skills/{id}/export", authHandler(handleSkillExportZip)},
		{namePreferences, http.MethodGet, "/dashboard/llm-assistant/preferences", authHandler(handlePrefsGet)},
		{namePreferencesPost, http.MethodPut, "/dashboard/llm-assistant/preferences", authHandler(handlePrefsPost)},
		{nameUsage, http.MethodGet, "/dashboard/llm-assistant/usage", authHandler(handleUsageGet)},
		{nameUsageCalendar, http.MethodGet, "/dashboard/llm-assistant/usage/calendar", authHandler(handleUsageCalendar)},
	}
}

func installRoutes(app *core.App) error {
	for _, spec := range routeSpecs() {
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, spec.handler); err != nil {
			return err
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), spec.handler); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), spec.handler); err != nil {
				return err
			}
		}
	}
	return nil
}

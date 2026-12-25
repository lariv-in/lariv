package lib

import (
	"context"
	"fmt"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/llm_assistant/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func populatePreferencesViewOptions(ctx context.Context, app *core.App, prefs Preferences, view *fragments.PreferencesView) {
	seen := map[string]struct{}{}
	addModel := func(opt fragments.ModelOptionView) {
		opt.Value = strings.TrimSpace(opt.Value)
		if opt.Value == "" {
			return
		}
		if _, ok := seen[opt.Value]; ok {
			return
		}
		seen[opt.Value] = struct{}{}
		if strings.TrimSpace(opt.Label) == "" {
			opt.Label = opt.Value
		}
		view.ModelOptions = append(view.ModelOptions, opt)
	}

	if apiKey := ResolveDummyAPIKey(app, prefs); apiKey != "" {
		if models, err := ListGeminiModels(ctx, apiKey); err == nil {
			for _, m := range models {
				addModel(fragments.ModelOptionView{
					Value:       m.ID,
					Label:       m.DisplayName,
					Description: m.Description,
				})
			}
		}
	}
	for _, fallback := range []string{GetConfig(app).ChatModel, DefaultChatModel, view.ChatModel, view.CompactorModel} {
		if fallback != "" {
			addModel(fragments.ModelOptionView{
				Value:       fallback,
				Label:       fallback,
				Description: fallback,
			})
		}
	}

	if pickerBase, err := httplib.Path(app, "filesystem", "select"); err == nil && pickerBase != "" {
		view.ChatAttachmentsParentHref = pickerBase + "?for=chat-attachments-parent"
	}
	if view.ChatAttachmentsParentID != "" {
		if id, err := strconv.ParseInt(view.ChatAttachmentsParentID, 10, 64); err == nil && id > 0 {
			if node, found, err := fsGetNode(ctx, app, id); err == nil && found {
				if node.SlashPath != "" {
					view.ChatAttachmentsParentDisplay = node.SlashPath
				} else {
					view.ChatAttachmentsParentDisplay = node.Name
				}
			}
		}
	}
}

func handlePrefsGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !actor.Superuser {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	prefs, err := LoadPreferences(r.Context(), pool)
	if err != nil {
		serverError(w, err)
		return
	}
	parentIDStr := ""
	if prefs.ChatAttachmentsParentID != nil {
		parentIDStr = strconv.FormatInt(*prefs.ChatAttachmentsParentID, 10)
	}
	prefView := &fragments.PreferencesView{
		ActionURL:               routeHref(app, namePreferencesPost),
		APIKey:                  prefs.APIKey,
		ChatModel:               ResolveChatModel(app, prefs),
		CSEAPIKey:               prefs.CSEAPIKey,
		CSECX:                   prefs.CSECX,
		CompactorModel:          ResolveCompactorModel(app, prefs),
		CompactionThresholdPct:  strconv.FormatInt(int64(prefs.CompactionThresholdPct), 10),
		MaxOutputTokens:         strconv.FormatInt(int64(prefs.MaxOutputTokens), 10),
		ChatAttachmentsParentID: parentIDStr,
		SMTPHost:                prefs.SMTPHost,
		SMTPPort:                prefs.SMTPPort,
		SMTPUsername:            prefs.SMTPUsername,
		SMTPPassword:            prefs.SMTPPassword,
		SMTPFrom:                prefs.SMTPFrom,
		Saved:                   r.URL.Query().Get("saved") == "1",
	}
	populatePreferencesViewOptions(r.Context(), app, prefs, prefView)
	page := fragments.Page{
		Title:        "Assistant Preferences",
		Breadcrumbs:  []fragments.Breadcrumb{{Label: "Assistant", Href: routeHref(app, nameChat)}, {Label: "Preferences"}},
		SidebarMenus: buildSidebarMenus(app, actor, "preferences"),
		Preferences:  prefView,
	}
	renderPage(app, w, r, http.StatusOK, page)
}

func handlePrefsPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !actor.Superuser {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	vals, err := requestValues(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	view := &fragments.PreferencesView{
		ActionURL:               routeHref(app, namePreferencesPost),
		APIKey:                  strings.TrimSpace(vals.Get("api_key")),
		ChatModel:               strings.TrimSpace(vals.Get("chat_model")),
		CSEAPIKey:               strings.TrimSpace(vals.Get("cse_api_key")),
		CSECX:                   strings.TrimSpace(vals.Get("cse_cx")),
		CompactorModel:          strings.TrimSpace(vals.Get("compactor_model")),
		CompactionThresholdPct:  strings.TrimSpace(vals.Get("compaction_threshold_percent")),
		MaxOutputTokens:         strings.TrimSpace(vals.Get("max_output_tokens")),
		ChatAttachmentsParentID: strings.TrimSpace(vals.Get("chat_attachments_parent_id")),
		SMTPHost:                strings.TrimSpace(vals.Get("smtp_host")),
		SMTPPort:                strings.TrimSpace(vals.Get("smtp_port")),
		SMTPUsername:            strings.TrimSpace(vals.Get("smtp_username")),
		SMTPPassword:            strings.TrimSpace(vals.Get("smtp_password")),
		SMTPFrom:                strings.TrimSpace(vals.Get("smtp_from")),
	}

	var threshold int32 = DefaultCompactionThresholdPct
	if view.CompactionThresholdPct != "" {
		v, err := strconv.ParseInt(view.CompactionThresholdPct, 10, 32)
		if err != nil || v < 1 || v > 100 {
			view.Error = "Compaction threshold must be between 1 and 100."
		} else {
			threshold = int32(v)
		}
	}
	var maxOut int32 = DefaultChatMaxOutputTokens
	if view.Error == "" && view.MaxOutputTokens != "" {
		v, err := strconv.ParseInt(view.MaxOutputTokens, 10, 32)
		if err != nil || v < 1 {
			view.Error = "Max output tokens must be a positive integer."
		} else {
			maxOut = int32(v)
		}
	}
	var parentID *int64
	if view.Error == "" && view.ChatAttachmentsParentID != "" {
		v, err := strconv.ParseInt(view.ChatAttachmentsParentID, 10, 64)
		if err != nil || v <= 0 {
			view.Error = "Chat attachments parent ID must be a positive integer."
		} else {
			parentID = &v
		}
	}
	if view.Error == "" && view.SMTPPort != "" {
		v, err := strconv.Atoi(view.SMTPPort)
		if err != nil || v < 1 || v > 65535 {
			view.Error = "SMTP port must be between 1 and 65535."
		}
	}
	if view.Error == "" && view.SMTPFrom != "" {
		if _, err := mail.ParseAddress(view.SMTPFrom); err != nil {
			view.Error = "SMTP from address must be a valid email address."
		}
	}

	if view.Error != "" {
		populatePreferencesViewOptions(r.Context(), app, Preferences{APIKey: view.APIKey}, view)
		page := fragments.Page{
			Title:        "Assistant Preferences",
			Breadcrumbs:  []fragments.Breadcrumb{{Label: "Assistant", Href: routeHref(app, nameChat)}, {Label: "Preferences"}},
			SidebarMenus: buildSidebarMenus(app, actor, "preferences"),
			Preferences:  view,
		}
		renderPage(app, w, r, http.StatusUnprocessableEntity, page)
		return
	}

	pool, err := dbPool(app)
	if err != nil {
		view.Error = err.Error()
		populatePreferencesViewOptions(r.Context(), app, Preferences{APIKey: view.APIKey}, view)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "Assistant Preferences",
			Breadcrumbs:  []fragments.Breadcrumb{{Label: "Assistant", Href: routeHref(app, nameChat)}, {Label: "Preferences"}},
			SidebarMenus: buildSidebarMenus(app, actor, "preferences"),
			Preferences:  view,
		})
		return
	}
	err = SavePreferences(r.Context(), pool, Preferences{
		APIKey:                  view.APIKey,
		ChatModel:               view.ChatModel,
		CSEAPIKey:               view.CSEAPIKey,
		CSECX:                   view.CSECX,
		CompactorModel:          view.CompactorModel,
		CompactionThresholdPct:  threshold,
		MaxOutputTokens:         maxOut,
		ChatAttachmentsParentID: parentID,
		SMTPHost:                view.SMTPHost,
		SMTPPort:                view.SMTPPort,
		SMTPUsername:            view.SMTPUsername,
		SMTPPassword:            view.SMTPPassword,
		SMTPFrom:                view.SMTPFrom,
	})
	if err == nil {
		if hub := GetTurnHub(app); hub != nil {
			hub.InvalidateCache()
		}
	}
	if err != nil {
		view.Error = err.Error()
		populatePreferencesViewOptions(r.Context(), app, Preferences{APIKey: view.APIKey}, view)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "Assistant Preferences",
			Breadcrumbs:  []fragments.Breadcrumb{{Label: "Assistant", Href: routeHref(app, nameChat)}, {Label: "Preferences"}},
			SidebarMenus: buildSidebarMenus(app, actor, "preferences"),
			Preferences:  view,
		})
		return
	}
	http.Redirect(w, r, routeHref(app, namePreferences)+"?saved=1", http.StatusSeeOther)
}

func handleUsageGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !actor.Superuser {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	cal, err := loadUsageFromRequest(app, actor, r)
	if err != nil {
		serverError(w, err)
		return
	}
	page := fragments.Page{
		Title:        "Token Usage",
		Breadcrumbs:  []fragments.Breadcrumb{{Label: "Assistant", Href: routeHref(app, nameChat)}, {Label: "Usage"}},
		SidebarMenus: buildSidebarMenus(app, actor, "usage"),
		Usage:        buildUsageView(app, cal),
	}
	renderPage(app, w, r, http.StatusOK, page)
}

func handleUsageCalendar(app *core.App, w http.ResponseWriter, r *http.Request) {
	handleUsageGet(app, w, r)
}

func loadUsageFromRequest(app *core.App, actor usersLib.Actor, r *http.Request) (UsageMonthCalendar, error) {
	now := time.Now().UTC()
	year := now.Year()
	month := now.Month()
	if y, err := strconv.Atoi(r.URL.Query().Get("year")); err == nil && y >= 2000 && y <= 2100 {
		year = y
	}
	if m, err := strconv.Atoi(r.URL.Query().Get("month")); err == nil && m >= 1 && m <= 12 {
		month = time.Month(m)
	}
	pool, err := dbPool(app)
	if err != nil {
		return UsageMonthCalendar{}, err
	}
	return LoadUsageCalendar(r.Context(), pool, actor.UserID, year, month)
}

func buildUsageView(app *core.App, cal UsageMonthCalendar) *fragments.UsageView {
	base, _ := httplib.Path(app, routeOwner, nameUsage)
	weeks := make([]fragments.UsageWeekRow, 0, len(cal.Weeks))
	for _, w := range cal.Weeks {
		days := make([]fragments.UsageDayView, 0, len(w))
		for _, d := range w {
			days = append(days, fragments.UsageDayView{
				Day:     d.Day,
				InMonth: d.InMonth,
				Tokens:  d.Tokens,
				Level:   d.Level,
			})
		}
		weeks = append(weeks, fragments.UsageWeekRow{Days: days})
	}
	return &fragments.UsageView{
		Label:       cal.Label,
		TotalTokens: cal.TotalTokens,
		PrevURL:     fmt.Sprintf("%s?year=%d&month=%d", base, cal.PrevYear, cal.PrevMonth),
		NextURL:     fmt.Sprintf("%s?year=%d&month=%d", base, cal.NextYear, cal.NextMonth),
		Weeks:       weeks,
	}
}

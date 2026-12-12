package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	larivmarkdown "github.com/lariv-in/lariv/plugins/lariv_markdown/lib"
	"github.com/lariv-in/lariv/plugins/llm_assistant/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func checkToolError(raw json.RawMessage) (templ.Component, bool) {
	var errObj struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &errObj) == nil && errObj.Error != "" {
		return fragments.ToolErrorView(errObj.Error), true
	}
	return nil, false
}

func vnodeDetailHref(id int64) string {
	if id <= 0 {
		return ""
	}
	return fmt.Sprintf("/dashboard/filesystem/%d", id)
}

func skillDetailHref(app *core.App, id int64) string {
	if app == nil || id <= 0 {
		return ""
	}
	return routeHref(app, nameSkillDetail, id)
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm %ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	return fmt.Sprintf("%dd %dh", days, hours)
}

func formatByteSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}

func formatCurrentDatetimeResponse(ctx context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	if errComp, isErr := checkToolError(raw); isErr {
		return errComp, nil
	}
	var resp struct {
		UTC   string `json:"utc"`
		Local string `json:"local"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	ts := resp.UTC
	if ts == "" {
		ts = resp.Local
	}
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return nil, err
	}
	loc := usersLib.LocationFromContext(ctx)
	localStr := t.In(loc).Format("2006-01-02 15:04:05 MST")
	sinceStr := formatDuration(time.Since(t))
	return fragments.ToolCurrentDatetime(localStr, sinceStr), nil
}

func formatAttachedFilesResponse(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	if errComp, isErr := checkToolError(raw); isErr {
		return errComp, nil
	}
	var resp struct {
		Files []struct {
			VNodeID  int64  `json:"vnode_id"`
			Name     string `json:"name"`
			MimeType string `json:"mime_type"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	rows := make([]fragments.AttachedFileRow, 0, len(resp.Files))
	for _, f := range resp.Files {
		rows = append(rows, fragments.AttachedFileRow{
			VNodeID:  f.VNodeID,
			Name:     f.Name,
			MimeType: f.MimeType,
			Href:     vnodeDetailHref(f.VNodeID),
		})
	}
	return fragments.ToolAttachedFiles(rows), nil
}

func formatDownloadFileArgs(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	var args struct {
		URL             string `json:"url"`
		DestinationPath string `json:"destination_path"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	return fragments.ToolDownloadFileArgs(args.URL, args.DestinationPath), nil
}

func formatDownloadFileResponse(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	if errComp, isErr := checkToolError(raw); isErr {
		return errComp, nil
	}
	var resp struct {
		ID    int64  `json:"id"`
		Path  string `json:"path"`
		Bytes int64  `json:"bytes"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	return fragments.ToolDownloadFileResult(resp.ID, resp.Path, formatByteSize(resp.Bytes), vnodeDetailHref(resp.ID)), nil
}

func formatGoogleSearchArgs(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	var args struct {
		Query string `json:"query"`
		Num   int    `json:"num"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	return fragments.ToolGoogleSearchArgs(args.Query, args.Num), nil
}

func formatGoogleSearchResponse(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	if errComp, isErr := checkToolError(raw); isErr {
		return errComp, nil
	}
	var resp struct {
		Results []fragments.GoogleSearchResultRow `json:"results"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	return fragments.ToolGoogleSearchResult(resp.Results), nil
}

func formatReadWebpageArgs(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	var args struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	return fragments.ToolReadWebpageArgs(args.URL), nil
}

func formatReadWebpageResponse(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	if errComp, isErr := checkToolError(raw); isErr {
		return errComp, nil
	}
	var resp struct {
		URL  string `json:"url"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	return fragments.ToolReadWebpageResult(resp.URL, resp.Text), nil
}

func formatListScriptEnvResponse(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	if errComp, isErr := checkToolError(raw); isErr {
		return errComp, nil
	}
	var resp struct {
		Names []string `json:"names"`
		Docs  []string `json:"docs"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	var rows []fragments.ScriptEnvRow
	if len(resp.Docs) > 0 {
		for i, doc := range resp.Docs {
			name := ""
			if i < len(resp.Names) {
				name = resp.Names[i]
			} else if idx := strings.IndexAny(doc, "( \t"); idx > 0 {
				name = doc[:idx]
			}
			rows = append(rows, fragments.ScriptEnvRow{Name: name, Doc: doc})
		}
	} else {
		for _, name := range resp.Names {
			rows = append(rows, fragments.ScriptEnvRow{Name: name})
		}
	}
	return fragments.ToolListScriptEnv(rows), nil
}

func formatGetScriptEnvArgs(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	var args struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	return fragments.ToolGetScriptEnvArgs(args.Name), nil
}

func formatGetScriptEnvResponse(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	if errComp, isErr := checkToolError(raw); isErr {
		return errComp, nil
	}
	var resp struct {
		Name string `json:"name"`
		Doc  string `json:"doc"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	return fragments.ToolGetScriptEnvResult(resp.Name, resp.Doc), nil
}

func formatRunScriptArgs(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	var args struct {
		Source string `json:"source"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	return fragments.ToolRunScriptArgs(args.Source), nil
}

func formatListSkillsResponse(_ context.Context, app *core.App, raw json.RawMessage) (templ.Component, error) {
	if errComp, isErr := checkToolError(raw); isErr {
		return errComp, nil
	}
	var resp struct {
		Skills []struct {
			ID          int64  `json:"id"`
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	rows := make([]fragments.SkillSummaryRow, 0, len(resp.Skills))
	for _, s := range resp.Skills {
		rows = append(rows, fragments.SkillSummaryRow{
			ID:          s.ID,
			Name:        s.Name,
			Description: s.Description,
			Href:        skillDetailHref(app, s.ID),
		})
	}
	return fragments.ToolListSkills(rows), nil
}

func formatGetSkillDetailArgs(_ context.Context, app *core.App, raw json.RawMessage) (templ.Component, error) {
	var args struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	return fragments.ToolSkillIDArgs(args.ID, skillDetailHref(app, args.ID)), nil
}

func formatGetSkillDetailResponse(_ context.Context, app *core.App, raw json.RawMessage) (templ.Component, error) {
	if errComp, isErr := checkToolError(raw); isErr {
		return errComp, nil
	}
	var resp struct {
		ID          int64            `json:"id"`
		Name        string           `json:"name"`
		Description string           `json:"description"`
		Content     string           `json:"content"`
		Files       []fsLib.NodeInfo `json:"files"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	files := make([]fragments.SkillLinkedFileRow, 0, len(resp.Files))
	for _, f := range resp.Files {
		files = append(files, fragments.SkillLinkedFileRow{
			ID:   f.ID,
			Name: f.Name,
			Path: f.SlashPath,
			Href: vnodeDetailHref(f.ID),
		})
	}
	return fragments.ToolSkillDetail(fragments.SkillDetailToolView{
		ID:              resp.ID,
		Name:            resp.Name,
		Description:     resp.Description,
		RenderedContent: larivmarkdown.RenderSafe(resp.Content),
		Href:            skillDetailHref(app, resp.ID),
		Files:           files,
	}), nil
}

func formatCreateSkillArgs(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
	var args struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Content     string `json:"content"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	return fragments.ToolSkillMutationArgs(0, false, "", args.Name, args.Description, larivmarkdown.RenderSafe(args.Content)), nil
}

func formatCreateSkillResponse(_ context.Context, app *core.App, raw json.RawMessage) (templ.Component, error) {
	if errComp, isErr := checkToolError(raw); isErr {
		return errComp, nil
	}
	var resp struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	return fragments.ToolSkillMutationResult(resp.ID, resp.Name, skillDetailHref(app, resp.ID), "Created"), nil
}

func formatEditSkillArgs(_ context.Context, app *core.App, raw json.RawMessage) (templ.Component, error) {
	var args struct {
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Content     string `json:"content"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	return fragments.ToolSkillMutationArgs(args.ID, true, skillDetailHref(app, args.ID), args.Name, args.Description, larivmarkdown.RenderSafe(args.Content)), nil
}

func formatEditSkillResponse(_ context.Context, app *core.App, raw json.RawMessage) (templ.Component, error) {
	if errComp, isErr := checkToolError(raw); isErr {
		return errComp, nil
	}
	var resp struct {
		ID      int64 `json:"id"`
		Updated bool  `json:"updated"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	return fragments.ToolSkillMutationResult(resp.ID, "", skillDetailHref(app, resp.ID), "Updated"), nil
}

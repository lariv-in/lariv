package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
)

var (
	reScriptStyle = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	reHTMLTag     = regexp.MustCompile(`(?s)<[^>]+>`)
	reWhitespace  = regexp.MustCompile(`[ \t\r\f]+`)
	reMultiNL     = regexp.MustCompile(`\n{3,}`)
)

func getCurrentDatetimeTool() ToolDefinition {
	return ToolDefinition{
		Name:        "get_current_datetime",
		Description: "Return the current UTC and local server date and time in RFC3339 format.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Execute: func(_ context.Context, _ *core.App, _ ToolContext, _ json.RawMessage) (any, error) {
			now := time.Now()
			return map[string]any{
				"utc":   now.UTC().Format(time.RFC3339),
				"local": now.Format(time.RFC3339),
			}, nil
		},
		FormatResponse: formatCurrentDatetimeResponse,
	}
}

func googleSearchTool() ToolDefinition {
	return ToolDefinition{
		Name:        "google_search",
		Description: "Search the web using Google Custom Search (requires CSE API key and CX in Assistant Preferences).",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"query"},
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "description": "Search query"},
				"num":   map[string]any{"type": "integer", "description": "Max results (1-20, default 5)"},
			},
		},
		Execute: func(ctx context.Context, app *core.App, _ ToolContext, raw json.RawMessage) (any, error) {
			var args struct {
				Query string `json:"query"`
				Num   int    `json:"num"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			if strings.TrimSpace(args.Query) == "" {
				return nil, errors.New("query is required")
			}
			if args.Num <= 0 {
				args.Num = 5
			} else if args.Num > GoogleSearchResultLimitCap {
				args.Num = GoogleSearchResultLimitCap
			}

			pool, _ := dbPool(app)
			prefs, err := LoadPreferences(ctx, pool)
			if err != nil {
				return nil, err
			}
			if strings.TrimSpace(prefs.CSEAPIKey) == "" || strings.TrimSpace(prefs.CSECX) == "" {
				return nil, errors.New("Google CSE API key and CX are not configured in Assistant Preferences")
			}

			u := fmt.Sprintf("https://www.googleapis.com/customsearch/v1?key=%s&cx=%s&q=%s&num=%d",
				url.QueryEscape(prefs.CSEAPIKey),
				url.QueryEscape(prefs.CSECX),
				url.QueryEscape(args.Query),
				min(args.Num, 10),
			)
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
			if err != nil {
				return nil, err
			}
			resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			if err != nil {
				return nil, err
			}
			if resp.StatusCode >= 400 {
				return nil, fmt.Errorf("CSE HTTP %d: %s", resp.StatusCode, string(body))
			}
			var parsed struct {
				Items []struct {
					Title   string `json:"title"`
					Link    string `json:"link"`
					Snippet string `json:"snippet"`
				} `json:"items"`
			}
			if err := json.Unmarshal(body, &parsed); err != nil {
				return nil, err
			}
			return map[string]any{"results": parsed.Items}, nil
		},
		FormatArgs:     formatGoogleSearchArgs,
		FormatResponse: formatGoogleSearchResponse,
	}
}

func readWebpageTool() ToolDefinition {
	return ToolDefinition{
		Name:        "read_webpage",
		Description: "Fetch a public HTTP/HTTPS webpage and extract readable plain text.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"url"},
			"properties": map[string]any{
				"url": map[string]any{"type": "string", "description": "HTTP or HTTPS URL"},
			},
		},
		Execute: func(ctx context.Context, _ *core.App, _ ToolContext, raw json.RawMessage) (any, error) {
			var args struct {
				URL string `json:"url"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			u, err := url.Parse(strings.TrimSpace(args.URL))
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
				return nil, errors.New("url must be http or https")
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("User-Agent", "LarivAssistant/1.0")
			resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
			if err != nil {
				return nil, err
			}
			if resp.StatusCode >= 400 {
				return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
			}
			txt := stripHTMLToText(string(body))
			if len(txt) > WebpageTextCharLimit {
				txt = txt[:WebpageTextCharLimit] + "\n...[truncated]"
			}
			return map[string]any{
				"url":  u.String(),
				"text": txt,
			}, nil
		},
		FormatArgs:     formatReadWebpageArgs,
		FormatResponse: formatReadWebpageResponse,
	}
}

// stripHTMLToText removes script/style blocks and tags and collapses excess whitespace.
func stripHTMLToText(raw string) string {
	s := reScriptStyle.ReplaceAllString(raw, " ")
	s = reHTMLTag.ReplaceAllString(s, "\n")
	s = reWhitespace.ReplaceAllString(s, " ")
	s = reMultiNL.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

func downloadFileTool() ToolDefinition {
	return ToolDefinition{
		Name:        "download_file",
		Description: "Download a file from an HTTP/HTTPS URL and save it into the virtual filesystem at destination_path.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"url", "destination_path"},
			"properties": map[string]any{
				"url":              map[string]any{"type": "string", "description": "Source URL"},
				"destination_path": map[string]any{"type": "string", "description": "Target VNode path (e.g. /downloads/report.pdf)"},
			},
		},
		Execute: func(ctx context.Context, app *core.App, tc ToolContext, raw json.RawMessage) (any, error) {
			var args struct {
				URL             string `json:"url"`
				DestinationPath string `json:"destination_path"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			u, err := url.Parse(strings.TrimSpace(args.URL))
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
				return nil, errors.New("url must be http or https")
			}
			segs, name, err := splitDirAndName(args.DestinationPath)
			if err != nil {
				return nil, err
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
			if err != nil {
				return nil, err
			}
			resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()
			if resp.StatusCode >= 400 {
				return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
			}
			data, err := io.ReadAll(io.LimitReader(resp.Body, MaxUploadBytes+1))
			if err != nil {
				return nil, err
			}
			if len(data) > MaxUploadBytes {
				return nil, fmt.Errorf("file exceeds %d bytes", MaxUploadBytes)
			}
			var owner *int64
			if tc.UserID > 0 {
				owner = &tc.UserID
			}
			info, err := fsCreateFileAt(ctx, app, segs, name, data, owner, nil)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"id":    info.ID,
				"path":  info.SlashPath,
				"bytes": len(data),
			}, nil
		},
		FormatArgs:     formatDownloadFileArgs,
		FormatResponse: formatDownloadFileResponse,
	}
}

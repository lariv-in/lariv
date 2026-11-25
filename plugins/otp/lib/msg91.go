package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	msg91BaseURL = "https://control.msg91.com/api/v5"
	msg91Timeout = 15 * time.Second
)

type msg91Client struct {
	authKey string
	http    *http.Client
}

func newMSG91Client(authKey string) *msg91Client {
	return &msg91Client{authKey: authKey, http: &http.Client{Timeout: msg91Timeout}}
}

// sendSMSFlow posts to the MSG91 Flow API and returns the decoded JSON response.
func (c *msg91Client) sendSMSFlow(ctx context.Context, templateID string, recipients []map[string]any, realTimeResponse bool) (map[string]any, error) {
	payload := map[string]any{
		"template_id": templateID,
		"short_url":   "1",
		"recipients":  recipients,
	}
	if realTimeResponse {
		payload["realTimeResponse"] = "1"
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, msg91BaseURL+"/flow", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("authkey", c.authKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("MSG91 API error: status %d, response: %s", resp.StatusCode, raw)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, fmt.Errorf("failed to parse MSG91 response: %w (body: %s)", err, raw)
	}
	return decoded, nil
}

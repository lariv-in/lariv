package lib

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type environmentContextKey struct{}

// WithEnvironment attaches env to ctx.
func WithEnvironment(ctx context.Context, env Environment) context.Context {
	return context.WithValue(ctx, environmentContextKey{}, env)
}

// EnvironmentFromContext returns the Environment attached via WithEnvironment, or an empty Environment.
func EnvironmentFromContext(ctx context.Context) Environment {
	if ctx == nil {
		return Environment{Values: map[string]any{}}
	}
	if env, ok := ctx.Value(environmentContextKey{}).(Environment); ok {
		return env
	}
	return Environment{Values: map[string]any{}}
}

// Environment holds per-browser JSON preferences stored in the "environment" cookie.
// Values are stored as any so non-string entries from other plugins never break decoding.
type Environment struct {
	Values map[string]any
}

// EnvironmentFromRequest parses the URL-encoded JSON "environment" cookie from r.
func EnvironmentFromRequest(r *http.Request) Environment {
	if r == nil {
		return Environment{Values: map[string]any{}}
	}
	c, err := r.Cookie("environment")
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return Environment{Values: map[string]any{}}
	}
	decoded, err := url.QueryUnescape(c.Value)
	if err != nil {
		decoded = c.Value
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(decoded), &m); err != nil || m == nil {
		return Environment{Values: map[string]any{}}
	}
	return Environment{Values: m}
}

// String returns the string value for key, or ("", false) if missing or of an
// unsupported type. JSON numbers (float64) are formatted as truncated int64
// strings because encoding/json decodes all numbers into float64.
func (e Environment) String(key string) (string, bool) {
	if e.Values == nil {
		return "", false
	}
	raw, ok := e.Values[key]
	if !ok || raw == nil {
		return "", false
	}
	switch v := raw.(type) {
	case string:
		return v, true
	case float64:
		return strconv.FormatInt(int64(v), 10), true
	default:
		return "", false
	}
}

// ResolveFiscalYear resolves the selected fiscal year for a list page.
// Missing cookie key defaults to the current fiscal year; an explicit "" means All Years (nil).
func (e Environment) ResolveFiscalYear(key string) *FiscalYear {
	raw, exists := e.String(key)
	if !exists {
		fy := FiscalYearForTime(time.Now().UTC())
		return &fy
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	y, err := strconv.Atoi(trimmed)
	if err != nil || !ValidStartYear(y) {
		fy := FiscalYearForTime(time.Now().UTC())
		return &fy
	}
	fy := FiscalYearFromStart(y)
	return &fy
}

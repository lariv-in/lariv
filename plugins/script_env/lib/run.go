package lib

import (
	"errors"
	"fmt"
	"strings"
)

// Run executes a text Lua chunk in a fresh sandbox against the registry's resolved
// bindings and returns the chunk's single return value in the JSON subset.
func Run(ctx Ctx, reg *Registry, src string, lim Limits) (any, error) {
	if len(src) > lim.MaxSourceBytes {
		return nil, fmt.Errorf("script too large: %d bytes (max %d)", len(src), lim.MaxSourceBytes)
	}
	if strings.HasPrefix(src, "\x1bLua") {
		return nil, errors.New("precompiled chunks are not allowed")
	}
	if ctx.Context == nil {
		return nil, errors.New("script_env: nil context")
	}
	l := newSandbox(ctx.Context, lim)
	if err := installAPI(l, ctx, reg.Resolve(ctx), lim); err != nil {
		return nil, err
	}
	if err := l.Load(strings.NewReader(src), "script", "t"); err != nil {
		return nil, err
	}
	if err := l.ProtectedCall(0, 1, 0); err != nil {
		return nil, err
	}
	return FromLua(l, -1, lim.MaxResultBytes)
}

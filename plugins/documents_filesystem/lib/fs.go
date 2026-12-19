package lib

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	filesystem "github.com/lariv-in/lariv/plugins/filesystem/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	users "github.com/lariv-in/lariv/plugins/users/lib"
	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/parse"
)

const (
	maxReadBytes      = 4 << 20
	maxLuaModuleBytes = 64 << 10
)

var errNotFound = errors.New("filesystem node not found")

type currentUserFunc = func(context.Context) (int64, string, bool, bool)

type fsEnv struct {
	ctx       context.Context
	app       *core.App
	actor     users.Actor
	loaded    map[string]lua.LValue
	loading   map[string]bool
	loadingID map[int64]bool
}

// installLuaFS binds the read-only fs table and a filesystem-backed require
// function onto l for a single document render.
func installLuaFS(ctx context.Context, app *core.App, l *lua.LState) {
	if ctx == nil {
		ctx = context.Background()
	}
	env := &fsEnv{
		ctx:       ctx,
		app:       app,
		actor:     actorFromBus(app, ctx),
		loaded:    make(map[string]lua.LValue),
		loading:   make(map[string]bool),
		loadingID: make(map[int64]bool),
	}
	tbl := l.NewTable()
	l.SetField(tbl, "read", l.NewFunction(env.luaRead))
	l.SetField(tbl, "list", l.NewFunction(env.luaList))
	l.SetField(tbl, "stat", l.NewFunction(env.luaStat))
	l.SetField(tbl, "exists", l.NewFunction(env.luaExists))
	l.SetGlobal("fs", tbl)
	l.SetGlobal("require", l.NewFunction(env.luaRequire))
}

// actorFromBus returns an anonymous zero Actor when users.current_user is missing or unauthenticated.
func actorFromBus(app *core.App, ctx context.Context) users.Actor {
	if app == nil {
		return users.Actor{}
	}
	fn, ok := app.GetItem[currentUserFunc]("users", "current_user")
	if !ok || fn == nil {
		return users.Actor{}
	}
	id, role, superuser, ok := fn(ctx)
	if !ok {
		return users.Actor{}
	}
	return users.Actor{UserID: id, Role: role, Superuser: superuser}
}

func (e *fsEnv) deps() (*pgxpool.Pool, *pgdb.Model, filesystem.Filestore, error) {
	if e.app == nil {
		return nil, nil, nil, errors.New("app is nil")
	}
	pool, ok := e.app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, nil, nil, errors.New("database pool not found")
	}
	model, err := filesystem.Model(e.app)
	if err != nil {
		return nil, nil, nil, err
	}
	store, err := filesystem.StoreFromBus(e.app)
	if err != nil {
		return nil, nil, nil, err
	}
	return pool, model, store, nil
}

// resolveTarget accepts either an integer node ID or a slash path; ID lookups skip
// ancestor AuthorizeOpen checks, unlike resolvePath.
func (e *fsEnv) resolveTarget(l *lua.LState, argIdx int, allowRoot bool, pool *pgxpool.Pool, model *pgdb.Model) (*filesystem.Node, bool, error) {
	if argIdx > l.GetTop() || l.Get(argIdx) == lua.LNil {
		if allowRoot {
			return nil, true, nil
		}
		return nil, false, errors.New("path or node id is required")
	}
	lv := l.Get(argIdx)
	switch lv.Type() {
	case lua.LTNumber:
		f := float64(lv.(lua.LNumber))
		if f != math.Trunc(f) || f < 0 || f > math.MaxInt64 {
			return nil, false, errors.New("invalid node id")
		}
		id := int64(f)
		if id == 0 {
			if allowRoot {
				return nil, true, nil
			}
			return nil, false, errors.New("invalid node id 0")
		}
		n, ok, err := filesystem.GetNode(e.ctx, model, pool, id)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			return nil, false, errNotFound
		}
		return &n, false, nil

	case lua.LTString:
		raw := strings.TrimSpace(string(lv.(lua.LString)))
		return e.resolvePath(raw, allowRoot, pool, model)

	default:
		return nil, false, fmt.Errorf("expected string path or integer node id, got %s", lv.Type().String())
	}
}

// resolvePath encodes a slash path to ltree and verifies AuthorizeOpen on every ancestor.
func (e *fsEnv) resolvePath(raw string, allowRoot bool, pool *pgxpool.Pool, model *pgdb.Model) (*filesystem.Node, bool, error) {
	trimmed := strings.Trim(raw, "/")
	if trimmed == "" {
		if allowRoot {
			return nil, true, nil
		}
		return nil, false, errors.New("cannot read root directory")
	}
	ltreePath, err := encodeSlashPath(trimmed)
	if err != nil {
		return nil, false, err
	}
	n, ok, err := filesystem.NodeAtPath(e.ctx, model, pool, ltreePath)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, errNotFound
	}
	ancestors, err := filesystem.Ancestors(e.ctx, model, pool, n)
	if err != nil {
		return nil, false, err
	}
	for _, anc := range ancestors {
		if err := filesystem.AuthorizeOpen(anc, e.actor); err != nil {
			return nil, false, err
		}
	}
	return &n, false, nil
}

func (e *fsEnv) luaRead(l *lua.LState) int {
	pool, model, store, err := e.deps()
	if err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	n, _, err := e.resolveTarget(l, 1, false, pool, model)
	if err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	if n.IsDirectory {
		l.RaiseError("cannot read a directory")
		return 0
	}
	if err := filesystem.AuthorizeView(*n, e.actor); err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	if n.FilePath == "" {
		l.Push(lua.LString(""))
		return 1
	}
	rc, _, err := store.Open(e.ctx, n.FilePath)
	if err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	defer rc.Close()

	data, err := io.ReadAll(io.LimitReader(rc, maxReadBytes+1))
	if err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	if len(data) > maxReadBytes {
		l.RaiseError("file too large (max %d bytes)", maxReadBytes)
		return 0
	}
	l.Push(lua.LString(string(data)))
	return 1
}

func (e *fsEnv) luaRequire(l *lua.LState) int {
	modname := strings.TrimSpace(l.CheckString(1))
	if modname == "" {
		l.RaiseError("require: module name is required")
		return 0
	}
	if cached, ok := e.loaded[modname]; ok {
		l.Push(cached)
		return 1
	}
	if e.loading[modname] {
		l.RaiseError("require: circular dependency loading %q", modname)
		return 0
	}

	pool, model, store, err := e.deps()
	if err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}

	candidates := requireCandidates(modname)
	var target *filesystem.Node
	var resolvedPath string
	for _, candidate := range candidates {
		n, _, err := e.resolvePath(candidate, false, pool, model)
		if err != nil {
			if errors.Is(err, errNotFound) {
				continue
			}
			l.RaiseError("%s", err.Error())
			return 0
		}
		if n.IsDirectory {
			continue
		}
		target = n
		resolvedPath = candidate
		break
	}
	if target == nil {
		l.RaiseError("module %q not found in filesystem", modname)
		return 0
	}
	if err := filesystem.AuthorizeView(*target, e.actor); err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	if e.loadingID[target.ID] {
		l.RaiseError("require: circular dependency loading %q", modname)
		return 0
	}

	var src string
	if target.FilePath != "" {
		rc, _, err := store.Open(e.ctx, target.FilePath)
		if err != nil {
			l.RaiseError("%s", err.Error())
			return 0
		}
		data, readErr := io.ReadAll(io.LimitReader(rc, maxLuaModuleBytes+1))
		_ = rc.Close()
		if readErr != nil {
			l.RaiseError("%s", readErr.Error())
			return 0
		}
		if len(data) > maxLuaModuleBytes {
			l.RaiseError("lua module %q too large (max %d bytes)", resolvedPath, maxLuaModuleBytes)
			return 0
		}
		src = string(data)
	}
	if strings.HasPrefix(src, "\x1bLua") {
		l.RaiseError("precompiled lua chunks are not allowed")
		return 0
	}

	chunk, err := parse.Parse(strings.NewReader(src), resolvedPath)
	if err != nil {
		l.RaiseError("compile module %q: %s", resolvedPath, err.Error())
		return 0
	}
	proto, err := lua.Compile(chunk, resolvedPath)
	if err != nil {
		l.RaiseError("compile module %q: %s", resolvedPath, err.Error())
		return 0
	}

	e.loading[modname] = true
	e.loadingID[target.ID] = true
	defer func() {
		delete(e.loading, modname)
		delete(e.loadingID, target.ID)
	}()

	l.Push(l.NewFunctionFromProto(proto))
	l.Call(0, 1)
	ret := l.Get(-1)
	l.Pop(1)
	if ret == lua.LNil {
		ret = lua.LTrue
	}
	e.loaded[modname] = ret
	l.Push(ret)
	return 1
}

// requireCandidates expands a module specifier into ordered absolute VNode paths, deduplicated.
func requireCandidates(modname string) []string {
	var raw []string
	if strings.HasPrefix(modname, "/") {
		raw = append(raw, modname)
		if !strings.HasSuffix(modname, ".lua") {
			raw = append(raw, modname+".lua")
		}
	} else if strings.HasSuffix(modname, ".lua") {
		raw = append(raw, "/"+modname)
	} else {
		slash := strings.ReplaceAll(modname, ".", "/")
		raw = append(raw, "/"+slash+".lua")
		if slash != modname {
			raw = append(raw, "/"+modname+".lua")
		}
		raw = append(raw, "/"+modname)
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, c := range raw {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

func (e *fsEnv) luaList(l *lua.LState) int {
	pool, model, store, err := e.deps()
	if err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	n, isRoot, err := e.resolveTarget(l, 1, true, pool, model)
	if err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	var parent *filesystem.Node
	if isRoot {
		prefs, err := filesystem.LoadPreferences(e.ctx, pool)
		if err != nil {
			l.RaiseError("%s", err.Error())
			return 0
		}
		if err := filesystem.AuthorizeViewRoot(prefs, e.actor); err != nil {
			l.RaiseError("%s", err.Error())
			return 0
		}
	} else {
		if !n.IsDirectory {
			l.RaiseError("cannot list a file")
			return 0
		}
		if err := filesystem.AuthorizeView(*n, e.actor); err != nil {
			l.RaiseError("%s", err.Error())
			return 0
		}
		if err := filesystem.AuthorizeOpen(*n, e.actor); err != nil {
			l.RaiseError("%s", err.Error())
			return 0
		}
		parent = n
	}

	children, err := filesystem.ListChildren(e.ctx, model, pool, store, parent, false, "")
	if err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	out := l.NewTable()
	for _, child := range children {
		if filesystem.AuthorizeView(child, e.actor) == nil {
			out.Append(nodeToLuaTable(l, child))
		}
	}
	l.Push(out)
	return 1
}

func (e *fsEnv) luaStat(l *lua.LState) int {
	pool, model, _, err := e.deps()
	if err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	n, isRoot, err := e.resolveTarget(l, 1, true, pool, model)
	if err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	if isRoot {
		prefs, err := filesystem.LoadPreferences(e.ctx, pool)
		if err != nil {
			l.RaiseError("%s", err.Error())
			return 0
		}
		if err := filesystem.AuthorizeViewRoot(prefs, e.actor); err != nil {
			l.RaiseError("%s", err.Error())
			return 0
		}
		tbl := l.NewTable()
		l.SetField(tbl, "id", lua.LNumber(0))
		l.SetField(tbl, "name", lua.LString("/"))
		l.SetField(tbl, "path", lua.LString("/"))
		l.SetField(tbl, "is_dir", lua.LTrue)
		l.SetField(tbl, "size", lua.LNumber(0))
		l.Push(tbl)
		return 1
	}
	if err := filesystem.AuthorizeView(*n, e.actor); err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	l.Push(nodeToLuaTable(l, *n))
	return 1
}

func (e *fsEnv) luaExists(l *lua.LState) int {
	pool, model, _, err := e.deps()
	if err != nil {
		l.RaiseError("%s", err.Error())
		return 0
	}
	n, isRoot, err := e.resolveTarget(l, 1, true, pool, model)
	if err != nil {
		if errors.Is(err, errNotFound) || errors.Is(err, filesystem.ErrForbidden) {
			l.Push(lua.LFalse)
			return 1
		}
		l.RaiseError("%s", err.Error())
		return 0
	}
	if isRoot {
		prefs, err := filesystem.LoadPreferences(e.ctx, pool)
		if err != nil {
			l.RaiseError("%s", err.Error())
			return 0
		}
		l.Push(lua.LBool(filesystem.AuthorizeViewRoot(prefs, e.actor) == nil))
		return 1
	}
	l.Push(lua.LBool(filesystem.AuthorizeView(*n, e.actor) == nil))
	return 1
}

func nodeToLuaTable(l *lua.LState, n filesystem.Node) *lua.LTable {
	tbl := l.NewTable()
	l.SetField(tbl, "id", lua.LNumber(n.ID))
	l.SetField(tbl, "name", lua.LString(n.Name()))
	l.SetField(tbl, "path", lua.LString(decodeSlashPath(n.Path)))
	l.SetField(tbl, "is_dir", lua.LBool(n.IsDirectory))
	var size int64
	if n.SizeBytes != nil {
		size = *n.SizeBytes
	}
	l.SetField(tbl, "size", lua.LNumber(size))
	return tbl
}

// encodeSlashPath sanitizes each segment and encodes it into a dot-separated ltree path.
func encodeSlashPath(trimmed string) (string, error) {
	parts := strings.Split(trimmed, "/")
	labels := make([]string, 0, len(parts))
	for _, seg := range parts {
		name := filesystem.SanitizeName(seg)
		if name == "" {
			return "", errors.New("invalid path segment")
		}
		label, err := filesystem.EncodeLabel(name)
		if err != nil {
			return "", err
		}
		labels = append(labels, label)
	}
	return strings.Join(labels, "."), nil
}

// decodeSlashPath decodes an ltree path back into a leading-slash display path.
func decodeSlashPath(ltreePath string) string {
	if strings.TrimSpace(ltreePath) == "" {
		return "/"
	}
	parts := strings.Split(ltreePath, ".")
	out := make([]string, 0, len(parts))
	for _, label := range parts {
		if label == "" {
			continue
		}
		name, err := filesystem.DecodeLabel(label)
		if err != nil {
			name = label
		}
		out = append(out, name)
	}
	return "/" + strings.Join(out, "/")
}

# `lariv.http_server`

`lariv.http_server` (`v0.0.1`, fingerprint `13d02b15-5b90-45f4-9530-8531cd408486`) provides the HTTP route registry, named HTML fragment registry, server listener configuration, serve-startup hooks, partial/nav path helpers, and the `serve` CLI command.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    CFG["lariv.config<br/>(provide_config)"]
    CMD["lariv.commands<br/>(provide_commands)"]

    subgraph P["Provide"]
        PR["provide_routes<br/>(seeds routes)"]
        PF["provide_html_frags<br/>(seeds html_frags)"]
    end

    subgraph R["Register"]
        RC["register_config<br/>(seeds config.http_server)"]
        RS["register_serve_command<br/>(adds cobra `serve`)"]
    end

    CFG --> RC
    CMD --> RS
    RS -->|"user runs `serve`"| SV["serve(app)"]
    SV --> L["listen(Network, ExpandEnv(Address))"]
    L --> H["RunServeStartup(app)"]
    H --> C["core.CompleteRunningPhase(app)"]
    C --> M["ServeMux + graceful shutdown (SIGINT/SIGTERM, 10s)"]
```

- **Plugin dependencies**: `lariv.config` (`8f8349e5-1d0e-4265-86b9-1ae4db49919d`), `lariv.commands` (`ca7b6fc1-8851-4afb-adb1-90b76a3ac672`).
- **Phase dependencies**: `register_config` depends on `configlib.ProvideConfigPhaseMeta`; `register_serve_command` depends on `commandslib.ProvideCommandsPhaseMeta`.

## Bus Keys

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `routes` | `*map[string]core.AppGetter[Route]` | Provide (write) / End (delete) | Map of `"METHOD /path"` keys to route factories |
| `html_frags` | `*map[string]HTMLFrag` | Provide (write) / End (delete) | Named HTML fragment registry |
| `route_keys.<owner>.<name>` | `string` | Register (write by `Mount`/`Replace`) | Reverse-lookup key (`"METHOD /path"`) for a mounted route |
| `config.http_server` | `*Config` | Register (write) | Listener `Network` and `Address` |
| `http_server.serve_startup` | `*[]ServeStartupHook` | Register/Run (lazy write) | Ordered hooks run after listening, before `CompleteRunningPhase` |

## Surface Area

### CLI Command

- `serve`: Reads `routes` and `config.http_server`, builds an `http.ServeMux`, expands environment variables in `config.Address` via `os.ExpandEnv`, binds via `listen`, invokes `RunServeStartup`, calls `core.CompleteRunningPhase(app)`, and serves until `os.Interrupt`/`syscall.SIGTERM` (10s graceful shutdown timeout).

### Routes & Partial/Nav Conventions (`routes.go`)

- `Route{Method, Path, Handler}` and `(*Route).String()` (`"METHOD /path"`).
- `Mount(app, owner, name, method, path, handler)` — registers a route once and records `route_keys.<owner>.<name>`; fails on duplicate keys.
- `Replace(app, owner, name, method, path, handler)` — registers or overwrites an existing route key (e.g. `"GET /{$}"`).
- `RelocateOwner(app, owner, prefix)` — wraps every route getter owned by `owner` to prepend `prefix` while preserving `/partials` and `/nav` prefixes; keeps original map keys intact.
- `Key(app, owner, name)`, `Path(app, owner, name, values...)`, `PathForKey(app, key, values...)`, `Template(app, owner, name)`.
- `PartialPrefix` (`"/partials"`), `NavPrefix` (`"/nav"`), `PartialPath`, `NavPath`, `IsPartial` (non-GET or `/partials/`), `IsNav` (GET and `/nav/`).

### HTML Fragments & Request Context (`htmlfrag.go`)

- `HTMLFrag`, `HTMLFragFunc`, `HTMLFrags`.
- `Register(app, name, frag)` — rejects empty names, `nil` fragments, missing registry, and duplicates.
- `FromApp(app)` — returns the `HTMLFrags` map from the bus.
- `HTMLFragHandler(name)` — renders a registered fragment to HTML (`text/html; charset=utf-8`); logs real errors and responds with generic `"internal error"` (500).
- `ContextWithApp` / `AppFromContext`, `ContextWithRequestPath` / `RequestPathFromContext` (automatically attached to every request by `serve`).

### Startup Hooks, Methods & Lifecycle

- `ServeStartupHook`, `RegisterServeStartup(app, fn)`, `RunServeStartup(app)`.
- `Config{Network, Address}`.
- `MethodGet`, `MethodHead`, `MethodPost`, `MethodPut`, `MethodPatch`, `MethodDelete`, `MethodConnect`, `MethodOptions`, `MethodTrace`, `MethodQuery` (RFC 10008).
- `GetPlugin`, `ProvideRoutesPhaseMeta`, `ProvideHTMLFragsPhaseMeta`, `RegisterConfigPhaseMeta`, `RegisterServeCommandPhaseMeta`, `ProvideRoutesPhase`, `ProvideHTMLFragsPhase`, `RegisterConfigPhase`, `RegisterServeCommandPhase`.

## Examples

Focused snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go).

### 1. Mounting and resolving a parameterized route

```go
app := &core.App{}
_ = httplib.ProvideRoutesPhase{}.Begin(app)

noop := func(*core.App) (http.Handler, error) {
	return http.NotFoundHandler(), nil
}

key, _ := httplib.Mount(app, "crm", "lead", httplib.MethodGet, "/leads/{id}", noop)
resolved, _ := httplib.Path(app, "crm", "lead", "42")
tmpl, _ := httplib.Template(app, "crm", "lead")
fmt.Println("key:", key)
fmt.Println("path:", resolved)
fmt.Println("template:", tmpl)
```

Output:

```text
key: GET /leads/{id}
path: /leads/42
template: /leads/{id}
```

### 2. Relocating an owner's routes under a prefix

```go
app := &core.App{}
_ = httplib.ProvideRoutesPhase{}.Begin(app)

noop := func(*core.App) (http.Handler, error) {
	return http.NotFoundHandler(), nil
}
_, _ = httplib.Mount(app, "users", "login", httplib.MethodGet, "/users/login", noop)
_, _ = httplib.Mount(app, "users", "login_nav", httplib.MethodGet, httplib.NavPath("/users/login"), noop)
_, _ = httplib.Mount(app, "users", "login_partial", httplib.MethodGet, httplib.PartialPath("/users/login"), noop)

_ = httplib.RelocateOwner(app, "users", "/dashboard")

key, _ := httplib.Key(app, "users", "login")
docPath, _ := httplib.Path(app, "users", "login")
navPath, _ := httplib.Path(app, "users", "login_nav")
partialPath, _ := httplib.Path(app, "users", "login_partial")
fmt.Println("key:", key)
fmt.Println("doc:", docPath)
fmt.Println("nav:", navPath)
fmt.Println("partial:", partialPath)
```

Output:

```text
key: GET /users/login
doc: /dashboard/users/login
nav: /nav/dashboard/users/login
partial: /partials/dashboard/users/login
```

### 3. Registering and serving an HTML fragment

```go
app := &core.App{}
_ = httplib.ProvideHTMLFragsPhase{}.Begin(app)

_ = httplib.Register(app, "greeting", httplib.HTMLFragFunc(func(a *core.App, ctx context.Context) templ.Component {
	reqPath, _ := httplib.RequestPathFromContext(ctx)
	who, _ := a.GetItem[string]("who")
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := fmt.Fprintf(w, "<p>hello %s from %s</p>", who, reqPath)
		return err
	})
}))
app.SetItem("lariv", "who")

req := httptest.NewRequest(httplib.MethodGet, "/hi", nil)
ctx := httplib.ContextWithApp(req.Context(), app)
ctx = httplib.ContextWithRequestPath(ctx, req.URL.Path)
rec := httptest.NewRecorder()
httplib.HTMLFragHandler("greeting").ServeHTTP(rec, req.WithContext(ctx))

fmt.Println(rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
```

Output:

```text
200 text/html; charset=utf-8 <p>hello lariv from /hi</p>
```

### 4. Registering serve-startup hooks

```go
app := &core.App{}
httplib.RegisterServeStartup(app, func(*core.App) error {
	fmt.Println("startup 1")
	return nil
})
httplib.RegisterServeStartup(app, func(*core.App) error {
	fmt.Println("startup 2")
	return nil
})

_ = httplib.RunServeStartup(app)
```

Output:

```text
startup 1
startup 2
```

## Key Design Decisions

- **Stable keys across `RelocateOwner`**: `RelocateOwner` wraps each route getter to modify `route.Path` while keeping the original `"METHOD /path"` key in `routes` and `route_keys`. Callers that store route keys (like `dashboard`'s `AppTile.Route` or `users.home`) automatically resolve to the relocated URL.
- **Path lookup invokes the route getter**: `Path`, `PathForKey`, and `Template` call the `AppGetter[Route]` stored in `routes` to read the post-relocation `Path`, which also executes the route's handler builder closure. Keep route builders lightweight and side-effect free.
- **Placeholder regex excludes `{$}`**: `\{[^}$][^}]*\}` intentionally skips `http.ServeMux`'s end-of-path anchor `{$}`, so `Path` for `"GET /{$}"` takes zero values.
- **Stale Unix socket cleanup**: For non-abstract `unix`/`unixpacket` sockets, `listen` removes any leftover socket file (refusing non-socket files), restores its permission bits after re-binding, enables `SetUnlinkOnClose(true)`, and wraps the listener in `socketListener` so shutdown removes the file once.
- **Early readiness signaling**: `serve` calls `core.CompleteRunningPhase(app)` after binding the listener and running `RunServeStartup`, before blocking in `serveUntilDone`.
- **Error masking in `HTMLFragHandler`**: Missing apps, unregistered fragments, nil components, and render errors are logged server-side and always return HTTP 500 `"internal error"` without leaking internal fragment names.
- **`MethodQuery` constant**: Exported explicitly because Go 1.27's `net/http` does not yet define RFC 10008 `QUERY` (added in Go 1.28).

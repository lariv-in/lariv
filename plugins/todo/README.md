# `lariv.todo`

`lariv.todo` (`v0.0.1`, fingerprint `35f59359-9825-43fe-b383-95df9c73f9cd`) provides private per-user checklist pages (`todo.todo_pages` and `todo.todos`), the embedded `lariv-todo-checklist` web component, a real-time WebSocket sync protocol with optimistic-concurrency Unicode splice edits, an in-memory per-page fanout `Hub`, and role-gated HTML UI routes and fragments.

## Lifecycle & Dependencies

`lariv.todo` declares a `Provide` phase (`ProvidePhaseMeta`, `lariv.todo.provide`, fingerprint `b6b8f481-0c68-406c-bce3-3fa748abbe02`) that registers the `lariv-todo-checklist` custom element (and deletes the `"todo"` bus namespace on `End`), followed by a `Register` phase (`RegisterPhaseMeta`, `lariv.todo.register`, fingerprint `9fa4aa20-799b-4e4b-a6cd-df05df7da9cc`) that installs models, migration, hub, fragments, routes, and the launchpad tile (`RegisterPhase.End` is a no-op).

```mermaid
flowchart LR
    subgraph Deps["Plugin & Phase Dependencies"]
        HT["lariv.html_template<br/>(plugin dep)"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        MG["lariv.migration<br/>(provide)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_routes)"]
        US["lariv.users<br/>(register)"]
        DB["lariv.dashboard<br/>(provide, register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
    end

    P["Provide: lariv.todo.provide<br/>(RegisterComponents)"]
    R["Register: lariv.todo.register<br/>(Install)"]

    P --> R
    PG --> R
    MG --> R
    HS --> R
    WC --> R
    US --> R
    DB --> R
    CM --> R
    HT -.->|"plugin dep"| R

    subgraph Installed["Registered on core.App"]
        CE["web_components[lariv-todo-checklist]"]
        M["models.todo.page, models.todo.item &<br/>todo migration v1"]
        H["todo.hub (*Hub)"]
        RT["21 routes (10 specs + /partials, /nav),<br/>AllowAccess (todo.access)"]
        UI["3 HTML fragments &<br/>dashboard.apps.p_todo"]
    end

    P --> CE
    R --> M
    R --> H
    R --> RT
    R --> UI
```

Plugin dependencies:

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.dashboard` | `v0.0.1` | `cd33d91e-9170-4796-9cd0-7f71a9b6dd3e` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `todo.hub` | `*Hub` | Written (Register), Read (WS) | Per-page in-memory fanout and write lock serializing sync ops, broadcasts, and snapshots. |
| `models.todo.page` | `*pgdb.Model` | Written (Register), Read | Column catalog for `todo.todo_pages` (`DefaultSearchField: "title"`). |
| `models.todo.item` | `*pgdb.Model` | Written (Register) | Column catalog for `todo.todos` (`DefaultSearchField: "title"`). |
| `dashboard.apps.p_todo` | `dashboard.AppTile` | Written (Register) | Launchpad tile (`Key: "p_todo"`, `VerboseName: "ToDo"`, `Route: "GET /dashboard/todo"`, `Icon: "circle-check"`, `Roles: [RoleAdmin]`). |
| `web_components` | `*map[string]webcomponents.Component` | Mutated (Provide) | Registers `lariv-todo-checklist` from embedded `lib/js/lariv-todo-checklist.js`. |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers `todo` migration v1 (`create_todo`). |
| `users.allowlists` | `*allowlists` | Mutated (Register) | Seeds `AllowAccess` (`"todo.access"`) with `[users.RoleAdmin]`. |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts routes via `httplib.Mount` and registers `FragDocument`, `FragNav`, and `FragBody`. |
| `db.pg` | `*pgxpool.Pool` | Read (request/WS time) | Shared PostgreSQL pool for page CRUD and WebSocket sync transactions. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route resolution) | Auth middleware wrapping every HTTP and WebSocket route. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request/WS time) | Resolves `(userID, role, superuser, ok)` for `AllowAccess` and page ownership scoping. |

## Surface Area

### HTTP & WebSocket Routes (`routeOwner = "todo"`)

`installRoutes` mounts 10 route specs (21 total routes). Entries with `partial: true` mount `_partial` (for `GET`/`QUERY`) and `_nav` (for `GET`); `POST` submits and the WebSocket endpoint omit those twins. Every route is wrapped by `users.guards.auth` and enforces `roleAllowed` (superuser or `users.Allowed(app, "todo.access", actor.Role)`).

| Route Name | Method | Path | Twins | Behavior |
| --- | --- | --- | --- | --- |
| `list` / `list_query` | `GET` / `QUERY` | `/dashboard/todo` | `_partial`, `_nav` (`GET`) | Creator-scoped, paginated, sortable Lucene page list (`storage-key="todo-pages"`) |
| `create` / `create_submit` | `GET` / `POST` | `/dashboard/todo/create` | `_partial`, `_nav` (`GET`) | Create page modal form and submit (redirects to detail page) |
| `detail` | `GET` | `/dashboard/todo/{id}` | `_partial`, `_nav` | Renders `<lariv-todo-checklist user-id="..." page-id="..." ws-url="...">` |
| `edit` / `edit_submit` | `GET` / `POST` | `/dashboard/todo/{id}/edit` | `_partial`, `_nav` (`GET`) | Rename page modal form and submit |
| `delete` / `delete_submit` | `GET` / `POST` | `/dashboard/todo/{id}/delete` | `_partial`, `_nav` (`GET`) | Delete confirmation modal and transactional deletion of todos + page |
| `ws` | `GET` | `/dashboard/todo/{id}/ws` | *(none)* | WebSocket checklist sync endpoint (`404` if missing or owned by another user) |

### WebSocket Sync Protocol (`lib/sync.go`, `lib/ws.go`, `lib/hub.go`)

- **Client → Server frames** (`ParseIncoming`):
  - Handshake batch: `{"type":"sync","ops":[...]}` (runs ops + snapshot in one transaction under `Hub.LockPage`, publishes committed events, drains the subscriber, and replies with `snapshot`).
  - Single op: one `ClientOp` with `type` in `create`, `splice_title`, `set_checked`, `delete`, or `move`.
- **Server → Client frames**:
  - `{"type":"snapshot","todos":[TodoJSON...]}` — initial handshake response and lag recovery resnapshot.
  - `ServerEvent` JSON (`upsert`, `delete`, `splice_title`, `move`) — broadcast to all subscribers of the page.
  - `{"type":"reject","op_id":"...","todo":TodoJSON}` — sent only to the submitting socket when `splice_title` carries a stale `rev`.
  - `{"type":"error","message":"..."}` — sent on invalid frames or storage failures.
- **Hub buffering**: `Subscription.C` has capacity `256`. A full buffer sets the subscriber's `lagged` flag and drops events; the socket loop triggers `resnapshot` and `Drain()` under `LockPage` before resuming live delivery.

### Models & Migration (`todo` schema)

- **Models**: `models.todo.page` (`todo.todo_pages`, `DefaultSearchField: "title"`) and `models.todo.item` (`todo.todos`, `DefaultSearchField: "title"`).
- **Migration** (`todo`, v1 `create_todo`):
  - Enables `pg_trgm` in `public`.
  - `todo_pages`: `id` (`bigserial PK`), `created_at`, `updated_at` (`timestamptz`), `title` (`text NOT NULL`), `created_by_id` (`bigint NOT NULL` FK → `users.users(id) ON DELETE CASCADE`); indexes `idx_todo_pages_created_by_id` and GIN trigram `todo_pages_title_trgm`.
  - `todos`: `id` (`bigserial PK`), `created_at`, `updated_at` (`timestamptz`), `user_id` (`bigint NOT NULL` FK → `users.users(id) ON DELETE CASCADE`), `checked` (`boolean NOT NULL DEFAULT false`), `title` (`text NOT NULL`), `title_rev` (`bigint NOT NULL DEFAULT 0`), `client_id` (`text UNIQUE`), `todo_page_id` (`bigint NOT NULL` FK → `todo_pages(id) ON DELETE CASCADE`), `sort_order` (`bigint NOT NULL DEFAULT 0`); indexes `idx_todos_user_id` and `idx_todos_page_sort_order`.
  - `Down` drops `todos` then `todo_pages`.

### Exported Go API (`plugins/todo/lib`)

- **Lifecycle & Components**: `GetPlugin`, `ProvidePhaseMeta`, `RegisterPhaseMeta`, `ProvidePhase`, `RegisterPhase`, `Install`, `RegisterComponents`.
- **Models & Errors**: `Page`, `Item`, `ValidationError`, `NotFoundError`, `AllowAccess` (`"todo.access"`).
- **Hub**: `Hub`, `Subscription`, `NewHub`, `Hub.LockPage`, `Hub.Subscribe`, `Hub.Publish`, `Subscription.Close`, `Subscription.Lagged`, `Subscription.Drain`.
- **Sync**: `DB`, `ClientOp`, `TodoJSON`, `SpliceReject`, `ApplyResult`, `ServerEvent` (with `MarshalJSON`), `Incoming`, `ParseIncoming`, `ApplyOps`, `LoadSnapshot`, `ApplySplice`, `FindVisiblePage`.

### HTML Fragments & Views (`plugins/todo/lib/fragments`)

- **Fragment names**: `FragDocument` (`"lariv.todo.document"`), `FragNav` (`"lariv.todo.nav"`), `FragBody` (`"lariv.todo.body"`).
- **View structs & helpers**: `Page`, `Crumb`, `SidebarView`, `SidebarSection`, `SidebarItem`, `PageRow`, `ListView`, `DetailView`, `FormView`, `DeleteView`, `WithPage`, `PageFrom`, `Child`, `Fail`.
- **Templ components**: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ListPage`, `DetailPage`, `PageForm`, `DeleteConfirm`.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Applying rune-safe splice edits

```go
fmt.Println(todolib.ApplySplice("hi", 1, 0, "X"))
fmt.Println(todolib.ApplySplice("hi", 1, 1, ""))
fmt.Println(todolib.ApplySplice("hi", 50, 0, "!"))
fmt.Println(todolib.ApplySplice("hi", 1, 10, ""))
fmt.Println(todolib.ApplySplice("a👍b", 1, 1, "X"))
```

Output:

```text
hXi
h
hi!
h
aXb
```

### 2. Parsing WebSocket sync batches and single ops

```go
syncMsg, err := todolib.ParseIncoming(`{"type":"sync","ops":[{"type":"create","op_id":"1","client_id":"c1","title":"milk"}]}`)
fmt.Println("sync:", syncMsg.Sync, "ops:", len(syncMsg.Ops), "client:", syncMsg.Ops[0].ClientID, "err:", err)

opMsg, err := todolib.ParseIncoming(`{"type":"move","op_id":"2","client_id":"c1","index":0}`)
fmt.Println("sync:", opMsg.Sync, "type:", opMsg.Ops[0].Type, "index:", opMsg.Ops[0].Index, "err:", err)

_, err = todolib.ParseIncoming(`{"type":"unknown"}`)
fmt.Println("err:", err)
```

Output:

```text
sync: true ops: 1 client: c1 err: <nil>
sync: false type: move index: 0 err: <nil>
err: invalid op: unknown
```

### 3. Handling subscriber lag and drain in `Hub`

```go
hub := todolib.NewHub()
unlock := hub.LockPage(7)
sub := hub.Subscribe(7)
defer sub.Close()

// Buffer capacity is 256; publishing one extra event marks the subscriber lagged.
for range 257 {
	hub.Publish(7, todolib.ServerEvent{})
}
fmt.Println("queued:", len(sub.C), "lagged:", sub.Lagged())

sub.Drain()
unlock()
fmt.Println("after drain queued:", len(sub.C), "lagged:", sub.Lagged())
```

Output:

```text
queued: 256 lagged: true
after drain queued: 0 lagged: false
```

### 4. Registering the `lariv-todo-checklist` web component

```go
app := &core.App{}
app.SetItem(&map[string]webcomponents.Component{}, "web_components")

if err := todolib.RegisterComponents(app); err != nil {
	fmt.Println("err:", err)
	return
}
reg, _ := app.GetItem[*map[string]webcomponents.Component]("web_components")
_, ok := (*reg)["lariv-todo-checklist"]
fmt.Println("registered:", ok)
```

Output:

```text
registered: true
```

## Key Design Decisions

- **Creator-only visibility**: Every page query (`listPages`, `FindVisiblePage`, `updatePageTitle`, `deletePage`, `handleWS`) and todo query (`ownedTodos`, `findByClientID`, `findOwned`, `nextOrder`) filters by `created_by_id = userID` / `user_id = userID`. Disallowed users receive HTTP `403`, missing or foreign pages redirect to the list (or return `404` on `/ws`).
- **Subscribe-before-handshake ordering**: `serveSocket` subscribes to `Hub` *before* reading the initial `sync` frame. `handshake` then applies queued ops, reads the snapshot inside a single transaction under `Hub.LockPage`, commits, broadcasts committed events, and calls `sub.Drain()` before sending the snapshot—preventing lost or duplicated events.
- **Channel never closed on `Subscription.Close`**: Dropping a subscriber removes it from `slot.subs` while leaving `sub.ch` open, so concurrent `Publish` calls that already snapshotted `subs` can never panic on send to a closed channel.
- **Idempotent creates & UUID backfill**: `applyCreate` deduplicates on `client_id` (both via pre-check and unique-violation fallback `23505`), returning the existing row unchanged. `LoadSnapshot` calls `ensureClientID` to backfill a UUID for any legacy row missing `client_id`. Empty `client_id` or an invisible page produces a `delete` event so the client reconciles.
- **Optimistic-concurrency rune splices**: `applySpliceOp` checks `row.TitleRev == op.Rev`; mismatches emit a unicast `SpliceReject` carrying the server's authoritative row instead of overwriting concurrent edits. `ApplySplice` operates on Unicode scalar values (`[]rune`) and clamps out-of-range indexes and delete counts.
- **Dashboard tile key & response headers**: The launchpad tile is keyed `"p_todo"` (not `"lariv.todo"`). `listPage` renders Lucene `ValidationError` messages at HTTP `200` with empty rows, and `renderPage` omits `Cache-Control: no-store`. Modal wrapping applies only on partial `GET` fetches so 422 form errors never double-wrap `<lariv-modal>`.
- **Bounded `QUERY` body & `wsUpgrader` origin**: `queryBodyValues` reads up to `10 MiB` of multipart or URL-encoded body with URL query fallback for absent keys. `wsUpgrader.CheckOrigin` returns `true` because access is already enforced by `users.guards.auth` and `AllowAccess`.
- **Transactional page deletion**: `deletePage` deletes `todo.todos` and `todo.todo_pages` explicitly in a single transaction (requiring `*pgxpool.Pool` via `beginTx`), complementing the schema's `ON DELETE CASCADE` constraint.

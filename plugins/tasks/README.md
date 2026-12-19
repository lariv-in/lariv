# `lariv.tasks`

`lariv.tasks` (`v0.0.1`, fingerprint `845d7fba-8407-42af-b1f1-8d6de384af56`) provides hierarchical `ltree` task management, customizable status badges, activity logs, collaborative task updates, periodic task templates with materialized instances and a background catch-up worker, filesystem attachments, Web Push notifications (with an embedded service worker and head subscription script), HTML UI routes, and `templ` fragments.

## Lifecycle & Dependencies

`lariv.tasks` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.tasks.register`, fingerprint `97ba0650-65a1-4050-bb17-63db6dc7126c`) with no `Provide`, `Run`, or teardown work (`RegisterPhase.End` is a no-op; the background periodic worker runs for the lifetime of the server process).

```mermaid
flowchart LR
    subgraph Deps["Plugin & Phase Dependencies"]
        HT["lariv.html_template<br/>(plugin dep)"]
        CFG["lariv.config<br/>(provide_config)"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        MIG["lariv.migration<br/>(provide)"]
        HTTP["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        USR["lariv.users<br/>(register)"]
        DB["lariv.dashboard<br/>(provide_apps, register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
        PWA["lariv.pwa<br/>(provide, register)"]
        FS["lariv.filesystem<br/>(provide, register)"]
    end

    subgraph Reg["Register Stage"]
        T["lariv.tasks.register<br/>(Install)"]
    end

    subgraph Installed["Registered on core.App"]
        C["config.tasks (if absent)"]
        M["7 pgdb.Models (models.lariv.*)<br/>& 4 tasks migrations"]
        F["4 HTML fragments<br/>(lariv.tasks.*)"]
        R["57 base routes<br/>(118 mounted handlers)<br/>& tasks.view / tasks.mutate"]
        TILE["dashboard.apps.p_tasks"]
        PUSH["head_nodes.tasks.push (order 40)<br/>& /sw/tasks.js (order 10)"]
        WK["Serve-startup periodic<br/>catch-up worker (30s poll)"]
    end

    HT --> T
    CFG --> T
    PG --> T
    MIG --> T
    HTTP --> T
    WC --> T
    USR --> T
    DB --> T
    CM --> T
    PWA --> T
    FS --> T
    T --> C
    T --> M
    T --> F
    T --> R
    T --> TILE
    T --> PUSH
    T --> WK
```

Plugin dependencies (`GetPlugin().Dependencies`):

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.config` | `v0.0.1` | `8f8349e5-1d0e-4265-86b9-1ae4db49919d` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.dashboard` | `v0.0.1` | `cd33d91e-9170-4796-9cd0-7f71a9b6dd3e` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.pwa` | `v0.0.1` | `50de425a-e9c2-4b19-8a8e-11c61474bf38` |
| `lariv.filesystem` | `v0.0.1` | `9d9d86f2-a618-42a3-a86a-f21c0d409fcb` |

`RegisterPhaseMeta` declares 17 phase dependencies: `configlib.ProvideConfigPhaseMeta`, `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`, `pwalib.ProvidePwaPhaseMeta`, `pwalib.RegisterPhaseMeta`, `filesystemlib.ProvideFilesystemPhaseMeta`, and `filesystemlib.RegisterPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read | Runtime queries, migrations, VAPID storage, and periodic worker (from `lariv.pgdb`). |
| `config.tasks` | `*TasksConfig` | Read / Write | `[tasks]` TOML VAPID configuration; `Install` seeds an empty `&TasksConfig{}` if absent. |
| `tasks.push` | `*pushHolder` | Read / Write | Lazily cached mutex-guarded VAPID `PushSettings` and one-shot warning flag. |
| `models.lariv.task_status` | `*pgdb.Model` | Written (Register) | Column catalog for `tasks.task_statuses` (default search: `name`). |
| `models.lariv.task` | `*pgdb.Model` | Written (Register) | Column catalog for `tasks.tasks` (default search: `title`; `path` expression `path::text`). |
| `models.lariv.task_attachment` | `*pgdb.Model` | Written (Register) | Column catalog for `tasks.task_attachments`. |
| `models.lariv.task_log` | `*pgdb.Model` | Written (Register) | Column catalog for `tasks.task_logs` (default search: `description`). |
| `models.lariv.task_update` | `*pgdb.Model` | Written (Register) | Column catalog for `tasks.task_updates` (default search: `description`). |
| `models.lariv.periodic_task` | `*pgdb.Model` | Written (Register) | Column catalog for `tasks.periodic_tasks` (default search: `title`). |
| `models.lariv.periodic_task_instance` | `*pgdb.Model` | Written (Register) | Column catalog for `tasks.periodic_task_instances` (default search: `title`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers 4 migrations (`v1`–`v4`) under `"tasks"`. |
| `routes` | route registry | Mutated (Register) | Mounts 57 base routes (118 total handlers) via `httplib.Mount`. |
| `route_keys.users.select` | `string` | Read | Resolved via `httplib.Path` for assignee and author pickers. |
| `route_keys.users.user` | `string` | Read | Resolved via `httplib.Path` for assignee detail links. |
| `route_keys.filesystem.{file_select,upload,file_selected}` | `string` | Read | Resolved via `httplib.Path` for task attachment picker, upload, and selected table. |
| `html_frags` | fragment registry | Mutated (Register) | Registers `lariv.tasks.{document,nav,body,push_head}`. |
| `head_nodes["tasks.push"]` | `webcomponents.HeadNode` | Written (Register) | Injects `lariv.tasks.push_head` at order `40`. |
| `pwa.services.register_sw` | `func(path, source string, order int) error` | Read (Register) | Registers `/sw/tasks.js` at order `10`. |
| `pwa.sw_modules["/sw/tasks.js"]` | `string` | Written via `register_sw` | Embedded Web Push service worker (`js/push_sw.js`). |
| `dashboard.apps["p_tasks"]` | `dashboard.AppTile` | Written (Register) | Launchpad tile (`Key: "p_tasks"`, `VerboseName: "Tasks"`, `Icon: "clipboard-list"`, `Roles: [RoleAdmin]`). |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read | Wraps every mounted route handler. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read | Resolves the effective `users.Actor` on each request. |
| `users.allowlists` | via `userslib.SetAllowlist` / `Allowed` | Mutated / Read | Seeds `AllowView` (`"tasks.view"`) to `[RoleAdmin]` and `AllowMutate` (`"tasks.mutate"`) to `[]` (superuser only). |
| `filesystem.services.get_node` | `fsLib.GetNodeFunc` | Read (request time) | Resolves attachment `SlashPath`/`Name` labels; falls back to `#<id>` on miss/error. |

## Surface Area

### Configuration (`[tasks]`)

| Field | TOML Key | Notes |
| --- | --- | --- |
| `TasksConfig.VapidPublicKey` | `vapidPublicKey` | URL-safe base64 VAPID public key. |
| `TasksConfig.VapidPrivateKey` | `vapidPrivateKey` | URL-safe base64 VAPID private key. |
| `TasksConfig.VapidSubject` | `vapidSubject` | Contact URI (typically `mailto:` or `https:`). Defaults to `"mailto:tasks@localhost"` when auto-generating keys. |

All three fields must be non-empty for config-provided VAPID settings to take precedence. Otherwise `ensureSettings` loads the singleton row (`singleton = 1`) from `tasks.task_vapid_keys`, generating and persisting a new keypair via `webpush.GenerateVAPIDKeys()` if absent.

### HTTP Routes (`routeOwner = "tasks"`)

`routeTable()` defines **57 base route specs** (**118 total mounted handlers**): 3 raw push routes, 27 non-raw `GET` routes (each mounts base + `/partials` + `/nav`), 7 non-raw `QUERY` routes (each mounts base + `/partials`), and 20 non-raw `POST` routes. Every route is wrapped by `users.guards.auth` and checks either `AllowView` (`"tasks.view"`) or `AllowMutate` (`"tasks.mutate"`).

| Method | Path | Name | Allowlist | Extra Checks / Notes |
| --- | --- | --- | --- | --- |
| `GET` / `QUERY` | `/dashboard/tasks` | `list` / `list_query` | `tasks.view` | Lucene search; includes visible ancestors when unsorted root view. |
| `GET` / `POST` | `/dashboard/tasks/create` | `create` / `create_submit` | `tasks.mutate` | Sets `CreatedByID`; triggers push; supports fkey creation (`for`). |
| `GET` / `QUERY` | `/dashboard/tasks/select` | `select` / `select_query` | `tasks.view` | Modal picker (`for`, `multi`, `exclude`). |
| `GET` | `/dashboard/tasks/i/{id}` | `detail` | `tasks.view` | Shows subtasks, updates timeline, attachments, and status buttons. |
| `GET` / `POST` | `/dashboard/tasks/i/{id}/edit` | `edit` / `edit_submit` | `tasks.mutate` | `mayEditTask` returns HTTP `401` if actor is the assignee (including superuser). |
| `GET` / `POST` | `/dashboard/tasks/i/{id}/delete` | `delete` / `delete_submit` | `tasks.mutate` | Promotes direct children via `subpath` before deleting row. |
| `POST` | `/dashboard/tasks/i/{id}/status/{slug}` | `status` | `tasks.view` | `maySetStatus` (superuser or assignee); `{slug}` accepts numeric status ID or built-in slug (`todo`, `in-progress`, `done`). |
| `GET` / `QUERY` | `/dashboard/tasks/i/{id}/logs` | `logs` / `logs_query` | `tasks.view` | Filters `q` in memory by `description` substring. |
| `POST` | `/dashboard/tasks/i/{id}/logs` | `log_add` | `tasks.mutate` | Adds manual activity log entry to task. |
| `POST` | `/dashboard/tasks/i/{id}/updates` | `task_update_add` | `tasks.view` | `mayAddTaskUpdate` (superuser, assignee, or `CreatedByID`). |
| `GET` | `/dashboard/tasks/updates/{id}` | `task_update_detail` | `tasks.view` | Scoped via parent task visibility. |
| `GET` / `POST` | `/dashboard/tasks/updates/{id}/edit` | `task_update_edit` / `task_update_edit_submit` | `tasks.view` | `mayEditTaskUpdate` (superuser or update's `CreatedByID`); superusers may pick author. |
| `GET` / `POST` | `/dashboard/tasks/updates/{id}/delete` | `task_update_delete` / `task_update_delete_submit` | `tasks.view` | `mayEditTaskUpdate` (superuser or update's `CreatedByID`). |
| `GET` / `QUERY` | `/dashboard/tasks/statuses` | `statuses` / `statuses_query` | `tasks.view` | Filters `q` in memory by `name` or hex `color`. |
| `GET` / `POST` | `/dashboard/tasks/statuses/create` | `status_create` / `status_create_submit` | `tasks.mutate` | Accepts any valid 24-bit hex color. |
| `GET` | `/dashboard/tasks/statuses/{id}` | `status_detail` | `tasks.view` | Lists visible tasks with this status. |
| `GET` / `POST` | `/dashboard/tasks/statuses/{id}/edit` | `status_edit` / `status_edit_submit` | `tasks.mutate` | Unique name enforced (`uix_task_statuses_name`). |
| `GET` / `POST` | `/dashboard/tasks/statuses/{id}/delete` | `status_delete` / `status_delete_submit` | `tasks.mutate` | Blocked with `422` if tasks/periodic rows reference the status (`RESTRICT`). |
| `GET` / `QUERY` | `/dashboard/tasks/periodic` | `periodic` / `periodic_query` | `tasks.view` | Filters `q` in memory by `title` or `assignee`. |
| `GET` / `POST` | `/dashboard/tasks/periodic/create` | `periodic_create` / `periodic_create_submit` | `tasks.mutate` | Immediately calls `catchUpPeriodic` after insert. |
| `GET` / `QUERY` | `/dashboard/tasks/periodic/{id}` | `periodic_detail` / `periodic_detail_query` | `tasks.view` | Instances table uses Lucene search against SQL. |
| `GET` / `POST` | `/dashboard/tasks/periodic/{id}/edit` | `periodic_edit` / `periodic_edit_submit` | `tasks.mutate` | Preserves `last_added_at`; immediately calls `catchUpPeriodic`. |
| `GET` / `POST` | `/dashboard/tasks/periodic/{id}/delete` | `periodic_delete` / `periodic_delete_submit` | `tasks.mutate` | Cascades to `periodic_task_instances` and their logs. |
| `GET` | `/dashboard/tasks/periodic-instances/{id}` | `periodic_instance_detail` | `tasks.view` | Scoped to superuser or assignee. |
| `GET` / `POST` | `/dashboard/tasks/periodic-instances/{id}/edit` | `periodic_instance_edit` / `periodic_instance_edit_submit` | `tasks.mutate` | `mayEditTask` returns HTTP `401` if actor is the assignee. |
| `GET` / `POST` | `/dashboard/tasks/periodic-instances/{id}/delete` | `periodic_instance_delete` / `periodic_instance_delete_submit` | `tasks.mutate` | Deletes materialized instance. |
| `POST` | `/dashboard/tasks/periodic-instances/{id}/status/{slug}` | `periodic_instance_status` | `tasks.view` | `maySetStatus` (superuser or assignee). |
| `GET` / `QUERY` | `/dashboard/tasks/periodic-instances/{id}/logs` | `periodic_instance_logs` / `periodic_instance_logs_query` | `tasks.view` | Filters `q` in memory by `description`. |
| `POST` | `/dashboard/tasks/periodic-instances/{id}/logs` | `periodic_instance_log_add` | `tasks.mutate` | Adds manual activity log entry to instance. |
| `GET` | `/dashboard/tasks/logs/{id}` | `log_detail` | `tasks.view` | Resolves parent task or periodic instance visibility. |
| `GET` / `POST` | `/dashboard/tasks/logs/{id}/edit` | `log_edit` / `log_edit_submit` | `tasks.mutate` | Updates `description` and `datetime`. |
| `GET` / `POST` | `/dashboard/tasks/logs/{id}/delete` | `log_delete` / `log_delete_submit` | `tasks.mutate` | Redirects back to parent task/instance logs page. |
| `GET` | `/dashboard/tasks/push/vapid` | `push_vapid` *(raw)* | `tasks.view` | Returns `text/plain` VAPID public key (`503` if unavailable). |
| `POST` | `/dashboard/tasks/push/subscribe` | `push_subscribe` *(raw)* | `tasks.view` | Upserts subscription JSON (`1 MiB` limit) on `endpoint` conflict; returns `204`. |
| `POST` | `/dashboard/tasks/push/unsubscribe` | `push_unsubscribe` *(raw)* | `tasks.view` | Deletes subscription by `endpoint`; returns `204`. |

### Models & Migrations

Schema migrations registered under `"tasks"`:

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_tasks` | Enables `public.ltree`; creates `task_statuses` (seeded with `To Do` `#6366f1`, `In Progress` `#f59e0b`, `Done` `#22c55e`), `tasks` (unique + GiST `ltree` indexes on `path`), `task_logs`, `periodic_tasks`, `task_push_subscriptions`, and `task_vapid_keys`. |
| 2 | `add_periodic_task_instances` | Creates `periodic_task_instances`; makes `task_logs.task_id` nullable; adds `task_logs.periodic_task_instance_id` with `CHECK` constraint `chk_task_logs_target` ensuring exactly one target FK is set. |
| 3 | `add_task_updates` | Adds `tasks.created_by_id` (`ON DELETE SET NULL`) and creates `task_updates`. |
| 4 | `add_task_attachments` | Creates `task_attachments` joining `tasks.id` to `filesystem.filesystem_nodes.id` (unique `(task_id, v_node_id)`). |

Exported Go types in `plugins/tasks/lib`: `TasksConfig`, `PushSettings`, `TaskUpdate`, `TaskUpdateWrite`, `RegisterPhase`, `ValidationError` (422), `NotFoundError` (404).

### Periodic Worker & Web Push

- **Periodic Worker** (`worker.go`): Registered via `httplib.RegisterServeStartup` and guarded by an atomic `workerStarted` flag so at most one goroutine runs per process. Polls every `30s`, calling `catchUpPeriodic` (transactional `SELECT ... FOR UPDATE`, up to `maxPeriodicCatchUp = 1000` missed instances per run).
- **Web Push & Service Worker** (`push.go`, `js/push_sw.js`, `js/subscribe.js`):
  - `head_nodes["tasks.push"]` (order `40`) injects `subscribe.js`, which auto-subscribes when `Notification.permission === "granted"`, re-subscribes on VAPID key rotation, and listens for the `lariv:notifications-permission` event from `lariv.notifications`.
  - `/sw/tasks.js` (order `10`) handles `push` (default title `"Task"`, default URL `"/dashboard/tasks"`) and `notificationclick` (focuses matching window or opens URL).
  - Dispatch runs asynchronously with a `30s` timeout (`10s` HTTP client timeout). Payloads are truncated on UTF-8 rune boundaries to stay within `3000` bytes. Subscriptions returning HTTP `404` or `410` are deleted automatically.

### HTML Fragments (`plugins/tasks/lib/fragments`)

Registers 4 named fragments:

- `FragDocument` (`"lariv.tasks.document"`) — `Shell`
- `FragNav` (`"lariv.tasks.nav"`) — `Nav`
- `FragBody` (`"lariv.tasks.body"`) — `Body`
- `FragPushHead` (`"lariv.tasks.push_head"`) — inline Web Push subscribe script

Also exports `templ` view components (`TaskTable`, `TaskDetail`, `TaskForm`, `TaskUpdateDetail`, `TaskUpdateForm`, `StatusTable`, `StatusDetail`, `StatusForm`, `PeriodicTable`, `PeriodicDetail`, `PeriodicForm`, `PeriodicInstanceDetail`, `LogTable`, `LogDetail`, `LogForm`, `ConfirmDelete`, `Sidebar`, `Breadcrumbs`, `ErrorPage`), `Child`, `Fail`, `WithPage`/`PageFrom`, and all `*View`/`*Row` structs.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin and phase metadata

```go
plugin := taskslib.GetPlugin()
fmt.Println("name:", plugin.Name)
fmt.Println("version:", plugin.Version)
fmt.Println("fingerprint:", plugin.Fingerprint)
fmt.Println("deps:", len(plugin.Dependencies))
fmt.Println("phase:", taskslib.RegisterPhaseMeta.Name, taskslib.RegisterPhaseMeta.Fingerprint)
```

Output:

```text
name: lariv.tasks
version: v0.0.1
fingerprint: 845d7fba-8407-42af-b1f1-8d6de384af56
deps: 11
phase: lariv.tasks.register 97ba0650-65a1-4050-bb17-63db6dc7126c
```

### 2. Installing `lariv.tasks` on an in-memory `core.App`

```go
app := &core.App{}
routes := map[string]core.AppGetter[httplib.Route]{}
frags := map[string]httplib.HTMLFrag{}
app.SetItem(&routes, "routes")
app.SetItem(&frags, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
app.SetItem(&map[string]*cobra.Command{}, "commands")
app.SetItem(&map[string]any{}, "config")
app.SetItem(&map[string]any{}, "dashboard", "apps")
webcomponents.SeedHeadNodes(app)
app.SetItem(func(path, source string, order int) error {
	app.SetItem(source, "pwa", "sw_modules", path)
	return nil
}, "pwa", "services", "register_sw")

_ = userslib.Install(app)
_ = taskslib.Install(app)

tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "p_tasks")
_, hasTaskModel := app.GetItem[*pgdb.Model]("models", "lariv", "task")
_, hasSW := app.GetItem[string]("pwa", "sw_modules", "/sw/tasks.js")
_, hasPushFrag := frags["lariv.tasks.push_head"]

fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Route)
fmt.Println("routes:", len(routes) > 0, "task model:", hasTaskModel)
fmt.Println("sw registered:", hasSW, "push head frag:", hasPushFrag)
fmt.Println("view admin:", userslib.Allowed(app, taskslib.AllowView, userslib.RoleAdmin))
fmt.Println("view unassigned:", userslib.Allowed(app, taskslib.AllowView, userslib.RoleUnassigned))
fmt.Println("mutate admin:", userslib.Allowed(app, taskslib.AllowMutate, userslib.RoleAdmin))
fmt.Println("mutate superuser:", userslib.Allowed(app, taskslib.AllowMutate, userslib.RoleSuperuser))
```

Output:

```text
tile: p_tasks Tasks clipboard-list GET /dashboard/tasks
routes: true task model: true
sw registered: true push head frag: true
view admin: true
view unassigned: false
mutate admin: false
mutate superuser: true
```

### 3. Matching `ValidationError` and `NotFoundError`

```go
var err error = taskslib.ValidationError{Message: "title is required"}
var verr taskslib.ValidationError
fmt.Println("validation:", errors.As(err, &verr), verr.Error())

err = taskslib.NotFoundError{Message: "task not found"}
var nerr taskslib.NotFoundError
fmt.Println("not found:", errors.As(err, &nerr), nerr.Error())
```

Output:

```text
validation: true title is required
not found: true task not found
```

### 4. Providing `[tasks]` VAPID configuration

```go
app := &core.App{}
app.SetItem(&taskslib.TasksConfig{
	VapidPublicKey:  "pub-key",
	VapidPrivateKey: "priv-key",
	VapidSubject:    "mailto:ops@example.com",
}, "config", "tasks")

cfg, ok := app.GetItem[*taskslib.TasksConfig]("config", "tasks")
fmt.Println("ok:", ok, "subject:", cfg.VapidSubject)
fmt.Println("allowlists:", taskslib.AllowView, taskslib.AllowMutate)
```

Output:

```text
ok: true subject: mailto:ops@example.com
allowlists: tasks.view tasks.mutate
```

### 5. Lifecycle teardown (`RegisterPhase.End`)

```go
var phase taskslib.RegisterPhase
fmt.Println("end err:", phase.End(&core.App{}))
```

Output:

```text
end err: <nil>
```

## Key Design Decisions

- **Assignee vs. editor separation**: `mayEditTask` forbids the assignee from opening or submitting the edit form (even if the assignee is a superuser), returning HTTP `401`. Assignees transition tasks via status buttons (`maySetStatus`).
- **Non-leaking visibility scoping**: Non-superusers see only tasks where they are `assigned_to_id` or `created_by_id` (and only periodic tasks/instances where they are `assigned_to_id`). When `includeAncestors` expands ltree paths for the default tree view, `tasksByPaths` re-applies the actor filter so hidden ancestors are never leaked. Hidden and missing records both return `NotFoundError`.
- **Safe `ltree` hierarchy mutation & deletion**: `parentPathFor` rejects self-parents and cycles (`pathCycles`). `moveSubtree` rewrites descendant paths with `public.subpath`, and `deleteTask` promotes direct children to root subtrees by stripping the deleted node's path prefix before deleting the row.
- **Separate `periodic_task_instances` table & exclusive log target**: Materializing a periodic task inserts into `periodic_task_instances` rather than `tasks`. Migration v2 enforces `chk_task_logs_target` so every `task_logs` row references exactly one of `task_id` or `periodic_task_instance_id`.
- **Transactional catch-up on write and poll**: `pollPeriodic`, `periodicCreateSubmit`, and `periodicEditSubmit` all call `catchUpPeriodic`, which locks the `periodic_tasks` row `FOR UPDATE` and caps catch-up at `1000` instances per run. An older single-step CAS helper (`materializePeriodic`) remains in `worker.go` but is unused by the poller.
- **Model vs. SQL schema nuance**: `models.lariv.periodic_task` and `models.lariv.periodic_task_instance` declare a `created_by_id` field that is not present in SQL migrations v1–v4 (`created_by_id` exists only on `tasks` and `task_updates`).
- **Search implementation split**: Task list/picker and periodic-instance tables evaluate Lucene queries in SQL via `shiftPlaceholders`. Status, periodic template, and activity log tables pass a Lucene schema to CodeMirror for editor assistance, but currently filter `q` in memory using case-insensitive substring matching.
- **Permissive status colors**: `color.go` defines a 12-color `statusPalette`, while status forms and store inserts/updates accept any valid 24-bit RGB hex color (`0x000000`–`0xffffff`).
- **Zero-config VAPID fallback**: If `[tasks]` lacks complete VAPID settings, `ensureSettings` loads or generates and persists a singleton keypair in `tasks.task_vapid_keys`, so Web Push works out of the box without pre-configured keys.
- **Status-preserving fragment rendering & modal isolation**: `renderPage` delegates HTTP `200` responses to `httplib.HTMLFragHandler`, renders non-`200` responses directly to preserve validation/not-found status codes, and enables `page.Modal` only on `GET` partial requests so validation re-renders replace forms cleanly without nested modals.
- **Dashboard tile key**: The launchpad tile is registered under `dashboard.apps["p_tasks"]` rather than `"lariv.tasks"`.

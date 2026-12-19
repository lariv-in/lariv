# `lariv.crm`

`lariv.crm` (`v0.0.1`, fingerprint `55507b4a-b9a6-4f14-a091-a3b994408113`) manages the CRM sales pipeline on PostgreSQL: active, converted, and failed leads, lead tags and tag links, lead updates, immutable lead timeline entries, 18 bus CRUD/lifecycle services, Lucene-searchable HTML tables and modal forms, and a dashboard launchpad tile.

## Lifecycle & Dependencies

`lariv.crm` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.crm.register`, fingerprint `454ea3a9-c09d-4f61-8894-137c93fccbf7`) with no `Provide`, `Run`, or teardown work (`RegisterPhase.End` is a no-op).

```mermaid
flowchart LR
    subgraph Deps["Plugin & Phase Dependencies"]
        PG["lariv.pgdb<br/>(provide_pgdb, register_pgdb_config)"]
        MG["lariv.migration<br/>(provide_migration)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_routes)"]
        US["lariv.users<br/>(lariv.users.register)"]
        DB["lariv.dashboard<br/>(provide_apps, register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
        CO["lariv.companies<br/>(provide, register)"]
        CT["lariv.contacts<br/>(register)"]
        TP["lariv.transacting_party<br/>(register)"]
        HT["lariv.html_template"]
    end

    R["Register: lariv.crm.register<br/>(Install)"]

    PG --> R
    MG --> R
    HS --> R
    WC --> R
    US --> R
    DB --> R
    CM --> R
    CO --> R
    CT --> R
    TP --> R
    HT -.->|"plugin dep"| R

    R --> M["6 pgdb models +<br/>crm migration v1"]
    R --> S["18 crm.services.*<br/>bus functions"]
    R --> UI["3 HTML fragments,<br/>95 mounted routes"]
    R --> T["dashboard.apps.lariv.crm<br/>+ crm.access allowlist"]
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
| `lariv.companies` | `v0.0.1` | `332f61c9-30eb-4840-919e-6ed77db50542` |
| `lariv.contacts` | `v0.0.1` | `d5be0c53-600e-45c9-9299-646209a8d13e` |
| `lariv.transacting_party` | `v0.0.1` | `7c277483-50aa-40cd-86ec-12a56c829a91` |

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `models.lariv.lead` | `*pgdb.Model` | Written (Register), Read | Column catalog for `crm.leads` (`DefaultSearchField: "notes"`). |
| `models.lariv.converted_lead` | `*pgdb.Model` | Written (Register) | Column catalog for `crm.converted_leads` (`DefaultSearchField: "lead_id"`). |
| `models.lariv.failed_lead` | `*pgdb.Model` | Written (Register) | Column catalog for `crm.failed_leads` (`DefaultSearchField: "reason"`). |
| `models.lariv.lead_tag` | `*pgdb.Model` | Written (Register), Read | Column catalog for `crm.lead_tags` (`DefaultSearchField: "name"`). |
| `models.lariv.lead_update` | `*pgdb.Model` | Written (Register) | Column catalog for `crm.lead_updates` (`DefaultSearchField: "description"`). |
| `models.lariv.lead_timeline` | `*pgdb.Model` | Written (Register) | Column catalog for `crm.lead_timelines` (`DefaultSearchField: "content"`). |
| `crm.services.create_lead` | `CreateLeadFunc` | Written (Register) | Validates party/assignee, creates lead, syncs tags, appends `"Lead created"` timeline entry. |
| `crm.services.update_lead` | `UpdateLeadFunc` | Written (Register) | Validates party/assignee, updates lead, syncs tags when `ReplaceTags` is true. |
| `crm.services.delete_lead` | `DeleteLeadFunc` | Written (Register) | Deletes an active lead; rejects converted/failed leads with `ConflictError`. |
| `crm.services.get_lead` | `GetLeadFunc` | Written (Register) | Loads `LeadRecord` with lifecycle status, tags, resolved party/company, and assignee name. |
| `crm.services.search_leads` | `SearchLeadsFunc` | Written (Register) | Searches leads by Lucene query, status filter (`""` = all), and limit. |
| `crm.services.convert_lead` | `ConvertLeadFunc` | Written (Register) | Marks an active lead converted and appends `"Lead converted"` to the timeline. |
| `crm.services.fail_lead` | `FailLeadFunc` | Written (Register) | Marks an active or converted lead failed (deleting any `converted_leads` row) and records the reason on the timeline. |
| `crm.services.reactivate_lead` | `ReactivateLeadFunc` | Written (Register) | Returns a failed or converted lead to active status and appends a timeline entry. |
| `crm.services.create_lead_tag` | `CreateLeadTagFunc` | Written (Register) | Creates a tag with trimmed unique name and normalized 6-digit hex color. |
| `crm.services.update_lead_tag` | `UpdateLeadTagFunc` | Written (Register) | Updates a tag's name and color. |
| `crm.services.delete_lead_tag` | `DeleteLeadTagFunc` | Written (Register) | Deletes a tag by ID (cascades `lead_tag_links`). |
| `crm.services.get_lead_tag` | `GetLeadTagFunc` | Written (Register) | Loads a tag by ID. |
| `crm.services.search_lead_tags` | `SearchLeadTagsFunc` | Written (Register) | Searches tags by Lucene query and limit. |
| `crm.services.create_lead_update` | `CreateLeadUpdateFunc` | Written (Register) | Inserts a lead update (defaults zero `Datetime` to now UTC). |
| `crm.services.update_lead_update` | `UpdateLeadUpdateFunc` | Written (Register) | Updates an existing lead update. |
| `crm.services.delete_lead_update` | `DeleteLeadUpdateFunc` | Written (Register) | Deletes a lead update by ID. |
| `crm.services.get_lead_update` | `GetLeadUpdateFunc` | Written (Register) | Loads a lead update by ID. |
| `crm.services.search_lead_updates` | `SearchLeadUpdatesFunc` | Written (Register) | Lists lead updates for `leadID` (or all when `<= 0`) filtered by case-insensitive `description` substring. |
| `dashboard.apps.lariv.crm` | `dashboard.AppTile` | Written (Register) | Launchpad tile (`Key: "lariv.crm"`, `VerboseName: "CRM"`, `Route: GET /dashboard/crm/leads`, `Icon: "briefcase"`, `Type: PluginTypeApp`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers `crm` migration v1 (`create_crm`). |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts routes (via `httplib.Mount`) and registers HTML fragments (via `httplib.Register`). |
| `users.allowlists` | `*allowlists` | Mutated (Register) | Seeds empty `crm.access` allowlist via `usersLib.SetAllowlist`. |
| `db.pg` | `*pgxpool.Pool` | Read (request/service) | Shared PostgreSQL connection pool. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route resolution) | Wraps every CRM route for authentication. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Resolves `(id, role, superuser, ok)` for `crm.access` enforcement and update authorship. |
| `transacting_party.services.get_transacting_party` | `GetTransactingPartyFunc` | Read (service/detail) | Resolves party display name, company ID, and detail href. |
| `transacting_party.services.require_existing` | `RequireExistingTransactingPartyFunc` | Read (create/update) | Verifies a `transacting_party_id` exists before writing a lead. |
| `transacting_party.services.display_name` | `TransactingPartyDisplayNameFunc` | Read (form re-render) | Preserves transacting party display label on 422 validation errors. |
| `companies.services.company_display_label` | `CompanyDisplayLabelFunc` | Read (detail) | Resolves company display name for `LeadRecord.CompanyName`. |

## Surface Area

### Configuration

`lariv.crm` defines no plugin-specific TOML config. Access is controlled through the `AllowAccess` (`"crm.access"`) allowlist, which is seeded empty on install (superuser-only until a deployment grants roles via `users.GrantAllowlist` or `users.SetAllowlist`).

### HTTP Routes (`routeOwner = "crm"`)

`installRoutes` mounts 43 route specs (22 `GET`, 8 `QUERY`, 13 `POST`) = **95 total mounted routes** including `/partials/...` for every `GET`/`QUERY` route and `/nav/...` for every `GET` route. Every route is wrapped by `guardedHandler` (requires `users.guards.auth`, then checks `actor.Superuser || usersLib.Allowed(app, AllowAccess, actor.Role)`).

| Route Name(s) | Method(s) | Path | Notes |
| --- | --- | --- | --- |
| `leads_list` / `leads_list_query` | `GET` / `QUERY` | `/dashboard/crm/leads` | Active leads list (alias for `/active`). |
| `active_leads_list` / `active_leads_list_query` | `GET` / `QUERY` | `/dashboard/crm/leads/active` | Active leads table with Lucene search, sort, columns, pagination. |
| `converted_leads_list` / `converted_leads_list_query` | `GET` / `QUERY` | `/dashboard/crm/leads/converted` | Converted leads table. |
| `failed_leads_list` / `failed_leads_list_query` | `GET` / `QUERY` | `/dashboard/crm/leads/failed` | Failed leads table. |
| `lead_create` / `lead_create_submit` | `GET` / `POST` | `/dashboard/crm/leads/create` | Modal form and submit handler. |
| `lead_detail` | `GET` | `/dashboard/crm/leads/{id}` | Active lead detail; redirects converted/failed leads to their respective detail routes. |
| `lead_edit` / `lead_edit_submit` | `GET` / `POST` | `/dashboard/crm/leads/{id}/edit` | Edit lead; exposes/updates `reason` when status is `failed`. |
| `lead_delete` / `lead_delete_submit` | `GET` / `POST` | `/dashboard/crm/leads/{id}/delete` | Delete active lead only (`ConflictError` -> 422 for converted/failed). |
| `lead_convert` / `lead_convert_submit` | `GET` / `POST` | `/dashboard/crm/leads/{id}/convert` | Converts active lead and redirects to `converted_lead_detail`. |
| `lead_fail` / `lead_fail_submit` | `GET` / `POST` | `/dashboard/crm/leads/{id}/fail` | Marks active or converted lead failed and redirects to `failed_lead_detail`. |
| `converted_lead_detail` | `GET` | `/dashboard/crm/converted-leads/{id}` | Detail page looked up by `converted_leads.id`. |
| `converted_lead_reactivate` | `POST` | `/dashboard/crm/converted-leads/{id}/reactivate` | Returns converted lead to active status. |
| `failed_lead_detail` | `GET` | `/dashboard/crm/failed-leads/{id}` | Detail page looked up by `failed_leads.id`. |
| `failed_lead_reactivate` | `POST` | `/dashboard/crm/failed-leads/{id}/reactivate` | Returns failed lead to active status. |
| `lead_tags_list` / `lead_tags_list_query` | `GET` / `QUERY` | `/dashboard/crm/lead-tags` | Lead tags table (sortable by `Name`). |
| `lead_tags_select` / `lead_tags_select_query` | `GET` / `QUERY` | `/dashboard/crm/lead-tags/pick` | Tag picker (`multi=1` by default; pass `multi=0` for single-select). |
| `lead_tags_selected` / `lead_tags_selected_query` | `GET` / `QUERY` | `/dashboard/crm/lead-tags/selected` | Paginated selected-tags table for `<lariv-input-many-to-many>` (sortable by `name`/`color`). |
| `lead_tag_create` / `lead_tag_create_submit` | `GET` / `POST` | `/dashboard/crm/lead-tags/create` | Create tag; finishes via `webcomponents.FinishFkeyOrRedirect`. |
| `lead_tag_detail` / `lead_tag_detail_query` | `GET` / `QUERY` | `/dashboard/crm/lead-tags/{id}` | Tag detail page with embedded leads table filtered by tag ID. |
| `lead_tag_edit` / `lead_tag_edit_submit` | `GET` / `POST` | `/dashboard/crm/lead-tags/{id}/edit` | Edit tag. |
| `lead_tag_delete` / `lead_tag_delete_submit` | `GET` / `POST` | `/dashboard/crm/lead-tags/{id}/delete` | Delete tag. |
| `lead_update_add` | `POST` | `/dashboard/crm/leads/{lead_id}/updates` | Quick-add update form on lead detail (author set to `actor.UserID`). |
| `lead_update_detail` | `GET` | `/dashboard/crm/lead-updates/{id}` | Lead update detail page. |
| `lead_update_edit` / `lead_update_edit_submit` | `GET` / `POST` | `/dashboard/crm/lead-updates/{id}/edit` | Edit lead update (author, datetime, description). |
| `lead_update_delete` / `lead_update_delete_submit` | `GET` / `POST` | `/dashboard/crm/lead-updates/{id}/delete` | Delete lead update and redirect to `lead_detail`. |

### Models & Migration (`crm` schema, v1 `create_crm`)

`search_path` during `Up` is `crm`, so cross-schema references qualify `transacting_party.*` and `users.*`.

| Table | Key Columns & Constraints |
| --- | --- |
| `crm.leads` | `id` (`bigserial PK`), `created_at`/`updated_at` (`timestamptz`), `transacting_party_id` (`NOT NULL FK -> transacting_party.transacting_parties ON DELETE RESTRICT`), `source` (`varchar(32)`), `notes` (`text`), `assigned_to_id` (`FK -> users.users ON DELETE SET NULL`), `order_expected_date` (`date`). Indexes on `transacting_party_id`, `assigned_to_id`. |
| `crm.converted_leads` | `id` (`bigserial PK`), `created_at`, `lead_id` (`NOT NULL UNIQUE FK -> leads ON DELETE CASCADE`), `converted_at` (`timestamptz NOT NULL`), `transacting_party_id` (`NOT NULL FK -> transacting_party.transacting_parties ON DELETE RESTRICT`). |
| `crm.failed_leads` | `id` (`bigserial PK`), `created_at`, `lead_id` (`NOT NULL UNIQUE FK -> leads ON DELETE CASCADE`), `failed_at` (`timestamptz NOT NULL`), `reason` (`text`), `transacting_party_id` (`NOT NULL FK -> transacting_party.transacting_parties ON DELETE RESTRICT`). |
| `crm.lead_tags` | `id` (`bigserial PK`), `created_at`/`updated_at`, `name` (`text NOT NULL UNIQUE`), `color` (`text NOT NULL DEFAULT '#6366f1'`). |
| `crm.lead_tag_links` | Composite PK `(lead_id, lead_tag_id)`, both `ON DELETE CASCADE`; secondary index on `lead_tag_id`. |
| `crm.lead_updates` | `id` (`bigserial PK`), `created_at`/`updated_at`, `lead_id` (`NOT NULL FK -> leads ON DELETE CASCADE`), `created_by_id` (`NOT NULL FK -> users.users ON DELETE RESTRICT`), `datetime` (`timestamptz NOT NULL`), `description` (`text NOT NULL`). |
| `crm.lead_timelines` | `id` (`bigserial PK`), `created_at` (`timestamptz NOT NULL`), `content` (`text NOT NULL`), `lead_id` (`NOT NULL FK -> leads ON DELETE CASCADE`). |

`Down` drops all seven tables in reverse dependency order with `CASCADE`.

### HTML Fragments & Components (`plugins/crm/lib/fragments`)

Registers 3 HTML fragments: `FragDocument` (`lariv.crm.document`), `FragNav` (`lariv.crm.nav`), and `FragBody` (`lariv.crm.body`).

- **Layout components**: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ErrorPage`.
- **Page components**: `LeadTableSection`, `LeadsHubPage`, `LeadDetailPage`, `LeadTagListPage`, `LeadTagPickerPage`, `LeadTagDetailPage`, `LeadUpdateDetailPage`.
- **Form components**: `LeadForm`, `ConvertLeadForm`, `FailLeadForm`, `LeadTagForm`, `LeadUpdateForm`, `DeleteConfirm`.
- **Helpers & view types**: `Child`, `Fail`, `WithPage`, `PageFrom`, `Page`, `Crumb`, `SidebarView`, `SidebarSection`, `SidebarItem`, `SelectOption`, `LeadRow`, `LeadTableView`, `LeadTagChipView`, `LeadUpdateItemView`, `LeadTimelineItemView`, `LeadDetailView`, `LeadFormView`, `ConvertLeadView`, `FailLeadView`, `DeleteView`, `LeadTagRow`, `LeadTagListView`, `LeadTagPickerView`, `LeadTagDetailView`, `LeadTagFormView`, `LeadUpdateDetailView`, `LeadUpdateFormView`.

### Exported Go API (`plugins/crm/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase`, `Install`, `AllowAccess`.
- **Models & errors**: `LeadModel`, `LeadTagModel`, `LeadUpdateModel`, `Lead`, `LeadRecord`, `LeadWrite`, `LeadListRow`, `ConvertedLead`, `FailedLead`, `LeadTag`, `LeadUpdate`, `LeadUpdateWrite`, `LeadTimeline`, `ValidationError`, `NotFoundError`, `ConflictError`.
- **Sources & colors**: `LeadSourceWebForm`, `LeadSourceColdOutreach`, `LeadSourceScrapeList`, `LeadSourceReferral`, `LeadSourceOther`, `LeadSourceChoice`, `LeadSourceChoices`, `ParseLeadSource`, `LeadSourceLabel`, `LeadStatusActive`, `LeadStatusConverted`, `LeadStatusFailed`, `DefaultTagColor`, `RandomTagColor`, `ParseTagColor`.
- **Service type aliases**: `CreateLeadFunc`, `UpdateLeadFunc`, `DeleteLeadFunc`, `GetLeadFunc`, `SearchLeadsFunc`, `ConvertLeadFunc`, `FailLeadFunc`, `ReactivateLeadFunc`, `CreateLeadTagFunc`, `UpdateLeadTagFunc`, `DeleteLeadTagFunc`, `GetLeadTagFunc`, `SearchLeadTagsFunc`, `CreateLeadUpdateFunc`, `UpdateLeadUpdateFunc`, `DeleteLeadUpdateFunc`, `GetLeadUpdateFunc`, `SearchLeadUpdatesFunc`.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Parsing and labeling lead sources

```go
for _, raw := range []string{"", "referral", "web_form", "unknown"} {
	parsed, ok := crmlib.ParseLeadSource(raw)
	fmt.Printf("%q -> (%q, %v, label=%q)\n", raw, parsed, ok, crmlib.LeadSourceLabel(parsed))
}
```

Output:

```text
"" -> ("", true, label="")
"referral" -> ("referral", true, label="Referral")
"web_form" -> ("web_form", true, label="Web form")
"unknown" -> ("", false, label="")
```

### 2. Normalizing lead tag hex colors

```go
for _, raw := range []string{"AABBCC", " #3b82F6 ", "#fff", "#zzzzzz"} {
	color, ok := crmlib.ParseTagColor(raw)
	fmt.Printf("%q -> (%q, %v)\n", raw, color, ok)
}
```

Output:

```text
"AABBCC" -> ("#aabbcc", true)
" #3b82F6 " -> ("#3b82f6", true)
"#fff" -> ("", false)
"#zzzzzz" -> ("", false)
```

### 3. Installing models, routes, fragments, and services in memory

```go
app := &core.App{}
routes := map[string]core.AppGetter[httplib.Route]{}
frags := map[string]httplib.HTMLFrag{}
app.SetItem(&routes, "routes")
app.SetItem(&frags, "html_frags")
app.SetItem(&migrationlib.Registry{}, "migrations")

if err := crmlib.Install(app); err != nil {
	fmt.Println("error:", err)
	return
}
leadModel, err := crmlib.LeadModel(app)
fmt.Println("lead model:", leadModel.Schema+"."+leadModel.Table, "err:", err)
fmt.Println("mounted routes:", len(routes))
fmt.Println("registered fragments:", len(frags))
```

Output:

```text
lead model: crm.leads err: <nil>
mounted routes: 95
registered fragments: 3
```

## Key Design Decisions

- **Separate terminal-state tables with one-to-one unique FKs**: `crm.converted_leads` and `crm.failed_leads` reference `crm.leads(id)` via `UNIQUE` foreign keys rather than using a status column. Active leads are rows absent from both tables. `convertLead` rejects already-converted or already-failed leads, `failLead` permits transitioning directly from `converted` to `failed` by removing the `converted_leads` row, and `reactivateLead` deletes `failed_leads` (checked first) or `converted_leads` to return to active.
- **Deterministic lead tag replacement**: `syncLeadTagsTx` deletes existing `lead_tag_links`, filters non-positive IDs, deduplicates, and sorts IDs before re-inserting. On update, tags are touched only when `LeadWrite.ReplaceTags` is `true`, keeping partial programmatic updates safe.
- **Lucene subquery placeholder shifting**: `listLeads` and `listLeadTags` evaluate Lucene predicates via `model.EvaluateLuceneQuery`, compile an `id`-only subquery, and run `shiftPlaceholders` to bump `$1..$N` so the subquery embeds cleanly inside outer parameterized SQL.
- **Cross-schema reads for list performance**: While writes and single-record detail hydration validate via `transacting_party.services.*` and `companies.services.*`, `listLeads` joins `transacting_party.transacting_parties`, `companies.companies`, and `contacts.contacts` directly in SQL for pagination and sorting by `Name`, `Company`, `Email`, or `Source`.
- **Fail-closed allowlist**: `installRoutes` seeds `crm.access` empty, so routes admit superusers only until a deployment explicitly grants roles. `ConflictError` maps to HTTP `422` in `statusFor` so invalid state transitions render cleanly inside inline modal forms.
- **Modal wrapping rule**: `renderPage` sets `page.Modal = true` only on partial `GET` requests. Failed `POST` submissions (`422`) render the bare form so `<lariv-form>` replaces itself in place without nesting a second `<lariv-modal>`.
- **Selected-tags pagination clamping**: `listLeadTagsByIDs` clamps `page` to `min(page, totalPages(total, pageSize))` so removing the last item on the final page immediately falls back to the new last page instead of showing an empty table.
- **Merged request parsing**: `requestValues` merges URL query parameters with bounded form bodies (`4 MiB` total, `1 MiB` per multipart part) for non-`GET` methods, including `QUERY`.

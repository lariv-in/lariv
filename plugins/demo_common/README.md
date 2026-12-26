# `lariv.demo_common`

Shared plugin code that applies across all Lariv demos.

## Features

- **Login prefill from URL query parameters**: Registers the `lariv.demo_common.login_prefill` HTML fragment on `http_server`'s `html_frags` registry and attaches it to `users.login_links`. On `/users/login`, any empty `email` or `password` input inside the enclosing `<lariv-form>` is prefilled from `window.location.search` (for example, `/users/login?email=admin@example.com&password=secret`).
- **Preserve query parameters when navigating to login**:
  - **Server-side redirects**: Wraps the `serve` command's `RunE` so `WrapRoutesForLoginRedirect` runs after all plugins register and relocate routes. Any `3xx` same-origin redirect from a non-login page to the login path (including `/partials` and `/nav` variants) merges missing query parameters from the incoming request URL.
  - **Client-side links**: Registers the `lariv.demo_common.login_query_head` head node (`Order: 20`) which adds an idempotent capture-phase `click` listener preserving missing query parameters from `window.location.search` when following a same-origin `<a href>` to the login page.
  - Requests and pages already on the login route do not propagate their query parameters onward.

## Bus Keys

| Key | Access | Notes |
| :--- | :--- | :--- |
| `html_frags` | Write (`httplib.Register`) | Registers `lariv.demo_common.login_prefill` and `lariv.demo_common.login_query_head` |
| `head_nodes` | Write (`webcomponents.AddHeadNode`) | Adds `demo_common.login_query` |
| `users.login_links` | Write | Adds `lariv.demo_common.login_prefill` |
| `commands["serve"]` | Wrap `RunE` (optional) | Calls `WrapRoutesForLoginRedirect` before `serve` builds its mux |
| `routes` | Wrap (when serving) | Wraps mounted routes with login-redirect query preservation |

## Dependencies

- `lariv.http_server` (`ProvideHTMLFragsPhaseMeta`, `RegisterServeCommandPhaseMeta`)
- `lariv.web_components` (`ProvideWebComponentsPhaseMeta`)
- `lariv.users` (`RegisterPhaseMeta`)

## Behavior Notes

- Only empty fields are prefilled; existing values are preserved.
- Handles both pre-upgrade custom elements (`setAttribute("value", ...)`) and already-upgraded elements (`el.value = ...`).
- Explicit query parameters already present on a redirect `Location` or login link `href` are kept and never overwritten; repeated keys are preserved.
- Propagates `templ.GetNonce(ctx)` onto inline `<script>` tags when CSP nonces are active.
- Nested `<script>` tags inside `<lariv-form>` are not re-executed by `lariv-runtime.js` on `422` error re-renders, so user edits are not overwritten after a failed login attempt.

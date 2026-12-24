# Lariv Web Framework

[![Go Reference](https://pkg.go.dev/badge/github.com/lariv-in/lariv.svg)](https://pkg.go.dev/github.com/lariv-in/lariv)

Lariv is a modular, plugin-based web application framework for Go. Everything is wired on the `core.App` bus through dependency-sorted `Provide → Register → Run` phases—supporting static binaries, dynamically loaded `.so` plugins, PostgreSQL (`pgx`) with per-plugin migrations, Lucene-style search, named HTML fragments, and native web components.

> Requires **Go 1.27+** (generic methods on `core.App`).

## Quickstart

### 1. Database Setup (PostgreSQL)

Install and start PostgreSQL, then create a user and database:

```bash
# Linux (Ubuntu/Debian)
sudo apt update && sudo apt install postgresql postgresql-contrib
sudo systemctl start postgresql

# macOS
brew install postgresql
brew services start postgresql
```

```bash
sudo -u postgres psql
```

```sql
CREATE USER lariv_user WITH PASSWORD 'secure_password';
CREATE DATABASE lariv_db OWNER lariv_user;
\q
```

### 2. Create a Go Project

```bash
mkdir lariv_test
cd lariv_test
go mod init lariv_test
go get github.com/lariv-in/lariv@latest
```

### 3. Add `config.toml`

```toml
[pgdb]
DSN = "postgres://lariv_user:secure_password@localhost:5432/lariv_db?sslmode=disable"
defaultCountry = "IN"

[http_server]
Network = "tcp"
Address = "0.0.0.0:42069"

[web_components]
defaultCountry = "IN"

[users]
# Optional: leave empty to generate ephemeral keys per process in dev.
# For production, provide base64-encoded 64-byte keys.
signingKey = ""
jwtIssuer = ""
defaultTimezone = "Asia/Kolkata"
```

### 4. Add `main.go`

Plugins and phases are topologically sorted automatically from their declared dependencies, so the order passed to `core.Run` does not matter:

```go
package main

import (
	"log"

	"github.com/lariv-in/lariv/core"
	commands "github.com/lariv-in/lariv/plugins/commands/lib"
	config "github.com/lariv-in/lariv/plugins/config/lib"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	html_template "github.com/lariv-in/lariv/plugins/html_template/lib"
	http_server "github.com/lariv-in/lariv/plugins/http_server/lib"
	lariv_codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	users "github.com/lariv-in/lariv/plugins/users/lib"
	web_components "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func main() {
	err := core.Run(
		html_template.GetPlugin(),
		config.GetPlugin(),
		commands.GetPlugin(),
		pgdb.GetPlugin(),
		migration.GetPlugin(),
		http_server.GetPlugin(),
		web_components.GetPlugin(),
		lariv_codemirror.GetPlugin(),
		users.GetPlugin(),
		dashboard.GetPlugin(),
	)
	if err != nil {
		log.Fatal(err)
	}
}
```

### 5. Run Migrations, Create a Superuser, and Serve

```bash
go mod tidy
go run . createsuperuser \
  --name "Admin" \
  --email "superadmin@test.com" \
  --phone "+919000000000" \
  --password "SuperadminPassword1234"
go run . serve
```

Open `http://localhost:42069` and sign in with the credentials you created.

> For a minimal stack with **no database required**, see Example 1 in [`core/README.md`](./core/README.md) (`config`, `commands`, and `http_server` only).

## Architecture

- **`core` Runtime** ([`core/README.md`](./core/README.md)): Validates plugin and phase UUID fingerprints, topologically sorts plugins and phases (`Provide → Register → Run`), executes `Begin`, and unwinds `End` in LIFO order over a shared `*core.App` bus.
- **Infrastructure Plugins**: `config`, `commands`, `pgdb`, `migration`, `http_server`, `html_template`, `web_components`, `dashboard`, `net_rpc`, `phase_stream`, and `script_env`.
- **Feature & Suite Plugins** ([`plugins/README.md`](./plugins/README.md)): 74 modular plugins spanning authentication (`users`, `otp`), content & storage (`filesystem`, `website`, `documents`, `blog`, `mdbook`), AI (`llm_assistant`), CRM, inventory, HR, and finance suites, plus `*_script_env` Lua adapters.

## Documentation

- [Core Runtime & Phases](https://pkg.go.dev/github.com/lariv-in/lariv/core) (`./core/README.md`)
- [Plugin Index](https://pkg.go.dev/github.com/lariv-in/lariv/plugins) (`./plugins/README.md`)
- [HTTP Server & Fragments](https://pkg.go.dev/github.com/lariv-in/lariv/plugins/http_server)
- [Database & Lucene Search](https://pkg.go.dev/github.com/lariv-in/lariv/plugins/pgdb)
- [Schema Migrations](https://pkg.go.dev/github.com/lariv-in/lariv/plugins/migration)
- [Users & Auth](https://pkg.go.dev/github.com/lariv-in/lariv/plugins/users)
- [Website & GrapesJS](https://pkg.go.dev/github.com/lariv-in/lariv/plugins/website)
- [Filesystem](https://pkg.go.dev/github.com/lariv-in/lariv/plugins/filesystem)
- [Dashboard](https://pkg.go.dev/github.com/lariv-in/lariv/plugins/dashboard)
- [LLM Assistant](https://pkg.go.dev/github.com/lariv-in/lariv/plugins/llm_assistant)
- [OTP](https://pkg.go.dev/github.com/lariv-in/lariv/plugins/otp)

## License

MIT — see [LICENSE](./LICENSE).

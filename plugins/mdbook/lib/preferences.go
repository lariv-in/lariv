package lib

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
)

const (
	tablePrefs       = "mdbook.mdbook_preferences"
	defaultSourceDir = "mdbook"
	defaultOutputDir = "mdbook-site"
	defaultURLPrefix = "/book"
)

// Preferences is the singleton row in mdbook.mdbook_preferences.
type Preferences struct {
	ID            int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
	SourceVNodeID int64
	OutputVNodeID int64
	URLPrefix     string
	BuildOnServe  bool
}

func loadPreferences(ctx context.Context, app *core.App) (Preferences, error) {
	pool, err := dbPool(app)
	if err != nil {
		return Preferences{}, err
	}
	var p Preferences
	err = pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, source_vnode_id, output_vnode_id, url_prefix, build_on_serve
		FROM `+tablePrefs+` WHERE id = 1`).Scan(
		&p.ID, &p.CreatedAt, &p.UpdatedAt, &p.SourceVNodeID, &p.OutputVNodeID, &p.URLPrefix, &p.BuildOnServe,
	)
	if err == nil {
		return p, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Preferences{}, err
	}

	ensureDir, err := fsEnsureDirFromBus(app)
	if err != nil {
		return Preferences{}, err
	}
	src, err := ensureDir(ctx, []string{defaultSourceDir}, nil, nil)
	if err != nil {
		return Preferences{}, err
	}
	out, err := ensureDir(ctx, []string{defaultOutputDir}, nil, nil)
	if err != nil {
		return Preferences{}, err
	}
	err = pool.QueryRow(ctx, `
		INSERT INTO `+tablePrefs+` (id, source_vnode_id, output_vnode_id, url_prefix, build_on_serve)
		VALUES (1, $1, $2, $3, true)
		ON CONFLICT (id) DO UPDATE SET id = mdbook_preferences.id
		RETURNING id, created_at, updated_at, source_vnode_id, output_vnode_id, url_prefix, build_on_serve`,
		src.ID, out.ID, defaultURLPrefix,
	).Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt, &p.SourceVNodeID, &p.OutputVNodeID, &p.URLPrefix, &p.BuildOnServe)
	return p, err
}

func savePreferences(ctx context.Context, app *core.App, p Preferences) (Preferences, error) {
	pool, err := dbPool(app)
	if err != nil {
		return Preferences{}, err
	}
	var saved Preferences
	err = pool.QueryRow(ctx, `
		INSERT INTO `+tablePrefs+` (id, source_vnode_id, output_vnode_id, url_prefix, build_on_serve, updated_at)
		VALUES (1, $1, $2, $3, $4, now())
		ON CONFLICT (id) DO UPDATE SET
			source_vnode_id = EXCLUDED.source_vnode_id,
			output_vnode_id = EXCLUDED.output_vnode_id,
			url_prefix = EXCLUDED.url_prefix,
			build_on_serve = EXCLUDED.build_on_serve,
			updated_at = now()
		RETURNING id, created_at, updated_at, source_vnode_id, output_vnode_id, url_prefix, build_on_serve`,
		p.SourceVNodeID, p.OutputVNodeID, p.URLPrefix, p.BuildOnServe,
	).Scan(&saved.ID, &saved.CreatedAt, &saved.UpdatedAt, &saved.SourceVNodeID, &saved.OutputVNodeID, &saved.URLPrefix, &saved.BuildOnServe)
	return saved, err
}

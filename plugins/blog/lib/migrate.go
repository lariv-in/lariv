package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func installMigration(app *core.App) error {
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || registry == nil {
		return errors.New("migrations registry not found; is lariv.migration installed?")
	}
	registry.Add("blog", migration.Migration{
		Name:    "create_blog",
		Version: 1,
		Up:      createBlogUp,
		Down:    createBlogDown,
	})
	return nil
}

func createBlogUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TABLE blog_tags (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			name text NOT NULL
		)`,
		`CREATE INDEX idx_blog_tags_name_trgm ON blog_tags USING gin (name public.gin_trgm_ops)`,
		`CREATE TABLE blogs (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			title text NOT NULL,
			slug varchar(255) NOT NULL UNIQUE,
			description text,
			created_by_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE,
			content text
		)`,
		`CREATE INDEX idx_blogs_created_by_id ON blogs (created_by_id)`,
		`CREATE INDEX idx_blogs_title_trgm ON blogs USING gin (title public.gin_trgm_ops)`,
		`CREATE INDEX idx_blogs_slug_trgm ON blogs USING gin (slug public.gin_trgm_ops)`,
		`CREATE TABLE p_blog_tags (
			blog_id bigint NOT NULL REFERENCES blogs(id) ON DELETE CASCADE,
			blog_tag_id bigint NOT NULL REFERENCES blog_tags(id) ON DELETE CASCADE,
			PRIMARY KEY (blog_id, blog_tag_id)
		)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createBlogDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS p_blog_tags`,
		`DROP TABLE IF EXISTS blogs`,
		`DROP TABLE IF EXISTS blog_tags`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

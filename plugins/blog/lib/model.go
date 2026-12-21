package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

const (
	tablePosts   = "blog.blogs"
	tableTags    = "blog.blog_tags"
	tableTagLink = "blog.p_blog_tags"
)

// Post is one row in blog.blogs.
type Post struct {
	ID          int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Title       string
	Slug        string
	Description *string
	CreatedByID int64
	Content     *string
	AuthorName  string
	Tags        []Tag
}

// Tag is one row in blog.blog_tags.
type Tag struct {
	ID        int64
	CreatedAt time.Time
	UpdatedAt time.Time
	Name      string
}

func installModels(app *core.App) {
	postModel := &pgdb.Model{
		Schema:             "blog",
		Table:              "blogs",
		DefaultSearchField: "title",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[time.Time]{Column: "created_at", HasDef: true},
			&pgdb.Field[time.Time]{Column: "updated_at", HasDef: true},
			&pgdb.Field[string]{Column: "title", Required: true},
			&pgdb.Field[string]{Column: "slug", Required: true},
			&pgdb.Field[*string]{Column: "description"},
			&pgdb.Field[int64]{Column: "created_by_id", Required: true},
			&pgdb.Field[*string]{Column: "content"},
		},
	}
	tagModel := &pgdb.Model{
		Schema:             "blog",
		Table:              "blog_tags",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[time.Time]{Column: "created_at", HasDef: true},
			&pgdb.Field[time.Time]{Column: "updated_at", HasDef: true},
			&pgdb.Field[string]{Column: "name", Required: true},
		},
	}
	app.SetItem(postModel, "models", busNamespace, "post")
	app.SetItem(tagModel, "models", busNamespace, "tag")
}

func postModel(app *core.App) (*pgdb.Model, error) {
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "post")
	if !ok || m == nil {
		return nil, errors.New("blog post model not found")
	}
	return m, nil
}

func tagModel(app *core.App) (*pgdb.Model, error) {
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "tag")
	if !ok || m == nil {
		return nil, errors.New("blog tag model not found")
	}
	return m, nil
}

package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// Page is one row of todo.todo_pages. Only its creator can see it.
type Page struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	Title       string
	CreatedByID int64
}

// Item is one row of todo.todos.
type Item struct {
	ID         int64
	CreatedAt  *time.Time
	UpdatedAt  *time.Time
	UserID     int64
	Checked    bool
	Title      string
	TitleRev   int64   // Monotonic revision checked by splice_title for optimistic concurrency.
	ClientID   *string // Unique client-assigned idempotency key; backfilled with a UUID on snapshot load.
	TodoPageID int64
	Order      int64 // Persisted in the sort_order column.
}

func pageModel(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "todo", "page")
	if !ok || model == nil {
		return nil, errors.New("todo page model not found")
	}
	return model, nil
}

func installModels(app *core.App) {
	pageID := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	pageCreated := &pgdb.Field[*time.Time]{Column: "created_at"}
	pageUpdated := &pgdb.Field[*time.Time]{Column: "updated_at"}
	pageTitle := &pgdb.Field[string]{Column: "title", Required: true}
	pageOwner := &pgdb.Field[int64]{Column: "created_by_id", Required: true}
	app.SetItem(&pgdb.Model{
		Schema:             "todo",
		Table:              "todo_pages",
		DefaultSearchField: "title",
		Fields: []pgdb.ModelField{
			pageID,
			pageCreated,
			pageUpdated,
			pageTitle,
			pageOwner,
		},
	}, "models", "todo", "page")

	itemID := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	itemCreated := &pgdb.Field[*time.Time]{Column: "created_at"}
	itemUpdated := &pgdb.Field[*time.Time]{Column: "updated_at"}
	itemUser := &pgdb.Field[int64]{Column: "user_id", Required: true}
	itemChecked := &pgdb.Field[bool]{Column: "checked", HasDef: true}
	itemTitle := &pgdb.Field[string]{Column: "title", Required: true}
	itemRev := &pgdb.Field[int64]{Column: "title_rev", HasDef: true}
	itemClient := &pgdb.Field[*string]{Column: "client_id"}
	itemPage := &pgdb.Field[int64]{Column: "todo_page_id", Required: true}
	itemOrder := &pgdb.Field[int64]{Column: "sort_order", HasDef: true}
	app.SetItem(&pgdb.Model{
		Schema:             "todo",
		Table:              "todos",
		DefaultSearchField: "title",
		Fields: []pgdb.ModelField{
			itemID,
			itemCreated,
			itemUpdated,
			itemUser,
			itemChecked,
			itemTitle,
			itemRev,
			itemClient,
			itemPage,
			itemOrder,
		},
	}, "models", "todo", "item")
}

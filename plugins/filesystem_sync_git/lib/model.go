package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

const tableGitSyncs = "filesystem_sync_git.filesystem_git_syncs"

// GitSync is one row in filesystem_sync_git.filesystem_git_syncs.
type GitSync struct {
	DirectoryVNodeID     int64
	CreatedAt            time.Time
	UpdatedAt            time.Time
	GitURL               string
	GitIdentifier        string
	LastSyncedCommitHash *string
	Subpath              string
	DirectoryName        string
	DirectoryPath        string
}

func installModel(app *core.App) {
	m := &pgdb.Model{
		Schema:             "filesystem_sync_git",
		Table:              "filesystem_git_syncs",
		DefaultSearchField: "git_url",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "directory_vnode_id", Required: true},
			&pgdb.Field[time.Time]{Column: "created_at", HasDef: true},
			&pgdb.Field[time.Time]{Column: "updated_at", HasDef: true},
			&pgdb.Field[string]{Column: "git_url", Required: true},
			&pgdb.Field[string]{Column: "git_identifier", Required: true},
			&pgdb.Field[*string]{Column: "last_synced_commit_hash"},
			&pgdb.Field[string]{Column: "subpath"},
		},
	}
	app.SetItem(m, "models", busNamespace, "sync")
}

func syncModel(app *core.App) (*pgdb.Model, error) {
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "sync")
	if !ok || m == nil {
		return nil, errors.New("filesystem_sync_git model not found")
	}
	return m, nil
}

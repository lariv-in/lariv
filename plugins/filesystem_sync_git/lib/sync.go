package lib

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	fssync "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// SyncOutcome describes the result of running Git Sync or Force Sync.
type SyncOutcome struct {
	Skipped  bool
	CommitID string
	Summary  fssync.Summary
}

func runGitSync(ctx context.Context, app *core.App, directoryID int64, actor usersLib.Actor, force bool) (SyncOutcome, error) {
	pool, err := dbPool(app)
	if err != nil {
		return SyncOutcome{}, err
	}
	row, err := getGitSync(ctx, pool, app, directoryID)
	if err != nil {
		return SyncOutcome{}, err
	}
	fetched, err := FetchEntries(ctx, row.GitURL, row.GitIdentifier, row.Subpath)
	if err != nil {
		return SyncOutcome{}, err
	}
	if !ShouldMerge(force, row.LastSyncedCommitHash, fetched.CommitID) {
		return SyncOutcome{
			Skipped:  true,
			CommitID: fetched.CommitID,
		}, nil
	}
	syncDir, err := syncDirFromBus(app)
	if err != nil {
		return SyncOutcome{}, err
	}
	var ownerID *int64
	if actor.UserID > 0 {
		uid := actor.UserID
		ownerID = &uid
	}
	summary, err := syncDir(ctx, fetched.Entries, fssync.Options{
		ParentID:    directoryID,
		Actor:       actor,
		EnforceAuth: true,
		OwnerID:     ownerID,
	})
	if err != nil {
		return SyncOutcome{}, fmt.Errorf("merge git tree into directory %d: %w", directoryID, err)
	}
	if err := recordSyncedCommit(ctx, pool, directoryID, fetched.CommitID); err != nil {
		return SyncOutcome{}, err
	}
	return SyncOutcome{
		Skipped:  false,
		CommitID: fetched.CommitID,
		Summary:  summary,
	}, nil
}

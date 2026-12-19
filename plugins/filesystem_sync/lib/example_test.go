package lib_test

import (
	"context"
	"errors"
	"fmt"

	"github.com/lariv-in/lariv/core"
	fssync "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = fssync.Install(app)

	syncFn, ok := app.GetItem[fssync.SyncDirectoryFunc]("filesystem_sync", "services", "sync_directory")
	fmt.Println("published:", ok && syncFn != nil)

	// Calling without Postgres/filesystem services fails cleanly before touching any state.
	_, err := syncFn(context.Background(), []fssync.Entry{
		{
			Name: "docs",
			Kind: fssync.KindDirectory,
			Children: []fssync.Entry{
				{Name: "readme.md", Kind: fssync.KindFile, Content: []byte("hello")},
			},
		},
	}, fssync.Options{ParentID: 0})
	fmt.Println("missing-deps:", err)
	// Output:
	// published: true
	// missing-deps: database pool not found; is lariv.pgdb installed?
}

func ExampleSyncError() {
	cause := errors.New("duplicate key value violates unique constraint")
	err := error(&fssync.SyncError{
		Code:    fssync.ErrCodeConflict,
		Message: `an item named "readme.md" already exists`,
		Err:     cause,
	})

	var se *fssync.SyncError
	if errors.As(err, &se) {
		fmt.Printf("conflict=%v msg=%s unwrapped=%v\n", se.Code == fssync.ErrCodeConflict, se.Error(), errors.Is(err, cause))
	}
	// Output:
	// conflict=true msg=an item named "readme.md" already exists unwrapped=true
}

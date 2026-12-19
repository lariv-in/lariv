package lib

import (
	"context"
	"io"

	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// EntryKind distinguishes directories and files in a sync tree.
type EntryKind int

const (
	// KindFile represents a file VNode entry.
	KindFile EntryKind = iota
	// KindDirectory represents a directory VNode entry whose Children are merged recursively.
	KindDirectory
)

// Entry is one desired file or directory in a directory sync tree.
type Entry struct {
	Name           string
	Kind           EntryKind
	Children       []Entry
	Content        []byte
	Open           func() (io.ReadCloser, error) // preferred over Content when non-nil; may be called twice (compare + store)
	Size           int64                         // optional byte size hint when Open != nil (-1 if unknown; 0 is treated as 0 bytes)
	Permissions    fsLib.Permissions
	HasPermissions bool // when false, defaults to 0644-equivalent for files and 0755-equivalent for directories
}

// Options configures a SyncDirectory call.
type Options struct {
	ParentID    int64                // target directory VNode ID; 0 targets root, negative returns ErrCodeNotFound
	Actor       usersLib.Actor       // actor passed to authorize_create_in and authorize_change when EnforceAuth is true
	EnforceAuth bool                 // enables permission checks for create, update, and deleted-subtree nodes
	OwnerID     *int64               // owner_id assigned to newly inserted nodes; existing nodes keep theirs
	Role        *string              // role assigned to newly inserted nodes; existing nodes keep theirs
	OnProgress  func(ProgressEvent)  // optional callback invoked after each staged update or insert
}

// ProgressEvent reports progress while staging and committing directory changes.
type ProgressEvent struct {
	Phase     string
	Processed int64
	Total     int64
	Path      string
}

// Summary describes the changes committed by SyncDirectory.
type Summary struct {
	DirsCreated    int64
	DirsKept       int64
	FilesCreated   int64
	FilesUpdated   int64
	FilesUnchanged int64
	NodesDeleted   int64
}

// ErrorCode classifies SyncDirectory errors so callers can map HTTP statuses without sentinel vars.
type ErrorCode int

const (
	// ErrCodeValidation indicates an invalid target kind, empty/invalid name, or duplicate entry in the sync tree.
	ErrCodeValidation ErrorCode = iota + 1
	// ErrCodeForbidden indicates EnforceAuth rejected create, update, or subtree delete access.
	ErrCodeForbidden
	// ErrCodeConflict indicates a Postgres unique constraint violation (SQLSTATE 23505) on insert.
	ErrCodeConflict
	// ErrCodeNotFound indicates ParentID is negative or does not reference an existing VNode.
	ErrCodeNotFound
)

// SyncError is a classified error returned by SyncDirectory.
type SyncError struct {
	Code    ErrorCode
	Message string
	Err     error
}

// Error returns Message if set, otherwise Err.Error(), or "sync failed".
func (e *SyncError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return "sync failed"
}

// Unwrap returns the underlying error, if any.
func (e *SyncError) Unwrap() error {
	return e.Err
}

// SyncDirectoryFunc is the unnamed service type published at filesystem_sync.services.sync_directory.
type SyncDirectoryFunc = func(ctx context.Context, entries []Entry, opts Options) (Summary, error)

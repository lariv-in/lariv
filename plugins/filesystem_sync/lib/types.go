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
	KindFile EntryKind = iota
	KindDirectory
)

// Entry is one desired file or directory in a directory sync tree.
type Entry struct {
	Name           string
	Kind           EntryKind
	Children       []Entry
	Content        []byte
	Open           func() (io.ReadCloser, error) // preferred over Content when non-nil; may be called twice (compare + store)
	Size           int64                         // optional byte size hint when Open != nil (-1 if unknown)
	Permissions    fsLib.Permissions
	HasPermissions bool
}

// Options configures a SyncDirectory call.
type Options struct {
	ParentID    int64
	Actor       usersLib.Actor
	EnforceAuth bool
	OwnerID     *int64
	Role        *string
	OnProgress  func(ProgressEvent)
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
	ErrCodeValidation ErrorCode = iota + 1
	ErrCodeForbidden
	ErrCodeConflict
	ErrCodeNotFound
)

// SyncError is a classified error returned by SyncDirectory.
type SyncError struct {
	Code    ErrorCode
	Message string
	Err     error
}

func (e *SyncError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return "sync failed"
}

func (e *SyncError) Unwrap() error {
	return e.Err
}

// SyncDirectoryFunc is the unnamed service type published at filesystem_sync.services.sync_directory.
type SyncDirectoryFunc = func(ctx context.Context, entries []Entry, opts Options) (Summary, error)

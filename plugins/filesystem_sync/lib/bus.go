package lib

import (
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// The filesystem_sync plugin reads and publishes these keys on core.App.
//
// Consumed:
//
//	db.pg                                 *pgxpool.Pool, set by lariv.pgdb.
//	models.filesystem.node                *pgdb.Model, set by lariv.filesystem.
//	filesystem.services.get_store         fsLib.GetStoreFunc
//	filesystem.services.notify_change     fsLib.NotifyChangeFunc
//	filesystem.services.encode_label      fsLib.EncodeLabelFunc
//	filesystem.services.decode_label      fsLib.DecodeLabelFunc
//	filesystem.services.sanitize_name     fsLib.SanitizeNameFunc
//	filesystem.services.authorize_create_in fsLib.AuthorizeCreateInFunc
//	filesystem.services.authorize_change  fsLib.AuthorizeChangeFunc
//
// Published:
//
//	filesystem_sync.services.sync_directory SyncDirectoryFunc
const (
	busNamespace = "filesystem_sync"
	busServices  = "services"
	busSyncDir   = "sync_directory"
)

type busDeps struct {
	pool              *pgxpool.Pool
	model             *pgdb.Model
	store             fsLib.Filestore
	notifyChange      fsLib.NotifyChangeFunc
	encodeLabel       fsLib.EncodeLabelFunc
	decodeLabel       fsLib.DecodeLabelFunc
	sanitizeName      fsLib.SanitizeNameFunc
	authorizeCreateIn fsLib.AuthorizeCreateInFunc
	authorizeChange   fsLib.AuthorizeChangeFunc
}

func loadBusDeps(app *core.App) (busDeps, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return busDeps{}, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	model, ok := app.GetItem[*pgdb.Model]("models", "filesystem", "node")
	if !ok || model == nil {
		return busDeps{}, errors.New("filesystem node model not found; is lariv.filesystem installed?")
	}
	getStore, ok := app.GetItem[fsLib.GetStoreFunc]("filesystem", "services", "get_store")
	if !ok || getStore == nil {
		return busDeps{}, errors.New("filesystem.services.get_store not found")
	}
	store, err := getStore()
	if err != nil {
		return busDeps{}, err
	}
	notifyChange, ok := app.GetItem[fsLib.NotifyChangeFunc]("filesystem", "services", "notify_change")
	if !ok || notifyChange == nil {
		return busDeps{}, errors.New("filesystem.services.notify_change not found")
	}
	encodeLabel, ok := app.GetItem[fsLib.EncodeLabelFunc]("filesystem", "services", "encode_label")
	if !ok || encodeLabel == nil {
		return busDeps{}, errors.New("filesystem.services.encode_label not found")
	}
	decodeLabel, ok := app.GetItem[fsLib.DecodeLabelFunc]("filesystem", "services", "decode_label")
	if !ok || decodeLabel == nil {
		return busDeps{}, errors.New("filesystem.services.decode_label not found")
	}
	sanitizeName, ok := app.GetItem[fsLib.SanitizeNameFunc]("filesystem", "services", "sanitize_name")
	if !ok || sanitizeName == nil {
		return busDeps{}, errors.New("filesystem.services.sanitize_name not found")
	}
	authorizeCreateIn, ok := app.GetItem[fsLib.AuthorizeCreateInFunc]("filesystem", "services", "authorize_create_in")
	if !ok || authorizeCreateIn == nil {
		return busDeps{}, errors.New("filesystem.services.authorize_create_in not found")
	}
	authorizeChange, ok := app.GetItem[fsLib.AuthorizeChangeFunc]("filesystem", "services", "authorize_change")
	if !ok || authorizeChange == nil {
		return busDeps{}, errors.New("filesystem.services.authorize_change not found")
	}
	return busDeps{
		pool:              pool,
		model:             model,
		store:             store,
		notifyChange:      notifyChange,
		encodeLabel:       encodeLabel,
		decodeLabel:       decodeLabel,
		sanitizeName:      sanitizeName,
		authorizeCreateIn: authorizeCreateIn,
		authorizeChange:   authorizeChange,
	}, nil
}

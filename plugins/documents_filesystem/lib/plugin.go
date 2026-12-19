// Package lib implements the lariv.documents_filesystem plugin, which patches
// lariv.documents's Lua sandbox, Go text/HTML templates, and Lua tooltip with
// read-only, permission-checked access to lariv.filesystem VNodes.
//
// Bus keys read directly at evaluation time:
//
//	db.pg               *pgxpool.Pool                                      (from lariv.pgdb)
//	users.current_user  func(context.Context) (int64, string, bool, bool)  (from lariv.users)
//
// It also reads the filesystem model and store via lariv.filesystem helpers
// (filesystem.Model, filesystem.StoreFromBus) and registers four patches keyed
// by "lariv.documents_filesystem" on lariv.documents (Lua env, text template,
// HTML template, and Lua tooltip). It publishes no bus keys of its own.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	documentslib "github.com/lariv-in/lariv/plugins/documents/lib"
	filesystemlib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs the documents patches.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.documents_filesystem.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("c5e109ed-d7e9-490b-b4df-6295a243c86e"),
		Url:         "https://github.com/lariv-in/lariv/plugins/documents_filesystem",
	}
)

// GetPlugin returns the lariv.documents_filesystem plugin definition, dependencies, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.documents_filesystem",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8f8f46dc-1ae7-4f6d-89be-3a6fb878476b"),
		Url:         "https://github.com/lariv-in/lariv/plugins/documents_filesystem",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:        "lariv.documents",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("ab608158-26ad-4680-9dbb-5bccc047e373"),
				Url:         "https://github.com/lariv-in/lariv/plugins/documents",
			},
			{
				Name:        "lariv.filesystem",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("9d9d86f2-a618-42a3-a86a-f21c0d409fcb"),
				Url:         "https://github.com/lariv-in/lariv/plugins/filesystem",
			},
			{
				Name:        "lariv.users",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("7edd2810-b778-4441-84b1-d25c3b25ea47"),
				Url:         "https://github.com/lariv-in/lariv/plugins/users",
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					documentslib.ProvidePhaseMeta,
					documentslib.RegisterPhaseMeta,
					filesystemlib.ProvideFilesystemPhaseMeta,
					filesystemlib.RegisterPhaseMeta,
					userslib.RegisterPhaseMeta,
				},
			},
		},
	}
}

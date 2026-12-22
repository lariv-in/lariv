package lib

import (
	"log"
	"net/http"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const (
	busNamespace = "lariv_updater"
	routeOwner   = "lariv_updater"
	nameUpdate   = "update"
)

var RegisterPhaseMeta = core.PhaseMeta{
	Name:        "lariv.lariv_updater.register",
	Version:     "v0.0.1",
	Fingerprint: uuid.MustParse("5c1e8a3b-7d42-4f0e-9a16-2b3d84c7e5f1"),
	Url:         "https://github.com/lariv-in/lariv/lariv_updater",
}

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.lariv_updater",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("e7a94d20-3b58-4c6f-8e1d-90f2a6b4c3d7"),
		Url:         "https://github.com/lariv-in/lariv/lariv_updater",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.config",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
				Url:         "https://github.com/lariv-in/lariv/plugins/config",
			},
			{
				Name:        "lariv.http_server",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
				Url:         "https://github.com/lariv-in/lariv/plugins/http_server",
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					configlib.ProvideConfigPhaseMeta,
					httpserverlib.ProvideRoutesPhaseMeta,
				},
			},
		},
	}
}

// RegisterPhase installs the config slot, mounts POST /update on the
// http_server plugin, and registers a serve-startup hook that starts all
// configured deployments after the server finishes setting up.
type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	app.SetItem(&Config{}, "config", busNamespace)
	_, err := httpserverlib.Mount(app, routeOwner, nameUpdate, http.MethodPost, "/update", func(a *core.App) (http.Handler, error) {
		cfg, ok := a.GetItem[*Config]("config", busNamespace)
		if !ok {
			log.Printf("lariv_updater: warning: config item missing from app bus when mounting handler")
		}
		deployments, err := validateConfig(cfg)
		if err != nil {
			log.Printf("lariv_updater: error: invalid config when mounting handler: %v", err)
			return nil, err
		}
		return updateHandler(deployments), nil
	})
	if err != nil {
		log.Printf("lariv_updater: error: mount route: %v", err)
		return err
	}
	httpserverlib.RegisterServeStartup(app, func(a *core.App) error {
		cfg, ok := a.GetItem[*Config]("config", busNamespace)
		if !ok {
			log.Printf("lariv_updater: warning: config item missing from app bus during startup")
		}
		deployments, err := validateConfig(cfg)
		if err != nil {
			log.Printf("lariv_updater: error: invalid config during startup: %v", err)
			return err
		}
		if err := startAllDeployments(deployments); err != nil {
			log.Printf("lariv_updater: error: start deployments: %v", err)
			return err
		}
		return nil
	})
	return nil
}

func (RegisterPhase) End(app *core.App) error { return nil }

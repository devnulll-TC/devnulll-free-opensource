// Package bootstrap assembles the headless backend into a single ready-to-use
// unit: it opens the SQLite store, loads/creates the at-rest encryption key,
// wires the encrypted token store, the live runtime manager and the service
// facade. It imports no UI/Wails code, so it stays headless-testable; the
// desktop layer (app.go) will call New and bind App.Service during the frontend
// step. Everything below the facade (engine/transport/runtime) is reached only
// through the service and runtime APIs.
package bootstrap

import (
	"devnulll/internal/database"
	"devnulll/internal/runtime"
	"devnulll/internal/secrets"
	"devnulll/internal/service"
)

// Config locates the on-disk state. Factory is optional: nil uses the real
// botapi poller; tests inject a network-free fake.
type Config struct {
	DBPath  string
	KeyPath string
	Factory runtime.Factory
	// NewRuntime, if set, injects a custom runtime implementation instead of the
	// default in-process runtime.Manager — an extension seam (the hosted edition
	// uses it to run bots in isolated containers). The desktop app leaves it nil
	// for local in-process runs. When set, Factory is ignored and App.Runtime is nil.
	NewRuntime func(store *database.Store, tokens *secrets.Store) service.Runtime
}

// App is the assembled backend. Service is the UI-facing facade; Store is
// exposed for shutdown. Runtime is the in-process manager, or nil when a custom
// runtime was injected via Config.NewRuntime.
type App struct {
	Service *service.Service
	Runtime *runtime.Manager
	Store   *database.Store
}

// New wires the whole backend together.
func New(cfg Config) (*App, error) {
	store, err := database.Open(cfg.DBPath)
	if err != nil {
		return nil, err
	}
	key, err := secrets.LoadOrCreateKey(cfg.KeyPath)
	if err != nil {
		store.Close()
		return nil, err
	}

	// One secrets.Store satisfies both service.TokenStore (Put/Delete) and
	// runtime.TokenGetter (Get), so tokens are encrypted at rest in one place.
	tokens := secrets.NewStore(store, key)

	svc := service.New(store)
	svc.SetTokens(tokens)

	app := &App{Service: svc, Store: store}
	if cfg.NewRuntime != nil {
		svc.SetRuntime(cfg.NewRuntime(store, tokens))
	} else {
		var opts []runtime.Option
		if cfg.Factory != nil {
			opts = append(opts, runtime.WithFactory(cfg.Factory))
		}
		mgr := runtime.New(store, tokens, opts...)
		svc.SetRuntime(mgr) // *runtime.Manager structurally satisfies service.Runtime
		app.Runtime = mgr
	}
	return app, nil
}

// Close releases the store. Running bots should be stopped via the service
// before shutdown.
func (a *App) Close() error { return a.Store.Close() }

package window

import (
	"context"

	"github.com/frostyard/lodge/lodge"
)

// Engine is the part of *lodge.Client that the window calls. The window
// holds no logic of its own (ADR-0006): each page shows what a call
// returned, and each button makes one call.
type Engine interface {
	Home() string
	Source() string
	HasSetup() (bool, error)
	Status(ctx context.Context) (*lodge.Status, error)
	CatalogTools(ctx context.Context) ([]lodge.CatalogTool, error)

	Setup(ctx context.Context, opts lodge.SetupOptions) (*lodge.Result, error)
	Apply(ctx context.Context) (*lodge.Result, error)
	Save(ctx context.Context) (*lodge.Result, error)
	Sync(ctx context.Context, opts lodge.SyncOptions) (*lodge.Result, error)
	Install(ctx context.Context, tool string, opts lodge.InstallOptions) (*lodge.Result, error)
	AddTool(ctx context.Context, name string, opts lodge.AddOptions) (*lodge.Result, error)
	Remove(ctx context.Context, tool string) (*lodge.Result, error)
}

var _ Engine = (*lodge.Client)(nil)

// snapshot is what the pages show: what the engine said about this
// computer the last time the window asked. The job that asked builds it;
// after that it belongs to the UI thread and nobody changes it.
type snapshot struct {
	// Loaded is false until the first answer is in.
	Loaded bool
	// HasSetup is false on a computer without a setup of Lodge's.
	HasSetup bool
	// Status is how this computer differs from the setup; nil without a
	// setup, and when Err is set.
	Status *lodge.Status
	// Catalog are the catalog's tools, each with whether the setup has
	// it; nil without a setup, and when Err is set.
	Catalog []lodge.CatalogTool
	// Err is why the engine gave no answer.
	Err error
}

// load asks the engine about this computer. It runs on a job's goroutine
// and changes nothing.
func load(ctx context.Context, eng Engine) snapshot {
	snap := snapshot{Loaded: true}
	has, err := eng.HasSetup()
	if err != nil {
		snap.Err = err
		return snap
	}
	snap.HasSetup = has
	if !has {
		return snap
	}
	st, err := eng.Status(ctx)
	if err != nil {
		snap.Err = err
		return snap
	}
	tools, err := eng.CatalogTools(ctx)
	if err != nil {
		snap.Err = err
		return snap
	}
	snap.Status, snap.Catalog = st, tools
	return snap
}

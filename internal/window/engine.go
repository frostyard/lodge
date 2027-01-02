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
	CheckChezmoi() error
	BrewPrefixUnwritable(ctx context.Context) bool
	StatusForReplace(ctx context.Context) (*lodge.Status, error)
	CatalogTools(ctx context.Context) ([]lodge.CatalogTool, error)
	Git(ctx context.Context) (*lodge.GitSettings, error)
	History(ctx context.Context, limit int) (*lodge.History, error)
	// Check starts two shells, so the window calls it only when the
	// person asks (ADR-0013).
	Check(ctx context.Context) (*lodge.ShellReport, error)

	BashAdditions(ctx context.Context) (*lodge.BashOffer, error)
	AddBashAdditions(ctx context.Context, offer *lodge.BashOffer) (*lodge.Result, error)

	Setup(ctx context.Context, opts lodge.SetupOptions) (*lodge.Result, error)
	Apply(ctx context.Context) (*lodge.Result, error)
	Save(ctx context.Context) (*lodge.Result, error)
	Sync(ctx context.Context, opts lodge.SyncOptions) (*lodge.Result, error)
	Install(ctx context.Context, tool string, opts lodge.InstallOptions) (*lodge.Result, error)
	AddTool(ctx context.Context, name string, opts lodge.AddOptions) (*lodge.Result, error)
	Remove(ctx context.Context, tool string) (*lodge.Result, error)
	SetGit(ctx context.Context, opts lodge.GitOptions) (*lodge.Result, error)
	SetKeepBashKeys(ctx context.Context, on bool) (*lodge.Result, error)
	AddFile(ctx context.Context, path string) (*lodge.Result, error)
	RemoveFile(ctx context.Context, path string) (*lodge.Result, error)
	UndoAt(ctx context.Context, commit string) (*lodge.Result, error)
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
	Bash     *lodge.BashOffer
	BashErr  error
	// Status is how this computer differs from the setup; nil without a
	// setup, and when Err is set.
	Status *lodge.Status
	// Catalog are the catalog's tools, each with whether the setup has
	// it; nil without a setup, and when Err is set.
	Catalog []lodge.CatalogTool
	// Git is what the setup says about Git; nil without a setup, and when
	// Err is set.
	Git *lodge.GitSettings
	// History are the setup's changes, the newest first; nil without a
	// setup, and when Err is set.
	History *lodge.History
	// Err is why the engine gave no answer.
	Err error
	// BrewPrefixUnwritable is checked when chezmoi is missing.
	BrewPrefixUnwritable bool
}

// historyPage is how many changes the window lists until the person asks
// for all of them.
const historyPage = 50

// load asks the engine about this computer, and for at most changes of
// the setup's changes: 0 asks for all. It runs on a job's goroutine and
// changes nothing.
func load(ctx context.Context, eng Engine, changes int) snapshot {
	snap := snapshot{Loaded: true}
	has, setupErr := eng.HasSetup()
	snap.HasSetup = has
	if err := eng.CheckChezmoi(); err != nil {
		snap.Err = err
		snap.BrewPrefixUnwritable = eng.BrewPrefixUnwritable(ctx)
		return snap
	}
	if setupErr != nil {
		snap.Err = setupErr
		return snap
	}
	if !has {
		return snap
	}
	snap.Bash, snap.BashErr = eng.BashAdditions(ctx)
	st, err := eng.StatusForReplace(ctx)
	if err != nil {
		snap.Err = err
		return snap
	}
	tools, err := eng.CatalogTools(ctx)
	if err != nil {
		snap.Err = err
		return snap
	}
	git, err := eng.Git(ctx)
	if err != nil {
		snap.Err = err
		return snap
	}
	hist, err := eng.History(ctx, changes)
	if err != nil {
		snap.Err = err
		return snap
	}
	snap.Status, snap.Catalog, snap.Git, snap.History = st, tools, git, hist
	return snap
}

package window

import (
	"context"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/frostyard/frostui"
	"github.com/frostyard/lodge/lodge"
)

// forms holds what a person typed and switched in the window's forms. The
// signals belong to the UI thread.
type forms struct {
	// starter and from are the choices of a computer without a setup: the
	// starter tools, and the address of a setup to bring.
	starter  *ui.Signal[bool]
	keepKeys *ui.Signal[bool]
	from     *ui.Signal[string]
	// syncTo is the address of the Git repo for a setup that syncs with
	// none yet.
	syncTo *ui.Signal[string]
	// toolFilter narrows the Tools page to the tools that hold its words.
	toolFilter *ui.Signal[string]
	// tool, toolWith and toolVersion are the form for a tool outside the
	// catalog: its name, who installs it (an index of installerChoices)
	// and the version that mise installs.
	tool, toolVersion *ui.Signal[string]
	toolWith          *ui.Signal[int]
	// others says whether the list of the computer's other tools is open.
	others *ui.Signal[bool]
	// gitName and gitEmail are the person's name and email address for
	// Git. They follow the setup until the person changes them
	// (Main.adopt).
	gitName, gitEmail *ui.Signal[string]
	// aliasList, defaultList and toolGitList say whether each list of Git
	// settings is open.
	aliasList, defaultList, toolGitList *ui.Signal[bool]
	// file is the path of a file to keep in the setup.
	file *ui.Signal[string]
}

func newForms() forms {
	return forms{
		starter: ui.NewSignal(true), keepKeys: ui.NewSignal(false), from: ui.NewSignal(""), syncTo: ui.NewSignal(""),
		toolFilter: ui.NewSignal(""), tool: ui.NewSignal(""), toolVersion: ui.NewSignal(""),
		toolWith: ui.NewSignal(0), others: ui.NewSignal(false),
		gitName: ui.NewSignal(""), gitEmail: ui.NewSignal(""),
		aliasList: ui.NewSignal(false), defaultList: ui.NewSignal(false), toolGitList: ui.NewSignal(false),
		file: ui.NewSignal(""),
	}
}

// address reads an address that a person typed: without the spaces around
// it, and with the home directory for a leading ~, because no shell reads
// what is typed into a window.
func address(home, typed string) string {
	typed = strings.TrimSpace(typed)
	if typed == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(typed, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return typed
}

// StartSetup starts a new setup on a computer without one.
//
// Neither this nor BringSetup asks the engine to replace files. A folder
// refusal is not a request to replace anything.
func (m *Main) StartSetup() {
	keep := m.forms.keepKeys.Peek()
	opts := lodge.SetupOptions{Starter: m.forms.starter.Peek(), KeepBashKeys: &keep}
	m.change("Start your setup", "setup",
		func(ctx context.Context) (*lodge.Result, error) { return m.eng.Setup(ctx, opts) },
		setupSaid("", tilde(m.eng.Home(), m.eng.Source())))
}

// BringSetup brings the setup at the address in the form to this
// computer.
func (m *Main) BringSetup() {
	from := address(m.eng.Home(), m.forms.from.Peek())
	if from == "" {
		return
	}
	opts := lodge.SetupOptions{From: from}
	m.change("Bring your setup to this computer", "setup",
		func(ctx context.Context) (*lodge.Result, error) { return m.eng.Setup(ctx, opts) },
		setupSaid(from, tilde(m.eng.Home(), m.eng.Source())))
}

// FirstSync sends the setup to the Git repo whose address is in the form.
func (m *Main) FirstSync() {
	to := address(m.eng.Home(), m.forms.syncTo.Peek())
	if to == "" {
		return
	}
	m.Sync(to)
}

// setupCards draws Home for a computer without a setup: start one, or
// bring yours.
func (m *Main) setupCards() {
	busy := m.jobs.Busy()
	frostui.Hero(frostui.HeroIcon{Logo: ui.MustParseSVG(logoSVG)}, "There is no setup here yet",
		"Lodge sets up your terminal, tools and Git, and keeps that setup the same on every machine.")
	ui.Row().Style(s.Gap(frostui.SpaceL), s.Align(s.Stretch), s.Wrap(true)).Children(func() {
		frostui.Card().Style(s.Grow(1), s.Basis(0), s.MinWidth(360)).Children(func() {
			frostui.CardHeader("Start a new setup", "For a first computer", nil)
			frostui.SwitchRow("Start with Lodge's starter tools",
				"A prompt, everyday tools, Git settings and places for your own Bash lines in ~/.config/lodge-user/bash/.",
				m.forms.starter)
			frostui.SwitchRow("Keep Bash keys", keepBashKeysNote, m.forms.keepKeys).Disabled(busy)
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				frostui.PrimaryButton("Start a setup").Disabled(busy).OnClick(m.StartSetup)
			})
		})
		frostui.Card().Style(s.Grow(1), s.Basis(0), s.MinWidth(360)).Children(func() {
			frostui.CardHeader("Bring your setup here", "From the Git repo that keeps it", nil)
			frostui.Muted("Only bring a setup you trust: Lodge can run code from it.").Style(s.Wrap(true))
			ui.TextInput(m.forms.from).Placeholder("git@github.com:you/dotfiles.git").OnSubmit(m.BringSetup).
				Label("The address of your setup's Git repo")
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				ui.Button("Bring it here").Disabled(func() bool { return busy || address("", m.forms.from.Get()) == "" }).OnClick(m.BringSetup)
			})
		})
	})
	frostui.Card().Children(func() {
		frostui.CardHeader("What Lodge changes",
			"When you start a new setup, Lodge stops without changing anything if ~/.bashrc or ~/.gitconfig is a link. It backs up existing files before changing them and adds its entries after any UTF-8 byte order mark. Lodge removes the line in ~/.bashrc that loads Snow's terminal tools. A tool switched on only in Snow Manager no longer gets set up when Bash starts. The backup still has the line.", nil)
	})
}

// firstSyncCard draws the form that gives a setup its Git repo.
func (m *Main) firstSyncCard() {
	busy := m.jobs.Busy()
	frostui.Card().Key("first-sync").Role(ui.RoleGroup).Label("Your setup is only on this computer").Children(func() {
		ui.Row().Style(s.Gap(frostui.SpaceM), s.Align(s.Start)).Children(func() {
			frostui.IconTile("send-to", frostui.Neutral, 32)
			ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(2)).Children(func() {
				frostui.Heading("Your setup is only on this computer")
				frostui.Muted("Give it an empty Git repo that you made for it, such as a new private repo on GitHub, and your other computers can get it. Anyone who can read that repo can read the files in your setup.").Style(s.Wrap(true))
			})
		})
		ui.Row().Style(s.Gap(frostui.SpaceS), s.Align(s.Center)).Children(func() {
			ui.TextInput(m.forms.syncTo).Placeholder("git@github.com:you/dotfiles.git").OnSubmit(m.as("first-sync", m.FirstSync)).
				Label("The address of the Git repo for your setup").Style(s.Grow(1))
			m.asks("first-sync", ui.Button("Send it there").Disabled(func() bool { return busy || address("", m.forms.syncTo.Get()) == "" }), m.FirstSync)
		})
	})
}

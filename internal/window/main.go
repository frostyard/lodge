// Package window draws Lodge's window with MyGo and frostui: the
// command-center shell around the pages of a setup. It is the second entry
// point of ADR-0006: every page shows what a call of the package lodge
// returned, and every button makes one call, as a job of the window's queue
// (ADR-0020).
package window

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/frostyard/frostui"
	"github.com/frostyard/lodge/lodge"
)

// The desktop identity: the Wayland app ID and the name of the .desktop
// file, and the name a person reads.
const (
	AppID       = "org.frostyard.Lodge"
	DisplayName = "Lodge"
)

//go:embed assets/lodge-symbolic.svg
var logoSVG []byte

// LogoSVG is Lodge's symbolic icon.
func LogoSVG() []byte { return logoSVG }

// jobSource is the source of the window's jobs in the queue and the
// console.
const jobSource = "lodge"

// refreshKey is the key of the job that asks the engine about this
// computer.
const refreshKey = "refresh"

// Options are what the app gives a window.
type Options struct {
	// DryRun says that the engine only checks and reports: the window
	// says so, and every change shows what it would do.
	DryRun bool
	// Version is the release of this program, for the About dialog.
	Version string
}

// Main is the window's state: the shell, the job queue, the console and
// what the engine last said. It belongs to the UI thread; a job's goroutine
// only calls the engine.
type Main struct {
	eng  Engine
	opts Options

	shell      frostui.Shell
	dialogs    frostui.Dialogs
	bashReview *lodge.BashOffer
	console    *frostui.Console
	jobs       *frostui.Jobs

	// snap is what the pages show. rev changes when it does: the pages
	// read it, with the jobs' Rev, to draw anew.
	snap snapshot
	rev  *ui.Signal[uint64]

	// outcome is how the last change ended, or nil.
	outcome *outcome
	// asking names the control whose handler runs now, and reveal the
	// control that asked for the change whose report just came: the page
	// shows that one whole (Main.where). revealing says that the page
	// drew that control and asked to show it: the frame that lays it out
	// ends the request.
	asking, reveal string
	revealing      bool
	// forms holds what the person typed and switched.
	forms forms
	// check is what the last check of the shell found, or nil: none was
	// asked for since the setup last changed.
	check *checked
	// changes is how many of the setup's changes the window asks for: 0
	// for all.
	changes int

	// toaster shows a toast in the window; toasts holds the ones that came
	// before the window drew, and the tests read them.
	toaster func(ui.Toast)
	toasts  []ui.Toast

	// Quit closes the app; the app sets it.
	Quit func()
}

// page is one page of the rail.
type page struct {
	nav  frostui.NavItem
	key  ui.Key
	view func(m *Main)
}

// homeID is the ID of Home, the first page.
const homeID = "home"

// pages are the rail's pages, in order, with the Alt+number that opens
// each.
var pages = []page{
	{nav: frostui.NavItem{ID: homeID, Title: "Home", Icon: "go-home", Shortcut: "Alt+1"}, key: ui.Key1, view: (*Main).homePage},
	{nav: frostui.NavItem{ID: "tools", Title: "Tools", Icon: "applications-utilities", Shortcut: "Alt+2"}, key: ui.Key2, view: (*Main).toolsPage},
	{nav: frostui.NavItem{ID: "shell", Title: "Shell and Git", Icon: "utilities-terminal", Shortcut: "Alt+3"}, key: ui.Key3, view: (*Main).shellPage},
	{nav: frostui.NavItem{ID: "files", Title: "Your files", Icon: "folder-documents", Shortcut: "Alt+4"}, key: ui.Key4, view: (*Main).filesPage},
	{nav: frostui.NavItem{ID: "history", Title: "History", Icon: "document-open-recent", Shortcut: "Alt+5"}, key: ui.Key5, view: (*Main).historyPage},
}

// NewMain returns the window's state for eng. post hands work to the UI
// thread: Window.Update in the program, a frostuitest.Loop in the tests.
// console may hold lines already, such as the ones the engine's install
// script writes.
func NewMain(eng Engine, console *frostui.Console, post func(func()), opts Options) *Main {
	console.SetNotify(frostui.NewWaker(post, 60*time.Millisecond).Wake)
	m := &Main{eng: eng, opts: opts, console: console, jobs: frostui.NewJobs(post, console), rev: ui.NewSignal[uint64](0), forms: newForms(), changes: historyPage}
	m.shell.Brand = frostui.Brand{Name: DisplayName, Tagline: "Your terminal setup", Logo: ui.MustParseSVG(logoSVG)}
	m.shell.Select(pages[0].nav.ID)
	m.shell.Dialogs = &m.dialogs
	m.shell.Console.Subtitle = "What " + DisplayName + " does, as it does it"
	m.jobs.OnIdle = func(batch []*frostui.Job) {
		for _, j := range batch {
			if j.State == frostui.JobFailed {
				m.shell.Console.SetOpen(true)
			}
		}
	}
	if opts.DryRun {
		console.Add(frostui.LevelDryRun, jobSource, "Dry run: "+DisplayName+" checks and reports, and changes nothing")
	}
	return m
}

// NewConsole returns the console of a window.
func NewConsole() *frostui.Console { return frostui.NewConsole(4000) }

// changed tells the pages that the snapshot changed.
func (m *Main) changed() { m.rev.Set(m.rev.Peek() + 1) }

// version is what the pages draw anew on: the snapshot and the jobs.
// Reading it tracks both.
func (m *Main) version() [2]uint64 { return [2]uint64{m.rev.Get(), m.jobs.Rev()} }

// Refresh asks the engine about this computer, as a job after the ones
// that wait. A second request while one waits does nothing.
func (m *Main) Refresh() {
	if j := m.jobs.Find(jobSource, refreshKey); j != nil && j.State == frostui.JobQueued {
		return
	}
	var snap snapshot
	changes := m.changes
	m.jobs.Enqueue(&frostui.Job{
		Title: "Looking at this computer", Source: jobSource, Key: refreshKey,
		Run: func(ctx context.Context, _ *frostui.Progress) error {
			snap = load(ctx, m.eng, changes)
			return snap.Err
		},
		Done: func(error) {
			m.adopt(snap)
			if m.outcome != nil && m.outcome.MissingChezmoi && !missingChezmoi(snap.Err) {
				m.outcome = nil
				m.reveal = ""
			}
			m.changed()
		},
	})
}

// adopt makes snap what the pages show. It runs on the UI thread.
//
// A field of a form that shows a value of the setup follows the setup,
// unless the person changed it: the window looks again whenever it gets
// the focus back, and that must not take away what someone is typing.
func (m *Main) adopt(snap snapshot) {
	was, now := gitOf(m.snap), gitOf(snap)
	if m.forms.gitName.Peek() == was.Name {
		m.forms.gitName.Set(now.Name)
	}
	if m.forms.gitEmail.Peek() == was.Email {
		m.forms.gitEmail.Set(now.Email)
	}
	if snap.Status != nil {
		m.check = m.check.forKeys(snap.Status.KeepBashKeys)
	}
	m.snap = snap
	if snap.Bash == nil {
		m.bashReview = nil
	}
}

// gitOf returns what a snapshot says about Git, or nothing.
func gitOf(snap snapshot) lodge.GitSettings {
	if snap.Git == nil {
		return lodge.GitSettings{}
	}
	return *snap.Git
}

// Busy reports whether a job runs or waits.
func (m *Main) Busy() bool { return m.jobs.Busy() }

// CanClose reports whether closing the window now is safe: false while a
// job that a cancel cannot stop runs, because the change would go on
// without a window to show how it ended.
func (m *Main) CanClose() bool {
	cur := m.jobs.Current()
	if cur == nil || !cur.Unstoppable {
		return true
	}
	// One ID: closing again replaces the toast instead of stacking it.
	m.toast(ui.Toast{ID: "close-refused", Type: "info",
		Title: DisplayName + " is still working (" + cur.Title + "). Close the window when it is done."})
	return false
}

// toast shows t in the window, or keeps it until the window draws.
func (m *Main) toast(t ui.Toast) {
	if m.toaster != nil {
		m.toaster(t)
		return
	}
	m.toasts = append(m.toasts, t)
}

// View is the window's content. It runs once: what changes reads signals
// in the functions the shell calls, and the pages draw anew on version.
func (m *Main) View() {
	for _, p := range pages {
		id := p.nav.ID
		ui.Shortcut(ui.Alt, p.key, func() { m.shell.Select(id) })
	}
	ui.Shortcut(ui.Cmd, ui.KeyR, m.Refresh)
	frostui.TopToasts("Close")
	c := ui.Current()
	m.toaster = func(t ui.Toast) { c.AddToast(t) }
	for _, t := range m.toasts {
		m.toaster(t)
	}
	m.toasts = nil
	frame := frostui.Frame{
		Nav:        func() []frostui.NavSection { return []frostui.NavSection{{Title: "Your setup", Items: m.nav()}} },
		Actions:    m.actions,
		Menu:       m.menu,
		RailFooter: func() { frostui.JobCard(m.jobs) },
		Content: func() {
			// The shell has one scroller for every page, and it keeps its
			// place when the page changes. top marks the scroller's upper
			// edge, above the shell's padding of the page, so that a page
			// opens at its top with that padding above it.
			top := ui.Box().Style(s.Position(s.Absolute), s.Top(-frostui.SpaceXL), s.Width(0), s.Height(0))
			// The frame that laid out the control that asked for a change
			// has scrolled to it. Until then every drawing of the page
			// asks again: a page draws more than once when a change ends,
			// and a drawing that is replaced takes its request with it.
			ui.AfterFrame(func() {
				if m.revealing {
					m.reveal, m.revealing = "", false
				}
			})
			first := true
			ui.DynamicOn(m.shell.Selected, func(id string) {
				if !first {
					top.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start, NearestContainer: true})
				}
				first = false
				ui.Dynamic(func() {
					m.version()
					// A control that is not on this page is not shown later,
					// on a page that the person opens then.
					m.revealing = false
					defer func() {
						if !m.revealing {
							m.reveal = ""
						}
					}()
					for _, p := range pages {
						if p.nav.ID == id {
							p.view(m)
							return
						}
					}
					pages[0].view(m)
				})
			})
		},
		Commands:    m.commands,
		Status:      m.status,
		StatusEnd:   m.statusEnd,
		ConsoleData: m.console,
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinHeight(0)).Children(func() { m.shell.View(frame) })
		// The report of a change has a strip of its own under the shell:
		// in the page it would be out of view on a page that is scrolled,
		// and would move what the person looks at.
		ui.Dynamic(func() {
			m.version()
			m.outcomeStrip()
		})
	})
}

func (m *Main) nav() []frostui.NavItem {
	m.version()
	items := make([]frostui.NavItem, len(pages))
	for i, p := range pages {
		items[i] = p.nav
	}
	if n := len(differences(m.snap.Status)); n > 0 {
		items[0].Badge, items[0].BadgeTone = fmt.Sprint(n), frostui.Warning
	}
	return items
}

func (m *Main) actions() {
	frostui.IconButton("view-refresh", "Look again (Ctrl R)").Disabled(m.jobs.Busy).OnClick(m.Refresh)
}

func (m *Main) menu(menu *ui.Menu) {
	menu.Item("Look again").Shortcut(ui.Cmd, ui.KeyR).OnClick(m.Refresh)
	menu.Item("Command palette").Shortcut(ui.Cmd, ui.KeyK).OnClick(func() { m.shell.Palette.Show() })
	menu.Item("Keyboard shortcuts").OnClick(m.showShortcuts)
	menu.Item("About " + DisplayName).OnClick(m.showAbout)
	if m.Quit != nil {
		menu.Separator()
		menu.Item("Quit").Shortcut(ui.Cmd, ui.KeyQ).OnClick(m.Quit)
	}
}

func (m *Main) commands() []frostui.Command {
	cmds := []frostui.Command{
		{ID: "refresh", Title: "Look at this computer again", Group: "Actions", Icon: "view-refresh", Keys: []string{"Ctrl", "R"},
			Hint: "refresh reload status", Disabled: m.jobs.Busy(), Reason: "Lodge is working", Run: m.Refresh},
	}
	for i, p := range pages {
		id := p.nav.ID
		cmds = append(cmds, frostui.Command{ID: "go-" + id, Title: "Go to " + p.nav.Title, Group: "Go to", Icon: p.nav.Icon,
			Keys: []string{"Alt", fmt.Sprint(i + 1)}, Run: func() { m.shell.Select(id) }})
	}
	return append(cmds,
		frostui.Command{ID: "keys", Title: "Keyboard shortcuts", Group: "Help", Icon: "input-keyboard", Run: m.showShortcuts},
		frostui.Command{ID: "about", Title: "About " + DisplayName, Group: "Help", Icon: "help-about", Run: m.showAbout},
	)
}

func (m *Main) showShortcuts() {
	entries := []frostui.ShortcutEntry{
		{Group: "General", Title: "Command palette", Keys: []string{"Ctrl", "K"}},
		{Group: "General", Title: "Console", Keys: []string{"Ctrl", "J"}},
		{Group: "General", Title: "Look again", Keys: []string{"Ctrl", "R"}},
	}
	for i, p := range pages {
		entries = append(entries, frostui.ShortcutEntry{Group: "Go to", Title: p.nav.Title, Keys: []string{"Alt", fmt.Sprint(i + 1)}})
	}
	m.shell.Info.Show("Keyboard shortcuts", frostui.ShortcutsBody(entries))
}

func (m *Main) showAbout() {
	m.shell.Info.Show("About "+DisplayName, frostui.AboutBody(frostui.About{
		Name: DisplayName, Version: m.opts.Version,
		Summary: "Sets up your terminal, tools and Git, and keeps them the same on every machine.",
		Logo:    AppID, Website: "https://github.com/frostyard/lodge", License: "MIT",
	}))
}

// status is the start of the status bar: the running job, or how this
// computer compares with the setup.
func (m *Main) status() []frostui.StatusItem {
	m.version()
	if cur := m.jobs.Current(); cur != nil {
		return []frostui.StatusItem{{Icon: "emblem-synchronizing", Text: cur.Title, Tone: frostui.Accent, Progress: -1}}
	}
	text, tone := m.summary()
	return []frostui.StatusItem{{Icon: "go-home", Text: text, Tone: tone, Progress: -1,
		OnClick: func() { m.shell.Select(pages[0].nav.ID) }}}
}

// statusEnd is the end of the status bar: the dry run, and where the
// setup is.
func (m *Main) statusEnd() []frostui.StatusItem {
	m.version()
	var items []frostui.StatusItem
	if m.opts.DryRun {
		items = append(items, frostui.StatusItem{Icon: "dialog-information", Text: "Dry run", Tone: frostui.Warning,
			Tooltip: DisplayName + " checks and reports, and changes nothing", Progress: -1})
	}
	if m.snap.HasSetup {
		items = append(items, frostui.StatusItem{Icon: "folder", Text: tilde(m.eng.Home(), m.eng.Source()),
			Tooltip: "Your setup repo", Progress: -1})
	}
	return items
}

// summary says in one line how this computer compares with the setup.
func (m *Main) summary() (string, frostui.Tone) {
	switch {
	case !m.snap.Loaded:
		return "Looking at this computer", frostui.Neutral
	case missingChezmoi(m.snap.Err):
		return "chezmoi is missing", frostui.Danger
	case m.snap.Err != nil:
		return "Lodge could not read your setup", frostui.Danger
	case !m.snap.HasSetup:
		return "No setup here yet", frostui.Neutral
	}
	if n := len(differences(m.snap.Status)); n > 0 {
		return count(n, "thing") + " to look at", frostui.Warning
	}
	return "This computer matches your setup", frostui.Success
}

// Refocused looks at this computer again when the window gets the focus
// back and nothing runs: the command in a terminal, or an editor, may have
// changed the setup meanwhile.
func (m *Main) Refocused() {
	if m.snap.Loaded && !m.jobs.Busy() {
		m.Refresh()
	}
}

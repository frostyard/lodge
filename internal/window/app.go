package window

import (
	"fmt"
	"log"
	"os"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/frostyard/frostui"
	"github.com/frostyard/lodge/lodge"
)

// Run opens Lodge's window and runs the application until the window
// closes. It works on the home directory of the person who started it.
func Run(opts Options) error {
	if err := frostui.SetAppID(AppID, DisplayName); err != nil {
		log.Printf("lodge-window: cannot set the app ID: %v", err)
	}
	mygo.App.SetName(AppID)
	// A dry run changes nothing, so it may run beside a live window; it
	// neither takes MyGo's lock nor hands its launch to the live one.
	if !opts.DryRun && !mygo.App.RequestSingleInstanceLock() {
		log.Printf("lodge-window: %s already runs; it was asked to show its window", DisplayName)
		return nil
	}
	frostui.SetIcons(frostui.NewIcons(map[string][]byte{AppID + "-symbolic": logoSVG}))

	console := NewConsole()
	eng, err := NewEngine(opts, console)
	if err != nil {
		return err
	}
	var win *mygo.Window
	if !opts.DryRun {
		mygo.App.OnSecondInstance(func([]string, string) {
			if win != nil {
				win.Show()
				win.Focus()
			}
		})
	}
	mygo.App.WhenReady(func() {
		p := &poster{}
		m := NewMain(eng, console, p.post, opts)
		m.Quit = mygo.App.Quit
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: DisplayName, Width: 1200, Height: 800, MinWidth: 960, MinHeight: 600,
			TitleBarStyle: mygo.TitleBarHidden,
			Content:       ui.View(m.View),
		})
		p.attach(win)
		// MyGo fires OnClose for the close button, Window.Close and every
		// window App.Quit closes, so this one guard covers them all.
		win.OnClose(func(e *mygo.CloseEvent) {
			if !m.CanClose() {
				e.PreventDefault()
			}
		})
		// Another program may have changed the setup: the command in a
		// terminal, or an editor.
		win.OnFocus(m.Refocused)
		m.Refresh()
	})
	return mygo.App.Run()
}

// NewEngine returns the engine for the home directory of the person who
// runs the window. The programs it runs get the window's environment with
// Homebrew's folders on PATH (Environment), and the install script's
// output goes to console as it runs.
func NewEngine(opts Options, console *frostui.Console) (*lodge.Client, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find the home directory: %w", err)
	}
	return lodge.New(lodge.Options{
		Home:   home,
		Env:    Environment(os.Environ(), home, exists),
		Output: console.Writer(frostui.LevelOutput, "install"),
		DryRun: opts.DryRun,
	})
}

// poster hands functions to the window's UI thread. It is safe from any
// goroutine, and keeps what is posted before the window exists until
// attach, so an early result is never lost.
type poster struct {
	mu      sync.Mutex
	win     updater
	pending []func()
}

// updater is the part of *mygo.Window a poster uses.
type updater interface{ Update(fn func()) }

func (p *poster) post(fn func()) {
	p.mu.Lock()
	if p.win == nil {
		p.pending = append(p.pending, fn)
		p.mu.Unlock()
		return
	}
	w := p.win
	p.mu.Unlock()
	w.Update(fn)
}

func (p *poster) attach(w updater) {
	p.mu.Lock()
	p.win = w
	pending := p.pending
	p.pending = nil
	p.mu.Unlock()
	for _, fn := range pending {
		w.Update(fn)
	}
}

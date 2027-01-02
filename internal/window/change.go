package window

import (
	"context"
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/frostyard/frostui"
	"github.com/frostyard/lodge/lodge"
)

// outcome is how the last change ended. It stays until the person closes
// it or asks for the next change, unless a look finds a missing chezmoi.
type outcome struct {
	// Title is what was asked, as the button says it.
	Title string
	// Failed is true when the call returned an error.
	Failed bool
	// MissingChezmoi lets a look dismiss this report once chezmoi is found.
	MissingChezmoi bool
	// Headline says in one line what happened; Lines say the rest, and
	// Advice what a person can do after a failure.
	Headline string
	Lines    []string
	Advice   string
}

// change asks for one call that changes the setup, as a job after the ones
// that wait. call runs on the job's goroutine; said writes the headline of
// a result on the UI thread. A second request for the same key while one
// waits or runs does nothing.
//
// The job is Unstoppable: nothing shows that a chezmoi apply or an install
// script that is killed half way leaves a home that the next call
// understands (ADR-0020). It asks the engine about this computer again
// before it ends, whether the call failed or not: a call that failed may
// have saved its change in the setup repo.
func (m *Main) change(title, key string, call func(ctx context.Context) (*lodge.Result, error), said func(*lodge.Result) string) {
	if m.jobs.Pending(jobSource, key) {
		return
	}
	m.outcome = nil
	m.reveal = ""
	m.changed()
	origin := m.asking
	var res *lodge.Result
	var callErr error
	var snap snapshot
	changes := m.changes
	m.jobs.Enqueue(&frostui.Job{
		Title: title, Source: jobSource, Key: key, Unstoppable: true,
		Run: func(ctx context.Context, _ *frostui.Progress) error {
			res, callErr = call(ctx)
			snap = load(ctx, m.eng, changes)
			if errors.Is(callErr, lodge.ErrNoChange) {
				// Nothing to change is not a failure: the setup already is
				// as the person asked.
				return nil
			}
			return callErr
		},
		Done: func(error) {
			m.adopt(snap)
			// What a check found is about the setup before this change.
			m.check = nil
			m.outcome = m.outcomeOf(title, res, callErr, said)
			m.reveal = origin
			m.changed()
		},
	})
}

// as returns fn as what the control named id does: a change that fn asks
// for knows which control asked for it. A field of a form names the
// button of its form.
func (m *Main) as(id string, fn func()) func() {
	return func() {
		m.asking = id
		defer func() { m.asking = "" }()
		fn()
	}
}

// where makes el the control named id, a name that no other control of the
// page has. The strip of a report takes its room from the lower edge of
// the page, where the control that asked for the change may be: when the
// report comes, the page scrolls as little as shows that control whole,
// and not at all when it shows already.
func (m *Main) where(id string, el ui.Element) ui.Element {
	if m.reveal == id && id != "" {
		m.revealing = true
		// el is new, so this scrolls once the next frame has laid out the
		// page with the strip under it.
		el.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
	}
	return el
}

// asks makes el the control named id, and fn what a click of it does.
func (m *Main) asks(id string, el ui.Element, fn func()) ui.Element {
	return m.where(id, el).OnClick(m.as(id, fn))
}

// outcomeOf writes how a change ended.
func (m *Main) outcomeOf(title string, res *lodge.Result, err error, said func(*lodge.Result) string) *outcome {
	o := &outcome{Title: title}
	switch {
	case errors.Is(err, lodge.ErrNoChange):
		// The engine says what already is as the person asked.
		o.Headline = sentence(err.Error())
		if res != nil && res.MiseMissing {
			o.Lines = []string{"mise is not installed. " + lodge.MiseInstallAdvice}
		}
	case err != nil:
		o.Failed = true
		o.MissingChezmoi = missingChezmoi(err)
		o.Headline, o.Advice = m.explain(err, res)
		if res != nil {
			o.Lines = resultLines(m.eng.Home(), res)
		}
	case res == nil:
		o.Headline = "Done."
	default:
		o.Headline = said(res)
		o.Lines = resultLines(m.eng.Home(), res)
		if res.DryRun {
			o.Headline = "Dry run: nothing was changed. " + o.Headline
		}
	}
	return o
}

// outcomeMaxHeight is the most of the window that the report of a change
// takes: a third of the least height of the window. A longer report
// scrolls in its strip.
const outcomeMaxHeight = 200

// outcomeStrip draws how the last change ended, in a strip under the
// shell. The strip is outside the page's scroller, so the report shows
// wherever the person scrolled the page, and the page stays where it is
// when the report comes and when it goes: the page area only gets shorter
// at its lower edge.
func (m *Main) outcomeStrip() {
	o := m.outcome
	if o == nil {
		return
	}
	tone, icon := frostui.Success, "object-select"
	if o.Failed {
		tone, icon = frostui.Danger, "dialog-error"
	}
	ui.Box().Style(s.Height(1), s.Background(s.Palette.Border))
	ui.ScrollView().Style(s.MaxHeight(outcomeMaxHeight), s.Padding(frostui.SpaceM, frostui.SpaceXL), s.Align(s.Stretch),
		s.Background(s.Palette.Background)).Children(func() {
		frostui.Card().Key("outcome").Style(s.NoShrink(true)).Role(ui.RoleAlert).Label(o.Title).Children(func() {
			ui.Row().Style(s.Gap(frostui.SpaceM), s.Align(s.Start)).Children(func() {
				frostui.IconTile(icon, tone, 32)
				ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(frostui.SpaceXS)).Children(func() {
					frostui.Caption(o.Title)
					frostui.Heading(o.Headline).Style(s.Wrap(true)).Selectable()
					for _, line := range o.Lines {
						frostui.Body(line).Style(s.Wrap(true)).Selectable()
					}
					if o.Advice != "" {
						frostui.Muted(o.Advice).Style(s.Wrap(true))
					}
				})
				frostui.QuietIconButton("window-close", "Close this message").OnClick(func() {
					m.outcome = nil
					m.changed()
				})
			})
		})
	})
}

// Apply brings this computer in line with the setup.
func (m *Main) Apply() {
	m.change("Bring this computer in line", "apply",
		func(ctx context.Context) (*lodge.Result, error) { return m.eng.Apply(ctx) }, applySaid)
}

// Save records the edits to the person's own files.
func (m *Main) Save() {
	m.change("Save your edits", "save",
		func(ctx context.Context) (*lodge.Result, error) { return m.eng.Save(ctx) }, saveSaid)
}

// Sync brings the changes of the setup's Git repo here and sends this
// computer's. to names that repo for a setup that syncs with none yet.
func (m *Main) Sync(to string) {
	m.change("Sync with your other computers", "sync",
		func(ctx context.Context) (*lodge.Result, error) { return m.eng.Sync(ctx, lodge.SyncOptions{To: to}) }, syncSaid)
}

// Replace applies the setup and writes over the files that are in its
// way, after the engine kept a copy of each. It asks first.
func (m *Main) Replace() {
	st := m.snap.Status
	if st == nil || st.Replacement == nil {
		return
	}
	replacement := st.Replacement
	var details []frostui.KeyValue
	for _, group := range []struct {
		what  string
		files []string
	}{{"Gone", st.Missing}, {"Changed by hand", st.Edited}, {"In the way", st.Existing}} {
		for _, rel := range group.files {
			details = append(details, frostui.KeyValue{Key: group.what, Value: inHome(rel), Mono: true})
		}
	}
	m.dialogs.Ask(frostui.Confirm{
		Title:   "Write the files of your setup again?",
		Body:    "Lodge writes its version of each file below. It keeps a copy of a file before it writes over it.",
		Note:    "A file of yours with edits that are not saved stays as it is.",
		Details: details,
		Action:  "Write them again",
		OnConfirm: func() {
			m.change("Write the files of your setup again", "apply",
				func(ctx context.Context) (*lodge.Result, error) {
					return m.eng.Setup(ctx, lodge.SetupOptions{ReplaceExisting: true, Replacement: replacement})
				}, applySaid)
		},
	})
}

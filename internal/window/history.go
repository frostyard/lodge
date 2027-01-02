package window

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/frostyard/frostui"
	"github.com/frostyard/lodge/lodge"
)

// undo asks the engine to reverse the change shown as newest.
func (m *Main) undo(commit string) {
	m.change("Undo the newest change", "undo",
		func(ctx context.Context) (*lodge.Result, error) { return m.eng.UndoAt(ctx, commit) }, undoSaid)
}

// ShowAllChanges asks the engine for every change of the setup.
func (m *Main) ShowAllChanges() {
	m.changes = 0
	m.Refresh()
}

// undoSaid says what an undo did.
func undoSaid(res *lodge.Result) string {
	if res.DryRun {
		return "Would reverse the newest change."
	}
	return "Reversed the newest change. A tool that is installed stays installed, and a file of yours stays as it is."
}

// historyPage draws History: each change of the setup, the newest first,
// with an undo button if the engine reverses the newest.
func (m *Main) historyPage() {
	hist := m.snap.History
	subtitle := "The changes of your setup, the newest first"
	busy := m.jobs.Busy()
	frostui.PageHeader("History", subtitle, func() {
		if hist != nil && hist.CannotUndo == "" && len(hist.Changes) > 0 {
			commit := hist.Changes[0].Commit
			frostui.LabeledButton("edit-undo", "Undo the newest change", false).Disabled(busy).OnClick(func() { m.undo(commit) })
		}
	})
	if !m.ready("A setup has a history.") || hist == nil {
		return
	}
	unsent := map[string]bool{}
	for _, ch := range m.snap.Status.Unsent {
		unsent[ch.Commit] = true
	}
	frostui.Card().Key("changes").Children(func() {
		for i, ch := range hist.Changes {
			if i > 0 {
				frostui.RowDivider()
			}
			ui.Row().Key(ch.Commit).Style(s.Gap(frostui.SpaceM), s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Gap(frostui.SpaceS), s.Align(s.Center)).Children(func() {
						frostui.Strong(ch.Subject).Style(s.Wrap(true))
						if i == 0 {
							frostui.Pill("Newest", frostui.Accent)
						}
						if unsent[ch.Commit] {
							frostui.Pill("Not sent", frostui.Warning)
						}
						if !ch.ByLodge {
							frostui.Pill("Not made by Lodge", frostui.Neutral)
						}
					})
					frostui.Caption(ch.When.Format("2 January 2006, 15:04") + " · " + short(ch.Commit))
					if i == 0 && hist.CannotUndo != "" {
						frostui.Muted("Lodge does not undo this: " + stop(hist.CannotUndo)).Style(s.Wrap(true))
					}
				})
			})
		}
	})
	if hist.More {
		ui.Row().Style(s.Justify(s.Center)).Children(func() {
			ui.Button("Show the older changes").Disabled(busy).OnClick(m.ShowAllChanges)
		})
	}
	frostui.Caption("An undo is a change too: undo it, and the change is back. It does not uninstall a tool, and it leaves your own files as they are.").Style(s.Wrap(true))
}

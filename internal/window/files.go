package window

import (
	"context"
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/frostyard/frostui"
	"github.com/frostyard/lodge/lodge"
)

// KeepFile keeps the file that the form names in the setup.
func (m *Main) KeepFile() {
	path := address(m.eng.Home(), m.forms.file.Peek())
	if path == "" {
		return
	}
	m.change("Keep "+tilde(m.eng.Home(), path)+" in your setup", "file:"+path,
		func(ctx context.Context) (*lodge.Result, error) { return m.eng.AddFile(ctx, path) }, keepFileSaid)
}

// ForgetFile takes a file of the person's out of the setup. The file
// stays on this computer.
func (m *Main) ForgetFile(rel string) {
	m.change("Take "+inHome(rel)+" out of your setup", "file:"+rel,
		func(ctx context.Context) (*lodge.Result, error) { return m.eng.RemoveFile(ctx, rel) }, forgetFileSaid)
}

// fileState says how a file of the person's stands on this computer, and
// in which tone: "" and Neutral for a file that is as the setup has it.
func fileState(st *lodge.Status, rel string) (string, frostui.Tone) {
	switch {
	case slices.Contains(st.Missing, rel):
		return "Gone from this computer. Home brings it back.", frostui.Warning
	case slices.Contains(st.NotLoaded, rel):
		return "Does not load Lodge's part any more. Home shows the lines it needs.", frostui.Warning
	case slices.Contains(st.Unsaved, rel):
		return "Has edits that are not saved.", frostui.Accent
	}
	return "", frostui.Neutral
}

// filesPage draws Your files: the files of the person's that the setup
// keeps, each with how it stands, and a form that keeps another.
func (m *Main) filesPage() {
	st := m.snap.Status
	subtitle := "The files of yours that your setup keeps"
	if st != nil {
		subtitle = count(len(st.Files), "file") + " of yours in your setup"
		if n := len(st.Unsaved); n > 0 {
			subtitle += fmt.Sprintf(", %d with edits that are not saved", n)
		}
	}
	busy := m.jobs.Busy()
	frostui.PageHeader("Your files", subtitle, func() {
		if st != nil && len(st.Unsaved) > 0 {
			frostui.PrimaryButton("Save your edits").Disabled(busy).OnClick(m.Save)
		}
	})
	if !m.ready("Lodge keeps your files in a setup.") {
		return
	}
	frostui.Card().Key("files").Children(func() {
		frostui.CardHeader("In your setup", "Your other computers get these files, and the edits you save", nil)
		for _, rel := range st.Files {
			frostui.RowDivider()
			ui.Row().Key(rel).Style(s.Gap(frostui.SpaceM), s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(2)).Children(func() {
					frostui.Mono(inHome(rel)).Selectable()
					if state, tone := fileState(st, rel); state != "" {
						frostui.Toned(state, tone).Style(s.Wrap(true))
					}
					if lodge.Entry(rel) != "" {
						frostui.Caption("Loads Lodge's part, so it stays in your setup. Everything else in it is yours.").Style(s.Wrap(true))
					}
				})
				if lodge.Entry(rel) == "" {
					m.asks("forget:"+rel, ui.Button("Take out").Label("Take "+inHome(rel)+" out of your setup").Disabled(busy), func() { m.ForgetFile(rel) })
				}
			})
		}
	})
	frostui.Card().Key("keep").Children(func() {
		frostui.CardHeader("Keep another file", "A settings file in your home folder, such as ~/.config/htop/htoprc", nil)
		ui.Row().Style(s.Gap(frostui.SpaceS), s.Align(s.Center)).Children(func() {
			ui.TextInput(m.forms.file).Placeholder("~/.config/htop/htoprc").OnSubmit(m.as("keep-file", m.KeepFile)).
				Label("The file to keep").Style(s.Grow(1))
			m.asks("keep-file", frostui.PrimaryButton("Keep it").Label("Keep the file in your setup").Disabled(func() bool {
				return busy || address("", m.forms.file.Get()) == ""
			}), m.KeepFile)
		})
		frostui.Caption("Lodge keeps a file of up to 1 MiB. It keeps no file that usually holds a secret, and none in which it finds one: anyone who can read your setup's Git repo can read the files in it.").Style(s.Wrap(true))
	})
}

// keepFileSaid says what keeping a file did.
func keepFileSaid(res *lodge.Result) string {
	f := res.File
	if f == nil {
		return "Kept the file in your setup."
	}
	if res.DryRun {
		return fmt.Sprintf("Would keep %s in your setup.", inHome(f.Path))
	}
	said := fmt.Sprintf("%s is in your setup. After you edit it, save your edits to keep them in your setup.", inHome(f.Path))
	if f.After != f.Before {
		said += fmt.Sprintf(" Its permissions changed from %04o to %04o: chezmoi sets them from your umask.", f.Before, f.After)
	}
	return said
}

// forgetFileSaid says what taking a file out of the setup did.
func forgetFileSaid(res *lodge.Result) string {
	f := res.File
	if f == nil {
		return "Took the file out of your setup."
	}
	if res.DryRun {
		return fmt.Sprintf("Would take %s out of your setup. The file would stay on this computer.", inHome(f.Path))
	}
	return fmt.Sprintf("Took %s out of your setup. The file stays on this computer.", inHome(f.Path))
}

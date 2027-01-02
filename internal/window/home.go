package window

import (
	"errors"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/frostyard/frostui"
	"github.com/frostyard/lodge/lodge"
)

// difference is one way this computer differs from the setup, or one thing
// on this computer that the setup does not have: a list of Status with the
// words a person reads about it.
type difference struct {
	// ID names the list of Status that it shows.
	ID string
	// Icon is a freedesktop icon name.
	Icon string
	// Title says what is different, and Note what brings it in line.
	Title, Note string
	// Items are the files, tools or changes.
	Items []item
	// Action labels the button that brings it in line, and Run is what the
	// button does. A difference that only the person can deal with has
	// none.
	Action string
	Run    func(m *Main)
}

// item is one line of a difference.
type item struct {
	// Text names the file, the tool or the change.
	Text string
	// Code is what belongs in a file, in monospace under the text.
	Code string
}

func items(texts []string) []item {
	out := make([]item, len(texts))
	for i, t := range texts {
		out[i] = item{Text: t}
	}
	return out
}

func paths(rels []string) []item {
	out := make([]item, len(rels))
	for i, rel := range rels {
		out[i] = item{Text: inHome(rel)}
	}
	return out
}

// applyLabel is the button that brings this computer in line.
const applyLabel = "Bring in line"

// differences lists how this computer differs from the setup, in the order
// a person deals with them: the lists of Status that count for Clean. It
// is empty for a computer that matches, and for no status.
func differences(st *lodge.Status) []difference {
	if st == nil {
		return nil
	}
	var out []difference
	add := func(d difference) {
		if len(d.Items) > 0 {
			out = append(out, d)
		}
	}
	add(difference{ID: "unsaved", Icon: "document-edit", Items: paths(st.Unsaved),
		Title:  "You edited these files, and the edits are not saved",
		Note:   "Save keeps them in your setup, so your other computers get them.",
		Action: "Save your edits", Run: (*Main).Save})
	add(difference{ID: "missing", Icon: "edit-delete", Items: paths(st.Missing),
		Title:  "These files of yours are gone from this computer",
		Note:   "Lodge can bring them back from your setup.",
		Action: "Bring them back", Run: (*Main).Replace})
	add(difference{ID: "edited", Icon: "dialog-warning", Items: paths(st.Edited),
		Title:  "These files are Lodge's, and someone changed them by hand",
		Note:   "Lodge can write its version back, and it keeps a copy of yours first.",
		Action: "Write Lodge's version", Run: (*Main).Replace})
	add(difference{ID: "existing", Icon: "dialog-warning", Items: paths(st.Existing),
		Title:  "These files are in the way. Lodge did not write them",
		Note:   "Lodge can write over them, and it keeps a copy of each first.",
		Action: "Write over them", Run: (*Main).Replace})
	var pending []item
	for _, entry := range st.Pending {
		if entry == lodge.InstallScript {
			pending = append(pending, item{Text: "the install script, which calls Homebrew and mise"})
			continue
		}
		pending = append(pending, item{Text: inHome(entry)})
	}
	add(difference{ID: "pending", Icon: "folder-download", Items: pending,
		Title:  "Your setup has changes that this computer does not have yet",
		Note:   "Lodge writes the files and runs the install script.",
		Action: applyLabel, Run: (*Main).Apply})
	retry := fmt.Sprintf("Lodge runs the install script again, which installs %s.", itOrThem(len(st.NotInstalled)))
	if st.MiseMissing {
		retry = "mise is not installed. " + lodge.MiseInstallAdvice + " Then use Bring in line to try again."
	}
	add(difference{ID: "not-installed", Icon: "system-software-install", Items: items(withInstaller(st.NotInstalled)),
		Title:  "These tools of your setup are not installed on this computer",
		Note:   retry,
		Action: applyLabel, Run: (*Main).Apply})
	var notLoaded []item
	for _, rel := range st.NotLoaded {
		notLoaded = append(notLoaded, item{Text: inHome(rel) + " entry:", Code: strings.TrimRight(lodge.Entry(rel), "\n")})
	}
	add(difference{ID: "not-loaded", Icon: "dialog-warning", Items: notLoaded,
		Title: "These Lodge startup entries are inactive",
		Note:  "To turn them on, put the entries back, then save your edits."})
	add(difference{ID: "uncommitted", Icon: "dialog-warning", Items: items(st.Uncommitted),
		Title: "Your setup repo has changes that are not committed",
		Note:  "Commit or revert tracked changes in your setup repo, or move untracked files out of it."})
	add(difference{ID: "outdated", Icon: "view-refresh", Items: items(st.Outdated),
		Title:  "These paths in your setup repo differ from what Lodge generates",
		Note:   "Bring in line checks these paths before writing Lodge's files again.",
		Action: applyLabel, Run: (*Main).Apply})
	return out
}

// extras lists what Status reports that is not a difference from the
// setup: a computer may have tools of its own, and Sync sends the changes
// that are not sent.
func extras(st *lodge.Status) []difference {
	if st == nil {
		return nil
	}
	var out []difference
	add := func(d difference) {
		if len(d.Items) > 0 {
			out = append(out, d)
		}
	}
	var unsent []item
	for _, ch := range st.Unsent {
		unsent = append(unsent, item{Text: ch.Subject})
	}
	add(difference{ID: "unsent", Icon: "send-to", Items: unsent,
		Title:  fmt.Sprintf("These changes are not at %s yet", st.Remote),
		Note:   "Sync sends them, and brings what your other computers changed.",
		Action: "Sync", Run: func(m *Main) { m.Sync("") }})
	installers := map[string]string{}
	for _, t := range st.Tools {
		installers[t.Name] = t.Installer
	}
	var copies []item
	for _, c := range st.Copies {
		copies = append(copies, item{Text: fmt.Sprintf("%s, which your setup takes from %s: %s %s",
			c.Tool, installerName(installers[c.Tool]), copyLine(c, installers[c.Tool]), copyAdvice(c))})
	}
	add(difference{ID: "copies", Icon: "edit-copy", Items: copies,
		Title: "These tools of your setup have a second copy on this computer"})
	var keepable, others []item
	for _, t := range st.NotInSetup {
		switch {
		case !t.Keepable:
			others = append(others, item{Text: fmt.Sprintf("%s (%s)", t.Name, installerName(t.Installer))})
		case t.Version != "" && t.Version != "latest":
			keepable = append(keepable, item{Text: fmt.Sprintf("%s %s (%s)", t.Name, t.Version, installerName(t.Installer))})
		default:
			keepable = append(keepable, item{Text: fmt.Sprintf("%s (%s)", t.Name, installerName(t.Installer))})
		}
	}
	add(difference{ID: "not-in-setup", Icon: "list-add", Items: keepable,
		Title: "Tools outside your setup",
		Note:  "You can keep these from the Tools page. Lodge may install a tool when you keep it."})
	add(difference{ID: "not-taken", Icon: "dialog-information", Items: others,
		Title: "Lodge does not take these yet, so they stay outside your setup",
		Note:  "Lodge does not keep tools by names written with a Homebrew tap or a mise backend."})
	return out
}

// withInstaller names each tool with its installer.
func withInstaller(tools []lodge.SetupTool) []string {
	out := make([]string, len(tools))
	for i, t := range tools {
		out[i] = fmt.Sprintf("%s (%s)", t.Name, installerName(t.Installer))
		if t.Version != "" {
			out[i] = fmt.Sprintf("%s %s (%s)", t.Name, t.Version, installerName(t.Installer))
		}
	}
	return out
}

// copyLine says who holds the second copy of a tool that the setup takes
// from installer.
func copyLine(c lodge.SecondCopy, installer string) string {
	switch {
	case c.Installer == lodge.Brew:
		return fmt.Sprintf("Homebrew installed %s too.", c.Name)
	case installer == lodge.Mise && c.Version != "":
		return fmt.Sprintf("mise's own config asks for %s %s too, and mise follows that file first.", c.Name, c.Version)
	case installer == lodge.Mise:
		return fmt.Sprintf("mise's own config asks for %s too, and mise follows that file first.", c.Name)
	}
	return fmt.Sprintf("mise's own config asks for %s too.", c.Name)
}

// copyAdvice says how a person leaves the tool to the setup.
func copyAdvice(c lodge.SecondCopy) string {
	if c.Installer == lodge.Brew {
		return fmt.Sprintf("`brew uninstall %s` removes that copy.", c.Name)
	}
	return fmt.Sprintf("Delete its line in ~/%s to leave it to your setup.", lodge.MiseConfig)
}

// homePage draws Home: how this computer compares with the setup.
func (m *Main) homePage() {
	summary, _ := m.summary()
	frostui.PageHeader("Home", summary, func() {
		busy := m.jobs.Busy()
		if st := m.snap.Status; st != nil && st.Remote != "" {
			frostui.LabeledButton("emblem-synchronizing", "Sync", false).Disabled(busy).OnClick(func() { m.Sync("") })
		}
		frostui.LabeledButton("view-refresh", "Look again", false).Disabled(busy).OnClick(m.Refresh)
	})
	switch {
	case !m.snap.Loaded:
		frostui.Card().Children(func() { frostui.Loading("Looking at this computer") })
		return
	case m.snap.Err != nil:
		m.readProblem(m.snap.Err)
		return
	case !m.snap.HasSetup:
		m.setupCards()
		return
	}
	m.bashAdditionsCard()
	st := m.snap.Status
	diffs := differences(st)
	frostui.Figures([]frostui.Figure{
		{Label: "Tools", Value: fmt.Sprint(len(st.Tools)), Note: "in your setup"},
		{Label: "Your files", Value: fmt.Sprint(len(st.Files)), Note: "kept in your setup"},
		{Label: "To look at", Value: fmt.Sprint(len(diffs)), Note: lookNote(len(diffs)), Tone: lookTone(len(diffs))},
		{Label: "Not sent", Value: fmt.Sprint(len(st.Unsent)), Note: sentNote(st)},
	})
	if len(diffs) == 0 {
		frostui.Banner(frostui.Success, "object-select", "This computer matches your setup.", "", nil, nil)
	}
	for _, d := range diffs {
		m.differenceCard(d)
	}
	more := extras(st)
	if len(more) > 0 || st.Remote == "" {
		frostui.SectionHeader(frostui.SectionHead{Title: "Also on this computer", Note: "None of these is a difference from your setup", Quiet: true})
	}
	if st.Remote == "" {
		m.firstSyncCard()
	}
	for _, d := range more {
		m.differenceCard(d)
	}
}

func lookNote(n int) string {
	if n == 0 {
		return "this computer matches"
	}
	return "see below"
}

func lookTone(n int) frostui.Tone {
	if n == 0 {
		return frostui.Success
	}
	return frostui.Warning
}

func sentNote(st *lodge.Status) string {
	if st.Remote == "" {
		return "only on this computer"
	}
	return "to " + st.Remote
}

// differenceCard draws one difference: what it is, what brings it in
// line, and its items.
func (m *Main) differenceCard(d difference) {
	frostui.Card().Key(d.ID).Role(ui.RoleGroup).Label(d.Title).Children(func() {
		ui.Row().Style(s.Gap(frostui.SpaceM), s.Align(s.Start)).Children(func() {
			frostui.IconTile(d.Icon, frostui.Neutral, 32)
			ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(2)).Children(func() {
				frostui.Heading(d.Title).Style(s.Wrap(true))
				if d.Note != "" {
					frostui.Muted(d.Note).Style(s.Wrap(true))
				}
			})
			if d.Run != nil {
				m.asks("home:"+d.ID, frostui.PrimaryButton(d.Action).Disabled(m.jobs.Busy()), func() { d.Run(m) })
			}
		})
		frostui.RowDivider()
		ui.Column().Style(s.Gap(frostui.SpaceS), s.Align(s.Stretch)).Children(func() {
			for _, it := range d.Items {
				ui.Column().Style(s.Gap(frostui.SpaceXS), s.Align(s.Stretch)).Children(func() {
					frostui.Body(it.Text).Style(s.Wrap(true)).Selectable()
					if it.Code != "" {
						frostui.Mono(it.Code).Style(s.Wrap(true)).Selectable()
					}
				})
			}
		})
	})
}

// readProblem draws why the engine gave no answer.
func (m *Main) readProblem(err error) {
	frostui.Card().Children(func() {
		title, _ := m.summary()
		frostui.CardHeader(title, m.readAdvice(err), nil)
		frostui.Problem(err.Error())
	})
}

// readAdvice says what a person can do about an error of a read.
func (m *Main) readAdvice(err error) string {
	var missing *lodge.MissingProgramError
	var config *lodge.ConfigError
	var setting *lodge.UnknownSettingError
	switch {
	case missingChezmoi(err):
		return m.chezmoiAdvice()
	case errors.As(err, &missing):
		return fmt.Sprintf("Install %s, then look again.", missing.Program)
	case errors.As(err, &config):
		return "Lodge changes no setting of yours: change these in your chezmoi configuration, then look again."
	case errors.As(err, &setting):
		return unknownSettingAdvice
	}
	return "The console has what Lodge ran. Look again after you fix it."
}

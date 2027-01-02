package window

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/frostyard/frostui"
	"github.com/frostyard/lodge/lodge"
)

// checked is what a check of the shell returned.
type checked struct {
	Report *lodge.ShellReport
	Err    error
}

// forKeys discards a report made with a different choice. A separate
// command can change the setup between the check and the next look.
func (c *checked) forKeys(keep bool) *checked {
	if c != nil && c.Report != nil && c.Report.KeepBashKeys != keep {
		return nil
	}
	return c
}

// checkKey is the key of the job that checks the shell.
const checkKey = "check"

// CheckShell compares a Bash that has only the lines of the setup's tools
// with one that reads the person's startup files. The engine starts both,
// and the second runs those files, so nothing but this request starts a
// check (ADR-0013). The job can be stopped: the engine then stops the
// shells.
func (m *Main) CheckShell() {
	if m.jobs.Pending(jobSource, checkKey) {
		return
	}
	var rep *lodge.ShellReport
	var err error
	m.jobs.Enqueue(&frostui.Job{
		Title: "Check your shell", Source: jobSource, Key: checkKey,
		Run: func(ctx context.Context, _ *frostui.Progress) error {
			rep, err = m.eng.Check(ctx)
			return err
		},
		Done: func(error) {
			m.check = &checked{Report: rep, Err: err}
			if errors.Is(err, context.Canceled) {
				// The person stopped it: there is nothing to show.
				m.check = nil
			}
			m.changed()
		},
	})
}

// SaveGitIdentity sets the person's name and email address for Git to
// what the form holds. An empty field clears one.
func (m *Main) SaveGitIdentity() {
	name, email := strings.TrimSpace(m.forms.gitName.Peek()), strings.TrimSpace(m.forms.gitEmail.Peek())
	if has := gitOf(m.snap); name == has.Name && email == has.Email {
		return
	}
	m.setGit("Change your name and email for Git", lodge.GitOptions{Name: &name, Email: &email})
}

// SetGitAliases turns Lodge's short Git commands on or off.
func (m *Main) SetGitAliases(on bool) {
	title := "Turn the short Git commands off"
	if on {
		title = "Turn the short Git commands on"
	}
	m.setGit(title, lodge.GitOptions{Aliases: &on})
}

// SetGitDefaults turns Lodge's Git defaults on or off.
func (m *Main) SetGitDefaults(on bool) {
	title := "Turn the Git defaults off"
	if on {
		title = "Turn the Git defaults on"
	}
	m.setGit(title, lodge.GitOptions{Defaults: &on})
}

func (m *Main) setGit(title string, opts lodge.GitOptions) {
	m.change(title, "git",
		func(ctx context.Context) (*lodge.Result, error) { return m.eng.SetGit(ctx, opts) }, gitSaid)
}

const keepBashKeysNote = "Keep your usual keys. Bash 5.2 or newer can use Ctrl+X h for history and Ctrl+X f for files. This turns off Lodge’s fzf completion."

// SetKeepBashKeys sets the choice for new Bash sessions.
func (m *Main) SetKeepBashKeys(on bool) {
	title := "Turn Keep Bash keys off"
	if on {
		title = "Turn Keep Bash keys on"
	}
	m.change(title, "bash-keys",
		func(ctx context.Context) (*lodge.Result, error) { return m.eng.SetKeepBashKeys(ctx, on) },
		func(res *lodge.Result) string {
			if res.DryRun {
				return title + " in your setup."
			}
			return "Open a new Bash to use this choice."
		})
}

// aliasName is the short name of an alias setting: "st" for "alias.st".
func aliasName(g lodge.GitSetting) string {
	return strings.TrimPrefix(g.Key, "alias.")
}

// and joins names for a sentence.
func and(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// whose names the part of Lodge's shell lines that set something up.
func whose(part string) string {
	if part == lodge.OwnLines || part == lodge.BashKeysLines {
		return "Lodge"
	}
	return part
}

// partNames names parts of Lodge's shell lines for a sentence.
func partNames(parts []string) []string {
	names := make([]string, len(parts))
	for i, part := range parts {
		names[i] = part
		switch part {
		case lodge.OwnLines:
			names[i] = "Lodge's own lines for brew and mise"
		case lodge.BashKeysLines:
			names[i] = "Lodge’s optional Bash key lines"
		}
	}
	return names
}

// binding says what a key does, from what Bash prints for it.
func binding(value string) string {
	kind, what, _ := strings.Cut(value, " ")
	switch kind {
	case "readline":
		return "Bash's " + what
	case "command":
		return "the command " + strings.Trim(what, `"`)
	case "macro":
		return "the keys " + what
	}
	return value
}

// clashLine says what the person's shell has in place of a tool's thing.
func clashLine(c lodge.Clash) (name, line string) {
	name = c.Name
	tool := whose(c.Tool)
	theirs := tool + "'s " + c.Kind
	if c.Kind == lodge.KindKey {
		name = c.Key
		if c.Keymap != "emacs" {
			name += " (" + c.Keymap + ")"
		}
		theirs = tool + "'s binding"
	}
	switch c.YoursKind {
	case "":
		article := "a"
		if c.Kind == lodge.KindAlias {
			article = "an"
		}
		line = "nothing, where " + tool + " set up " + article + " " + c.Kind
		if c.Kind == lodge.KindKey {
			line = "not bound, where " + tool + " bound it"
		}
	case lodge.KindKey:
		line = binding(c.Yours) + ", not " + theirs
	default:
		line = "your " + c.YoursKind + ", not " + theirs
	}
	return name, line
}

// keyRows lists the keys that the setup's tools bind, each with the tool
// that has it. After a check they are the engine's, which knows which of
// two tools loads later; before one they come from the catalog, which
// says only who binds a key.
func keyRows(catalog []lodge.CatalogTool, check *checked) []frostui.KeyValue {
	var rows []frostui.KeyValue
	if check != nil && check.Report != nil {
		rep := check.Report
		for _, k := range rep.Keys {
			who := k.Tool
			if len(k.Also) > 0 {
				who += fmt.Sprintf(" (%s binds it too, and %s loads later)", and(k.Also), k.Tool)
			}
			if len(k.Keymaps) > 0 {
				who += " (" + and(k.Keymaps) + ")"
			}
			if !rep.KeepBashKeys && slices.ContainsFunc(rep.Clashes, func(c lodge.Clash) bool {
				return c.Kind == lodge.KindKey && c.Keymap == "emacs" && c.Key == k.Key
			}) {
				who += "; your shell has it another way"
			}
			rows = append(rows, frostui.KeyValue{Key: k.Key, Value: who})
		}
		return rows
	}
	var keys []string
	tools := map[string][]string{}
	conditional := map[string]bool{}
	for _, t := range catalog {
		if !t.InSetup {
			continue
		}
		for _, key := range t.Keys {
			if _, ok := tools[key]; !ok {
				keys = append(keys, key)
			}
			tools[key] = append(tools[key], t.Name)
			conditional[key] = conditional[key] || t.KeysConditional
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		who := and(tools[key])
		if conditional[key] {
			if key == "Ctrl+X h" && len(tools[key]) > 1 {
				who = "Atuin if its history picker is enabled, otherwise fzf if available"
			}
			who += " (if the key is free)"
		} else if len(tools[key]) > 1 {
			who += ": the one that loads later has it, and a check says which"
		}
		rows = append(rows, frostui.KeyValue{Key: key, Value: who})
	}
	return rows
}

// shellPage draws Shell and Git: the person's name and email address for
// Git, the two sets of Git settings, every alias and key with its owner,
// and the check of the shell.
func (m *Main) shellPage() {
	busy := m.jobs.Busy()
	frostui.PageHeader("Shell and Git", "What your setup adds to Git and to your shell", nil)
	if !m.ready("Your Git settings and your shell's lines are part of a setup.") {
		return
	}
	g := gitOf(m.snap)

	frostui.SectionHeader(frostui.SectionHead{Title: "Git"})
	frostui.Card().Key("git-you").Children(func() {
		frostui.CardHeader("You, in Git", "Git writes your name and email address into each commit you make", nil)
		ui.Row().Style(s.Gap(frostui.SpaceM), s.Align(s.End), s.Wrap(true)).Children(func() {
			field("Name", 260, func() {
				ui.TextInput(m.forms.gitName).Placeholder("Your Name").OnSubmit(m.as("git-identity", m.SaveGitIdentity)).Label("Your name for Git")
			})
			field("Email address", 300, func() {
				ui.TextInput(m.forms.gitEmail).Placeholder("you@example.com").OnSubmit(m.as("git-identity", m.SaveGitIdentity)).Label("Your email address for Git")
			})
			ui.Spacer()
			m.asks("git-identity", frostui.PrimaryButton("Save").Label("Save your name and email for Git").Disabled(func() bool {
				same := strings.TrimSpace(m.forms.gitName.Get()) == g.Name && strings.TrimSpace(m.forms.gitEmail.Get()) == g.Email
				return busy || same
			}), m.SaveGitIdentity)
		})
		frostui.Caption("They go into your setup repo: anyone who can read that repo can read them. An empty field takes one out of your setup.").Style(s.Wrap(true))
	})
	frostui.Card().Key("git-sets").Children(func() {
		aliases := ui.NewSignal(g.Aliases)
		m.where("git-aliases", frostui.SwitchRow("Short Git commands", count(len(g.AliasSet), "short name")+" for Git commands, such as git st for git status", aliases)).
			Disabled(busy).OnChange(m.as("git-aliases", func() {
			want := aliases.Peek()
			aliases.Set(g.Aliases)
			if want != g.Aliases {
				m.SetGitAliases(want)
			}
		}))
		frostui.RowDivider()
		defaults := ui.NewSignal(g.Defaults)
		m.where("git-defaults", frostui.SwitchRow("Git defaults", count(len(g.DefaultSet), "setting")+" that most people want, such as a first branch named main", defaults)).
			Disabled(busy).OnChange(m.as("git-defaults", func() {
			want := defaults.Peek()
			defaults.Set(g.Defaults)
			if want != g.Defaults {
				m.SetGitDefaults(want)
			}
		}))
	})
	onOff := func(on bool) string {
		if on {
			return "On: Lodge's part of your Git settings holds them"
		}
		return "Off: the switch above adds them"
	}
	frostui.DisclosureCard(m.forms.aliasList, frostui.Disclosure{
		Icon: "format-justify-left", Title: "The short Git commands", Subtitle: onOff(g.Aliases),
		Body: func() {
			rows := make([]frostui.KeyValue, len(g.AliasSet))
			for i, a := range g.AliasSet {
				rows[i] = frostui.KeyValue{Key: "git " + aliasName(a), Value: a.Value, Mono: true}
			}
			frostui.KeyValues(rows)
		},
	})
	frostui.DisclosureCard(m.forms.defaultList, frostui.Disclosure{
		Icon: "preferences-system", Title: "The Git defaults", Subtitle: onOff(g.Defaults),
		Body: func() {
			rows := make([]frostui.KeyValue, len(g.DefaultSet))
			for i, d := range g.DefaultSet {
				rows[i] = frostui.KeyValue{Key: d.Key, Value: d.Value, Mono: true}
			}
			frostui.KeyValues(rows)
		},
	})
	if len(g.Tools) > 0 {
		names := make([]string, len(g.Tools))
		for i, t := range g.Tools {
			names[i] = t.Tool
		}
		frostui.DisclosureCard(m.forms.toolGitList, frostui.Disclosure{
			Icon: "applications-utilities", Title: "Git settings of your tools", Subtitle: "From " + and(names) + ". Each does nothing on a computer without the tool.",
			Body: func() {
				var rows []frostui.KeyValue
				for _, t := range g.Tools {
					for _, set := range t.Settings {
						rows = append(rows, frostui.KeyValue{Key: t.Tool + ": " + set.Key, Value: set.Value, Mono: true})
					}
				}
				frostui.KeyValues(rows)
			},
		})
	}

	frostui.SectionHeader(frostui.SectionHead{Title: "Shell"})
	keepKeys := m.snap.Status != nil && m.snap.Status.KeepBashKeys
	check := m.check.forKeys(keepKeys)
	frostui.Card().Key("bash-key-choice").Children(func() {
		keep := ui.NewSignal(keepKeys)
		m.where("keep-bash-keys", frostui.SwitchRow("Keep Bash keys", keepBashKeysNote, keep)).
			Disabled(busy).OnChange(m.as("keep-bash-keys", func() {
			want := keep.Peek()
			keep.Set(keepKeys)
			if want != keepKeys {
				m.SetKeepBashKeys(want)
			}
		}))
	})
	frostui.Card().Key("keys").Children(func() {
		title, note := "Keys that your tools bind", "In Bash, each with the tool that has it"
		if keepKeys {
			title, note = "Lodge shortcuts", "In Bash’s emacs and vi insert modes"
		}
		frostui.CardHeader(title, note, nil)
		if rows := keyRows(m.snap.Catalog, check); len(rows) > 0 {
			frostui.KeyValues(rows)
		} else if keepKeys {
			frostui.Muted("No Lodge shortcuts to show.")
		} else {
			frostui.Muted("No tool of your setup binds a key.")
		}
	})
	frostui.Card().Key("check").Children(func() {
		frostui.CardHeader("Does your shell have what your tools set up?",
			"Lodge starts Bash twice, once with only the lines of your setup's tools and once with your startup files, and compares the two. Your startup files run as they do in a new terminal.",
			func() {
				ui.Button("Check your shell").Disabled(busy).OnClick(m.CheckShell)
			})
		m.checkResult(check)
	})
}

// checkResult draws what the last check found.
func (m *Main) checkResult(c *checked) {
	if c == nil {
		return
	}
	frostui.RowDivider()
	if c.Err != nil {
		text, advice := m.explain(c.Err, nil)
		frostui.Problem(text)
		frostui.Muted(advice).Style(s.Wrap(true))
		return
	}
	rep := c.Report
	tools := slices.DeleteFunc(slices.Clone(rep.Tools), func(part string) bool { return part == lodge.OwnLines || part == lodge.BashKeysLines })
	switch {
	case rep.NotLoaded:
		frostui.Banner(frostui.Warning, "dialog-warning", "~/.bashrc does not load Lodge's part, so your shell has nothing of your setup's tools.", "", nil, nil)
		frostui.Body("It needs this at its top. Put the lines back, then save your edits on Home.").Style(s.Wrap(true))
		frostui.Mono(strings.TrimRight(lodge.Entry(".bashrc"), "\n")).Style(s.Wrap(true)).Selectable()
		return
	case rep.DryRun:
		frostui.Banner(frostui.Accent, "dialog-information", "Dry run: no shell was started.", "", nil, nil)
		if len(tools) > 0 {
			frostui.Body("The tools with lines for your shell: " + and(tools) + ".").Style(s.Wrap(true))
		}
		return
	case rep.Clean() && len(tools) > 0:
		frostui.Banner(frostui.Success, "object-select", "Your shell has everything that the tools of your setup set up: "+and(tools)+".", "", nil, nil)
		return
	case rep.Clean() && slices.Contains(rep.Tools, lodge.BashKeysLines):
		frostui.Banner(frostui.Success, "object-select", "Your shell has Lodge’s optional Bash key lines.", "", nil, nil)
		return
	case rep.Clean():
		frostui.Banner(frostui.Success, "object-select", "No tool of your setup adds lines to your shell, and your shell has Lodge's own lines.", "", nil, nil)
		return
	}
	finding := func(title, note string, rows []frostui.KeyValue) {
		ui.Column().Style(s.Gap(frostui.SpaceXS)).Children(func() {
			frostui.Strong(title).Style(s.Wrap(true))
			if len(rows) > 0 {
				frostui.KeyValues(rows)
			}
			frostui.Muted(note).Style(s.Wrap(true))
		})
	}
	if len(rep.Clashes) > 0 {
		rows := make([]frostui.KeyValue, len(rep.Clashes))
		for i, clash := range rep.Clashes {
			name, line := clashLine(clash)
			rows[i] = frostui.KeyValue{Key: name, Value: line}
		}
		finding("Your shell does not have these as the tool set them up",
			"Your lines come after Lodge's, so yours is the one in use. Change your line if you want the tool's.", rows)
	}
	if len(rep.LostHooks) > 0 {
		rows := make([]frostui.KeyValue, len(rep.LostHooks))
		for i, h := range rep.LostHooks {
			rows[i] = frostui.KeyValue{Key: whose(h.Tool), Value: h.Command + " (" + h.Variable + ")", Mono: true}
		}
		finding("These tools run a command at every prompt, and your shell does not run it",
			"Replacing PROMPT_COMMAND can drop earlier commands. PROMPT_COMMAND+=('your command') adds to it.", rows)
	}
	if len(rep.Dropped) > 0 {
		finding("Your shell has nothing of "+and(partNames(rep.Dropped)),
			"A line of yours takes away what Lodge's lines set up, or your startup files do not get to Lodge's line.", nil)
	}
	if len(rep.Inactive) > 0 {
		finding("The lines of "+and(partNames(rep.Inactive))+" add nothing to a new shell",
			"Either the shell does not find the program, or something before Lodge's lines sets the tool up already. Home shows whether an install is waiting.", nil)
	}
}

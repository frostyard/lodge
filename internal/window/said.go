package window

import (
	"fmt"
	"strings"

	"github.com/frostyard/lodge/lodge"
)

// The functions here write what a call did, in the words of the window:
// they name a button where the command's text names a command.

// short is a commit as a person reads it.
func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// inHomeList writes paths relative to the home directory as one list.
func inHomeList(rels []string) string {
	out := make([]string, len(rels))
	for i, rel := range rels {
		out[i] = inHome(rel)
	}
	return strings.Join(out, ", ")
}

// subjects lists the first line of each change.
func subjects(changes []lodge.Change) string {
	out := make([]string, len(changes))
	for i, ch := range changes {
		out[i] = ch.Subject
	}
	return strings.Join(out, "; ")
}

func applySaid(res *lodge.Result) string {
	switch {
	case len(res.NotLoaded) > 0:
		return fmt.Sprintf("Lodge's startup entries are inactive in %s.", inHomeList(res.NotLoaded))
	case res.DryRun && (res.MiseMissing || len(res.Unsaved) > 0 || len(res.Missing) > 0):
		return "This computer would still differ from your setup."
	case len(res.NotInstalled) > 0 || len(res.Unsaved) > 0 || len(res.Missing) > 0:
		return "This computer still differs from your setup."
	case res.DryRun && len(res.Would) == 0:
		return "This computer is already in line with your setup."
	case res.DryRun:
		return "Would bring this computer in line with your setup."
	}
	return "This computer is in line with your setup."
}

func saveSaid(res *lodge.Result) string {
	if res.DryRun {
		return fmt.Sprintf("Would save your edits to %s.", inHomeList(res.Saved))
	}
	return fmt.Sprintf("Saved your edits to %s.", inHomeList(res.Saved))
}

// setupSaid says what a setup on a computer without one did. from is the
// address the person gave, or empty for a new setup.
func setupSaid(from, source string) func(*lodge.Result) string {
	return func(res *lodge.Result) string {
		switch {
		case res.Created && res.DryRun:
			return fmt.Sprintf("Would start a new setup in %s.", source)
		case res.Created:
			return fmt.Sprintf("Started your setup in %s.", source)
		case res.DryRun:
			return fmt.Sprintf("Would bring the setup at %s to this computer.", from)
		}
		return fmt.Sprintf("Brought the setup at %s to this computer.", from)
	}
}

// syncSaid says what a sync received and sent.
func syncSaid(res *lodge.Result) string {
	rep := res.Sync
	if rep == nil {
		return "Synced."
	}
	var parts []string
	switch {
	case res.DryRun && rep.Restored:
		parts = append(parts, fmt.Sprintf("Would send your whole setup again to %s, which has no branches: %s.", rep.Remote, count(len(rep.Sent), "change")))
	case res.DryRun && rep.First:
		parts = append(parts, fmt.Sprintf("Would send your setup to %s, which holds none yet: %s.", rep.Remote, count(len(rep.Sent), "change")))
	case res.DryRun && rep.Behind:
		parts = append(parts, fmt.Sprintf("%s holds changes that this computer does not have. A dry run does not bring them into your setup.", rep.Remote))
		if len(rep.Sent) > 0 {
			parts = append(parts, fmt.Sprintf("Would then send %s of this computer: %s.", count(len(rep.Sent), "change"), subjects(rep.Sent)))
		}
	case res.DryRun && len(rep.Sent) > 0:
		parts = append(parts, fmt.Sprintf("Would send %s to %s: %s.", count(len(rep.Sent), "change"), rep.Remote, subjects(rep.Sent)))
	case res.DryRun:
		parts = append(parts, fmt.Sprintf("Nothing to send to %s.", rep.Remote))
	case rep.Restored:
		parts = append(parts, fmt.Sprintf("Sent your whole setup again to %s: %s.", rep.Remote, count(len(rep.Sent), "change")))
	case rep.First:
		parts = append(parts,
			fmt.Sprintf("Your setup is now at %s, with %s.", rep.Remote, count(len(rep.Sent), "change")),
			"Anyone who can read that Git repo can read the files in your setup.")
	case len(rep.Received)+len(rep.Sent) == 0:
		parts = append(parts, fmt.Sprintf("Nothing is new here or at %s.", rep.Remote))
	default:
		if len(rep.Received) > 0 {
			parts = append(parts, fmt.Sprintf("Received %s from %s: %s.", count(len(rep.Received), "change"), rep.Remote, subjects(rep.Received)))
		}
		if rep.Combined {
			parts = append(parts, "This computer had changes too, so Lodge put both together.")
		}
		if len(rep.Sent) > 0 {
			parts = append(parts, fmt.Sprintf("Sent %s to %s: %s.", count(len(rep.Sent), "change"), rep.Remote, subjects(rep.Sent)))
		}
	}
	return strings.Join(parts, " ")
}

// resultLines says the rest of what a call did, or what a dry run found
// it would do: the change in the setup repo, the files, the copies Lodge
// kept and what it left alone.
func resultLines(home string, res *lodge.Result) []string {
	var lines []string
	if res.MiseMissing {
		lines = append(lines, "mise is not installed. "+lodge.MiseInstallAdvice)
		if res.DryRun {
			lines = append(lines, "The install script would skip tools from mise.")
		}
	}
	switch {
	case res.Commit != "":
		lines = append(lines, fmt.Sprintf("Change %s in your setup repo: %s", short(res.Commit), res.Subject))
	case res.DryRun && res.Subject != "":
		lines = append(lines, "Would make this change in your setup repo: "+res.Subject)
	}
	if res.Created && len(res.Tools) > 0 {
		names := make([]string, len(res.Tools))
		for i, t := range res.Tools {
			names[i] = t.Name
		}
		has := "It has"
		switch {
		case res.DryRun && res.MiseMissing:
			has = "Your setup would list"
		case res.DryRun:
			has = "It would have"
		case res.MiseMissing:
			has = "Your setup lists"
		}
		lines = append(lines, fmt.Sprintf("%s %s: %s", has, count(len(names), "tool"), strings.Join(names, ", ")))
	}
	var files []string
	script := false
	for _, entry := range res.Would {
		if entry == lodge.InstallScript {
			script = true
			continue
		}
		files = append(files, entry)
	}
	if len(files) > 0 {
		lines = append(lines, "Would write: "+inHomeList(files))
	}
	if script {
		lines = append(lines, "Would run the install script, which calls Homebrew and mise.")
	}
	for _, backup := range res.Backups {
		lines = append(lines, fmt.Sprintf("Kept a copy of %s at %s", inHome(backup.Path), tilde(home, backup.Copy)))
	}
	if len(res.Unsaved) > 0 {
		left := "Left unchanged"
		if res.DryRun {
			left = "Would leave unchanged"
		}
		lines = append(lines, fmt.Sprintf("%s, because of edits of yours: %s. Save your edits to keep them in your setup.", left, inHomeList(res.Unsaved)))
	}
	if len(res.Missing) > 0 {
		missing := "Gone from this computer, and not brought back"
		if res.DryRun {
			missing = "Gone from this computer, and would not be brought back"
		}
		lines = append(lines, fmt.Sprintf("%s: %s. Home has a button that brings back what is gone.", missing, inHomeList(res.Missing)))
	}
	if len(res.NotInstalled) > 0 {
		lines = append(lines, fmt.Sprintf("Still not installed: %s. The install script ran and did not install %s; the console has what it printed.",
			strings.Join(withInstaller(res.NotInstalled), ", "), itOrThem(len(res.NotInstalled))))
	}
	return lines
}

// toolName writes a tool's name, with the name the person asked for when
// Homebrew knows the tool by another.
func toolName(t *lodge.SetupTool, asked string) string {
	if asked != "" && asked != t.Name {
		return fmt.Sprintf("%s (Homebrew's name for %s)", t.Name, asked)
	}
	return t.Name
}

// atVersion says which version mise installs, or nothing.
func atVersion(t *lodge.SetupTool) string {
	if t.Version == "" {
		return ""
	}
	return ", at version " + t.Version
}

// installSaid says what an install did. asked is the name the person
// chose or typed.
func installSaid(asked string) func(*lodge.Result) string {
	return func(res *lodge.Result) string {
		t := res.Tool
		if t == nil {
			return "Installed " + asked + "."
		}
		if res.MiseMissing && t.Installer == lodge.Mise {
			if res.DryRun {
				return fmt.Sprintf("Would put %s in your setup but skip its installation.", toolName(t, asked))
			}
			return fmt.Sprintf("%s is in your setup but is not installed.", toolName(t, asked))
		}
		if res.DryRun {
			return fmt.Sprintf("Would put %s in your setup. %s would install it%s.", toolName(t, asked), installerName(t.Installer), atVersion(t))
		}
		return fmt.Sprintf("%s is in your setup. %s installs it%s.", toolName(t, asked), installerName(t.Installer), atVersion(t))
	}
}

// keepSaid says what keeping a tool of this computer did, and names the
// copies that the setup does not use.
func keepSaid(asked string) func(*lodge.Result) string {
	return func(res *lodge.Result) string {
		t := res.Tool
		if t == nil {
			return "Kept " + asked + "."
		}
		said := fmt.Sprintf("%s is in your setup. %s keeps installing it%s.", toolName(t, asked), installerName(t.Installer), atVersion(t))
		if res.DryRun {
			said = fmt.Sprintf("Would keep %s in your setup, with %s%s.", toolName(t, asked), installerName(t.Installer), atVersion(t))
		}
		for _, c := range res.Copies {
			said += " " + copyLine(c, t.Installer) + " " + copyAdvice(c)
		}
		return said
	}
}

// uninstallCommand is what uninstalls a tool: Lodge never does.
func uninstallCommand(t *lodge.SetupTool) string {
	if t.Installer == lodge.Mise {
		return "mise uninstall --all " + t.Package
	}
	return "brew uninstall " + t.Package
}

// removeSaid says what taking a tool out of the setup did.
func removeSaid(asked string) func(*lodge.Result) string {
	return func(res *lodge.Result) string {
		t := res.Tool
		if t == nil {
			return "Removed " + asked + " from your setup."
		}
		if res.DryRun {
			return fmt.Sprintf("Would take %s out of your setup without uninstalling it.", t.Name)
		}
		return fmt.Sprintf("Removed %s from your setup. If it is installed, `%s` in a terminal uninstalls it.", t.Name, uninstallCommand(t))
	}
}

// gitSaid says what the setup says about Git after a change.
func gitSaid(res *lodge.Result) string {
	g := res.Git
	if g == nil {
		return "Changed Git in your setup."
	}
	text := func(what, value string) string {
		if value == "" {
			return "no " + what
		}
		return what + " " + value
	}
	onOff := func(on bool) string {
		if on {
			return "on"
		}
		return "off"
	}
	state := strings.Join([]string{
		text("name", g.Name), text("email", g.Email),
		"short commands " + onOff(g.Aliases), "defaults " + onOff(g.Defaults),
	}, ", ")
	if res.DryRun {
		return "Git in your setup would be: " + state + "."
	}
	return "Git in your setup: " + state + "."
}

func bashAdditionsSaid(res *lodge.Result) string {
	if res.DryRun {
		return "Would add Bash files and startup lines."
	}
	return "Added Bash files and startup lines. Open a new Bash shell to load your additions."
}

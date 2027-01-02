package lodge

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/frostyard/clix"
	"github.com/spf13/cobra"

	sdk "github.com/frostyard/lodge/lodge"
)

// finish prints what a call did, as text or as JSON, and returns the error
// that clix shows. A call that had nothing to change is not a failure.
func finish(cmd *cobra.Command, c *sdk.Client, res *sdk.Result, err error, headline func(*sdk.Result) string) error {
	if errors.Is(err, sdk.ErrNoChange) {
		reason := strings.TrimPrefix(err.Error(), sdk.ErrNoChange.Error()+": ")
		doc := resultDocument{DryRun: clix.DryRun, NothingToChange: reason}
		if res != nil && res.MiseMissing {
			doc.MiseInstallAdvice = sdk.MiseInstallAdvice
		}
		if written, err := clix.OutputJSON(doc); written || err != nil {
			return err
		}
		text := fmt.Sprintf("Nothing to change: %s.\n", reason)
		if doc.MiseInstallAdvice != "" {
			text += "mise is not installed. " + doc.MiseInstallAdvice + " Then run `lodge apply`.\n"
		}
		_, err := io.WriteString(cmd.OutOrStdout(), text)
		return err
	}
	if err != nil {
		if recipe := historySecretRecipe(err, c.Source()); recipe != "" {
			// Keep the Bash block out of the error clix wraps and punctuates.
			if clix.JSONOutput {
				message := err.Error() + "\n" + recipe
				_, printErr := clix.OutputJSON(map[string]any{"error": true, "message": message, "details": message})
				return errors.Join(err, printErr)
			}
			_, printErr := fmt.Fprint(cmd.ErrOrStderr(), recipe, "\n\n")
			return errors.Join(err, printErr)
		}
		return failure(err, res)
	}
	if written, err := clix.OutputJSON(newResultDocument(res)); written || err != nil {
		return err
	}
	return writeResult(cmd.OutOrStdout(), c.Home(), res, headline(res))
}

// failure returns err with the next step for the person. With --json it
// also writes the error as a JSON document.
func failure(err error, res *sdk.Result) error {
	err = explain(err, res)
	if clix.JSONOutput {
		return clix.OutputJSONError(err.Error(), nil)
	}
	return err
}

// explain adds to err what the person can do next. Each piece of advice is
// a line of its own.
func explain(err error, res *sdk.Result) error {
	var send *sdk.SendError
	synced := res != nil && res.Sync != nil
	// A sync that failed after it received changes failed in the apply,
	// unless the sending failed.
	received := synced && len(res.Sync.Received) > 0 && !res.DryRun && !errors.As(err, &send)
	saved := res != nil && !synced && res.Commit != "" && !res.DryRun
	switch {
	case received:
		err = fmt.Errorf("the changes from %s are in your setup repo, but this computer is not in line with them yet: %w", res.Sync.Remote, err)
	case saved:
		err = fmt.Errorf("the change is saved in your setup repo (%s), but this computer is not in line with it yet: %w", short(res.Commit), err)
	}
	var conflict *sdk.ConflictError
	var secret *sdk.SecretFileError
	var historySecret *sdk.HistorySecretError
	var setup *sdk.UnsupportedSetupError
	var config *sdk.ConfigError
	var unknown *sdk.UnknownToolError
	var missing *sdk.MissingProgramError
	var notHere *sdk.NotInstalledError
	var diverged *sdk.DivergedError
	var shell *sdk.ShellError
	var advice string
	switch {
	case errors.As(err, &shell) && shell.Yours && shell.TimedOut:
		advice = "A line of your startup files waits for something. Open a new terminal: it takes that long to show its prompt"
	case errors.As(err, &shell) && shell.Yours:
		advice = "A line of your startup files ends the shell, or hands it to another program, before the files are through. Lodge can read a shell only when it gets to the end of those files"
	case errors.Is(err, sdk.ErrNotApplied):
		advice = "`lodge status` shows what differs, and `lodge apply` brings this computer in line"
	case errors.As(err, &diverged) && len(diverged.Files) > 0:
		advice = "Change those lines here so that both computers have the same lines, run `lodge save`, and run this again"
		if synced {
			advice += fmt.Sprintf(". In your setup repo, `git diff HEAD origin/%s` shows both versions", res.Sync.Branch)
		}
	case errors.As(err, &diverged):
		advice = "Make the same choice here that the other computer made, such as with `lodge install <tool> --version <version>`, and run this again"
	case errors.As(err, &send):
		advice = "Your changes are still in your setup repo: `lodge sync` tries again"
	case errors.Is(err, sdk.ErrNoRemote):
		advice = "`lodge sync --to <address>` keeps it in a Git repo that you made for it, such as a new private repo on GitHub"
	case errors.Is(err, sdk.ErrUnsaved):
		advice = "Run `lodge save` to record them, then run this again"
	case errors.As(err, &notHere) && notHere.With != "":
		advice = fmt.Sprintf("`lodge add %s` keeps the copy that is here, and `lodge status` lists what is here", notHere.Tool)
	case errors.As(err, &notHere):
		advice = fmt.Sprintf("`lodge install %s` installs it and puts it in your setup", notHere.Tool)
	case errors.As(err, &missing) && missing.Program == "chezmoi":
		advice = "`brew install chezmoi` installs it"
	case errors.As(err, &missing):
		advice = fmt.Sprintf("install %s, then run this again", missing.Program)
	case errors.As(err, &unknown) && unknown.MiseMissing:
		advice = sdk.MiseInstallAdvice
	case errors.As(err, &unknown):
		advice = "`brew search <word>` and `mise registry` show the names they know"
	case errors.As(err, &historySecret):
		if historySecret.Merging {
			advice = "Lodge took the merge back. Remove the secret from the content being merged before syncing again. " + skipHistoryScan
		} else {
			advice = "A setup repo can be public. Fetch the destination branch with Git without pushing. Integrate its changes and remove the secret from every affected local commit before syncing again. Do not replace the destination's changes with your local tree. " + skipHistoryScan
		}
	case errors.As(err, &secret) && secret.Found != "":
		advice = "A setup repo can be public. Take the secret out of the file, or run the command again with --no-scan when that is not a secret"
	case errors.As(err, &secret):
		advice = "A setup repo can be public: keep a secret in a password manager"
	case errors.As(err, &conflict):
		advice = "`lodge setup --replace` writes over them, and it keeps a copy of each first"
	case errors.As(err, &setup):
		advice = "Update Lodge if a newer version wrote this setup. If you edited .lodge.toml by hand, check your edits"
	case errors.As(err, &config):
		advice = "Lodge changes no setting of yours: change these in your chezmoi configuration"
	case errors.Is(err, sdk.ErrNoSetup):
		advice = "`lodge setup` starts one, and `lodge setup <repo>` brings yours to this computer"
	case errors.Is(err, sdk.ErrHasSetup):
		advice = "`lodge setup` alone applies it again, and `lodge install <tool>` adds a tool to it"
	case received:
		advice = "`lodge apply` tries again, and `lodge sync` then sends your changes"
	case saved:
		advice = "`lodge apply` tries again. `lodge history` says whether `lodge undo` can reverse the newest change"
	default:
		return err
	}
	return fmt.Errorf("%w\n%s", err, advice)
}

const skipHistoryScan = "Use --no-scan only if this is not a secret."

// historySecretRecipe offers a Bash recipe only when the existing tree can
// be recommitted without dropping any change from the destination branch.
func historySecretRecipe(err error, source string) string {
	var secret *sdk.HistorySecretError
	if !errors.As(err, &secret) || secret.Merging || secret.RemoteTip != "" && !secret.ContainsTip {
		return ""
	}
	// Quote bytes, not code points: the path must survive any Bash locale.
	// Escape control bytes so they cannot act on the terminal.
	quote := func(s string) string {
		var out strings.Builder
		out.WriteString("$'")
		for i := 0; i < len(s); i++ {
			b := s[i]
			switch {
			case b < ' ' || b >= 0x7f:
				fmt.Fprintf(&out, `\%03o`, b)
			case b == '\\' || b == '\'':
				out.WriteByte('\\')
				out.WriteByte(b)
			default:
				out.WriteByte(b)
			}
		}
		out.WriteByte('\'')
		return out.String()
	}
	parent := "  parent=()\n"
	if secret.RemoteTip != "" {
		parent = "  tip=" + quote(secret.RemoteTip) + "\n" +
			"  git merge-base --is-ancestor \"$tip\" \"$old\"\n  parent=(-p \"$tip\")\n"
	}
	// Put both ref changes in one transaction so a rejected update leaves
	// neither a moved setup branch nor a new backup branch.
	return "A setup repo can be public. First remove the secret from any current files\n" +
		"and commit those edits. " + skipHistoryScan + "\n" +
		"If the latest commit is clean, copy this block into Bash. It goes to your\n" +
		"setup repo and keeps its current files in one new commit.\n" +
		"The backup branch still holds the secret: keep it on this computer and delete it when done.\n" +
		"Then run the same sync command again.\n" +
		"(\n  set -e\n  cd -- " + quote(source) + "\n  branch=" + quote("refs/heads/"+secret.Branch) + `
  test "$(git symbolic-ref --quiet HEAD)" = "$branch"
  old=$(git rev-parse --verify HEAD)
` + parent + `  if ! git -c user.useConfigOnly=true var GIT_AUTHOR_IDENT >/dev/null 2>&1 ||
     ! git -c user.useConfigOnly=true var GIT_COMMITTER_IDENT >/dev/null 2>&1; then
    export GIT_AUTHOR_NAME=Lodge GIT_AUTHOR_EMAIL=lodge@localhost
    export GIT_COMMITTER_NAME=Lodge GIT_COMMITTER_EMAIL=lodge@localhost
  fi
  clean=$(git -c commit.gpgsign=false commit-tree "${old}^{tree}" \
    "${parent[@]}" -m 'Keep the setup without its unsent history')
  backup=lodge-secret-backup
  n=0
  while :; do
    refs=$(git for-each-ref --count=1 --format='%(refname)' "refs/heads/$backup")
    test -n "$refs" || break
    n=$((n+1))
    backup=lodge-secret-backup-$n
  done
  git update-ref -m 'Keep the setup without its unsent history' --stdin <<EOF
create refs/heads/$backup $old
update $branch $clean $old
EOF
  printf 'Local backup branch: %s\n' "$backup"
)`
}

// toolNames returns the names of tools.
func toolNames(tools []sdk.SetupTool) []string {
	names := make([]string, len(tools))
	for i, t := range tools {
		names[i] = t.Name
	}
	return names
}

// short returns the first 7 characters of a commit.
func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// tilde writes the absolute path p the way a person types it: with ~ for
// the home directory.
func tilde(home, p string) string {
	if p == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(p, home+"/"); ok {
		return "~/" + rest
	}
	return p
}

// inHome writes a path relative to the home directory the way a person
// types it.
func inHome(rel string) string { return "~/" + rel }

func inHomeList(rels []string) string {
	out := make([]string, len(rels))
	for i, rel := range rels {
		out[i] = inHome(rel)
	}
	return strings.Join(out, ", ")
}

// installerName is the installer's name as a person knows it.
// withInstaller names each tool with its installer, as "bat (Homebrew)",
// and with the version that mise installs, as "node lts (mise)".
func withInstaller(tools []sdk.SetupTool) []string {
	out := make([]string, len(tools))
	for i, t := range tools {
		name := t.Name
		if t.Version != "" {
			name += " " + t.Version
		}
		out[i] = fmt.Sprintf("%s (%s)", name, installerName(t.Installer))
	}
	return out
}

func itOrThem(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

func installerName(installer string) string {
	if installer == sdk.Brew {
		return "Homebrew"
	}
	return installer
}

// uninstallCommand is the command that uninstalls t.
func uninstallCommand(t *sdk.SetupTool) string {
	if t.Installer == sdk.Mise {
		return "mise uninstall --all " + t.Package
	}
	return "brew uninstall " + t.Package
}

func setupHeadline(res *sdk.Result, had bool, from, source string) string {
	switch {
	case res.Created && res.DryRun:
		return fmt.Sprintf("Would start a new setup in %s.", source)
	case res.Created:
		return fmt.Sprintf("Started your setup in %s.", source)
	case had:
		return applyHeadline(res)
	case res.DryRun:
		return fmt.Sprintf("Would bring the setup at %s to this computer.", from)
	}
	return fmt.Sprintf("Brought the setup at %s to this computer.", from)
}

func applyHeadline(res *sdk.Result) string {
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

// installHeadline says what an install did. asked is the name the person
// typed: Homebrew knows some tools by another name.
func installHeadline(res *sdk.Result, asked string) string {
	t := res.Tool
	version := ""
	if t.Version != "" {
		version = ", at version " + t.Version
	}
	name := t.Name
	if asked != t.Name {
		name = fmt.Sprintf("%s (Homebrew's name for %s)", t.Name, asked)
	}
	if res.MiseMissing && t.Installer == sdk.Mise {
		if res.DryRun {
			return fmt.Sprintf("Would put %s in your setup but skip its installation.", name)
		}
		return fmt.Sprintf("%s is in your setup but is not installed.", name)
	}
	if res.DryRun {
		return fmt.Sprintf("Would put %s in your setup. %s would install it%s.", name, installerName(t.Installer), version)
	}
	return fmt.Sprintf("%s is in your setup. %s installs it%s.", name, installerName(t.Installer), version)
}

// keepHeadline says what "lodge add" did for a tool, and names the copies
// that the setup does not use. asked is the name the person typed.
func keepHeadline(res *sdk.Result, asked string) string {
	t := res.Tool
	version := ""
	if t.Version != "" {
		version = ", at version " + t.Version
	}
	name := t.Name
	if asked != t.Name {
		name = fmt.Sprintf("%s (Homebrew's name for %s)", t.Name, asked)
	}
	s := fmt.Sprintf("%s is in your setup. %s keeps installing it%s.", name, installerName(t.Installer), version)
	if res.DryRun {
		s = fmt.Sprintf("Would keep %s in your setup, with %s%s.", name, installerName(t.Installer), version)
	}
	for _, c := range res.Copies {
		s += "\n" + copyLine(c, t.Installer) + " " + copyAdvice(c)
	}
	return s
}

// copyLine says who holds a second copy of a tool that the setup takes
// from the installer named installer.
func copyLine(c sdk.SecondCopy, installer string) string {
	switch {
	case c.Installer == sdk.Brew:
		return fmt.Sprintf("Homebrew installed %s too.", c.Name)
	case installer == sdk.Mise && c.Version != "":
		return fmt.Sprintf("mise's own config asks for %s %s too, and mise follows that file first.", c.Name, c.Version)
	case installer == sdk.Mise:
		return fmt.Sprintf("mise's own config asks for %s too, and mise follows that file first.", c.Name)
	}
	return fmt.Sprintf("mise's own config asks for %s too.", c.Name)
}

// copyAdvice says how a person leaves the tool to the setup.
func copyAdvice(c sdk.SecondCopy) string {
	if c.Installer == sdk.Brew {
		return fmt.Sprintf("`brew uninstall %s` removes that copy.", c.Name)
	}
	return fmt.Sprintf("Delete its line in ~/%s to leave it to your setup.", sdk.MiseConfig)
}

func removeHeadline(res *sdk.Result) string {
	t := res.Tool
	if res.DryRun {
		return fmt.Sprintf("Would take %s out of your setup without uninstalling it.", t.Name)
	}
	return fmt.Sprintf("Removed %s from your setup. If it is installed, `%s` uninstalls it.", t.Name, uninstallCommand(t))
}

func addHeadline(res *sdk.Result) string {
	f := res.File
	if res.DryRun {
		return fmt.Sprintf("Would keep %s in your setup.", inHome(f.Path))
	}
	s := fmt.Sprintf("%s is in your setup. `lodge save` records the edits you make to it.", inHome(f.Path))
	if f.After != f.Before {
		s += fmt.Sprintf("\nIts permissions changed from %04o to %04o: chezmoi sets them from your umask.", f.Before, f.After)
	}
	return s
}

func removeFileHeadline(res *sdk.Result) string {
	if res.DryRun {
		return fmt.Sprintf("Would take %s out of your setup. The file would stay on this computer.", inHome(res.File.Path))
	}
	return fmt.Sprintf("Took %s out of your setup. The file stays on this computer.", inHome(res.File.Path))
}

func saveHeadline(res *sdk.Result) string {
	if res.DryRun {
		return fmt.Sprintf("Would save your edits to %s.", inHomeList(res.Saved))
	}
	return fmt.Sprintf("Saved your edits to %s.", inHomeList(res.Saved))
}

func undoHeadline(res *sdk.Result) string {
	if res.DryRun {
		return "Would reverse the last change."
	}
	return "Reversed the last change. A tool that is installed stays installed, and a file of yours stays as it is."
}

// syncHeadline says what a sync received and sent, with the subject of
// each change.
func syncHeadline(res *sdk.Result) string {
	rep := res.Sync
	var lines []string
	list := func(title string, changes []sdk.Change) {
		lines = append(lines, title)
		for _, ch := range changes {
			lines = append(lines, "  "+ch.Subject)
		}
	}
	switch {
	case res.DryRun && rep.Restored:
		lines = append(lines, fmt.Sprintf("Would send your whole setup again to %s, which has no branches: %s.", rep.Remote, count(len(rep.Sent), "change")))
	case res.DryRun && rep.First:
		list(fmt.Sprintf("Would send your setup to %s, which holds none yet: %s.", rep.Remote, count(len(rep.Sent), "change")), nil)
	case res.DryRun && rep.Behind:
		lines = append(lines, fmt.Sprintf("%s holds changes that this computer does not have. A dry run does not bring them into your setup.", rep.Remote))
		if len(rep.Sent) > 0 {
			list(fmt.Sprintf("Would then send %s of this computer:", count(len(rep.Sent), "change")), rep.Sent)
		}
	case res.DryRun && len(rep.Sent) > 0:
		list(fmt.Sprintf("Would send %s to %s:", count(len(rep.Sent), "change"), rep.Remote), rep.Sent)
	case rep.Restored:
		lines = append(lines, fmt.Sprintf("Sent your whole setup again to %s: %s.", rep.Remote, count(len(rep.Sent), "change")))
	case rep.First:
		lines = append(lines,
			fmt.Sprintf("Your setup is now at %s, with %s.", rep.Remote, count(len(rep.Sent), "change")),
			"Anyone who can read that Git repo can read the files in your setup.")
	case len(rep.Received)+len(rep.Sent) == 0:
		lines = append(lines, fmt.Sprintf("Nothing is new here or at %s.", rep.Remote))
	default:
		if len(rep.Received) > 0 {
			list(fmt.Sprintf("Received %s from %s:", count(len(rep.Received), "change"), rep.Remote), rep.Received)
		}
		if rep.Combined {
			lines = append(lines, "This computer had changes too, so Lodge put both together.")
		}
		if len(rep.Sent) > 0 {
			list(fmt.Sprintf("Sent %s to %s:", count(len(rep.Sent), "change"), rep.Remote), rep.Sent)
		}
	}
	return strings.Join(lines, "\n")
}

// writeResult prints what a call did, or what a dry run found it would do.
func writeResult(w io.Writer, home string, res *sdk.Result, headline string) error {
	var b strings.Builder
	if res.DryRun {
		b.WriteString("Dry run: nothing was changed.\n")
	}
	b.WriteString(headline + "\n")
	if res.MiseMissing {
		b.WriteString("mise is not installed. " + sdk.MiseInstallAdvice + "\n")
		if res.DryRun {
			b.WriteString("The install script would skip tools from mise.\n")
		}
	}
	switch {
	case res.Commit != "":
		fmt.Fprintf(&b, "Change %s in your setup repo: %s\n", short(res.Commit), res.Subject)
	case res.DryRun && res.Subject != "":
		fmt.Fprintf(&b, "Would make this change in your setup repo: %s\n", res.Subject)
	}
	if names := toolNames(res.Tools); res.Created && len(names) > 0 {
		has := "It has"
		switch {
		case res.DryRun && res.MiseMissing:
			has = "Your setup would list"
		case res.DryRun:
			has = "It would have"
		case res.MiseMissing:
			has = "Your setup lists"
		}
		b.WriteString(strings.Join(wrapList(fmt.Sprintf("%s %s: ", has, count(len(names), "tool")), names), "\n") + "\n")
	}
	var files []string
	script := false
	for _, entry := range res.Would {
		if entry == sdk.InstallScript {
			script = true
			continue
		}
		files = append(files, entry)
	}
	if len(files) > 0 {
		b.WriteString("Would write:\n")
		for _, rel := range files {
			fmt.Fprintf(&b, "  %s\n", inHome(rel))
		}
	}
	if script {
		b.WriteString("Would run the install script, which calls Homebrew and mise.\n")
	}
	for _, backup := range res.Backups {
		fmt.Fprintf(&b, "Kept a copy of %s at %s\n", inHome(backup.Path), tilde(home, backup.Copy))
	}
	if len(res.Unsaved) > 0 {
		left := "Left unchanged"
		if res.DryRun {
			left = "Would leave unchanged"
		}
		fmt.Fprintf(&b, "%s, because of edits of yours: %s. `lodge save` keeps them in your setup.\n", left, inHomeList(res.Unsaved))
	}
	if len(res.Missing) > 0 {
		missing := "Gone from this computer, and not brought back"
		if res.DryRun {
			missing = "Gone from this computer, and would not be brought back"
		}
		fmt.Fprintf(&b, "%s: %s. `lodge setup --replace` brings back what is gone.\n", missing, inHomeList(res.Missing))
	}
	if len(res.NotInstalled) > 0 {
		fmt.Fprintf(&b, "Still not installed: %s. The install script ran and did not install %s; what it printed says why. `lodge apply` tries again.\n",
			strings.Join(withInstaller(res.NotInstalled), ", "), itOrThem(len(res.NotInstalled)))
	}
	if res.Commit != "" && (res.Tool != nil || res.File != nil || res.Git != nil) {
		b.WriteString("`lodge undo` takes this back.\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// writeStatus prints the setup's tools and how this computer differs.
func writeStatus(w io.Writer, home string, st *sdk.Status, source string) error {
	source = tilde(home, source)
	var b strings.Builder
	fmt.Fprintf(&b, "Your setup is in %s.\n", source)
	if len(st.Tools) == 0 {
		b.WriteString("It has no tools yet. `lodge install <tool>` adds one.\n")
	} else {
		fmt.Fprintf(&b, "It has %s:\n", count(len(st.Tools), "tool"))
		var table strings.Builder
		tw := tabwriter.NewWriter(&table, 0, 0, 2, ' ', 0)
		for _, t := range st.Tools {
			how := installerName(t.Installer)
			if t.Version != "" {
				how += ", " + t.Version
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\n", t.Name, how, t.About)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
		// A tool outside the catalog has no description: its line ends
		// after the installer, with no spaces.
		for line := range strings.Lines(table.String()) {
			b.WriteString(strings.TrimRight(line, " \n") + "\n")
		}
	}
	if len(st.Files) > 0 {
		fmt.Fprintf(&b, "It keeps %s of yours:\n", count(len(st.Files), "file"))
		for _, rel := range st.Files {
			fmt.Fprintf(&b, "  %s\n", inHome(rel))
		}
	}
	if st.Clean() {
		b.WriteString("\nThis computer matches your setup.\n")
	}

	section := func(title string, items []string, advice string) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n%s\n", title)
		for _, item := range items {
			fmt.Fprintf(&b, "  %s\n", item)
		}
		if advice != "" {
			b.WriteString(advice + "\n")
		}
	}
	paths := func(rels []string) []string {
		out := make([]string, len(rels))
		for i, rel := range rels {
			out[i] = inHome(rel)
		}
		return out
	}
	section("You edited these files, and the edits are not saved:", paths(st.Unsaved),
		"`lodge save` keeps them in your setup.")
	section("These files of yours are gone from this computer:", paths(st.Missing),
		"`lodge setup --replace` brings them back.")
	section("These files are Lodge's, and someone changed them by hand:", paths(st.Edited),
		"`lodge setup --replace` writes Lodge's version back, and it keeps a copy of yours first.")
	section("These files are in the way. Lodge did not write them:", paths(st.Existing),
		"`lodge setup --replace` writes over them, and it keeps a copy of each first.")
	var pending []string
	for _, entry := range st.Pending {
		if entry == sdk.InstallScript {
			pending = append(pending, "the install script, which calls Homebrew and mise")
			continue
		}
		pending = append(pending, inHome(entry))
	}
	section("Your setup has changes that this computer does not have yet:", pending,
		"`lodge apply` brings this computer in line.")
	retry := fmt.Sprintf("`lodge apply` installs %s.", itOrThem(len(st.NotInstalled)))
	if st.MiseMissing {
		retry = "mise is not installed. " + sdk.MiseInstallAdvice + " Then run `lodge apply`."
	}
	section("These tools of your setup are not installed on this computer:", withInstaller(st.NotInstalled), retry)
	var notLoaded []string
	for _, rel := range st.NotLoaded {
		item := inHome(rel) + " entry:"
		for line := range strings.Lines(sdk.Entry(rel)) {
			item += "\n      " + strings.TrimRight(line, "\n")
		}
		notLoaded = append(notLoaded, item)
	}
	section("These Lodge startup entries are inactive:", notLoaded,
		"To turn them on, put the entries back, then run `lodge save`.")
	section("Your setup repo has changes that are not committed:", st.Uncommitted,
		fmt.Sprintf("In %s, commit or revert tracked changes, or move untracked files out of the repo.", source))
	section("These paths in your setup repo differ from what Lodge generates:", st.Outdated,
		"`lodge apply` checks these paths before writing Lodge's files again.")

	// What follows is not a difference from the setup: a computer may have
	// tools of its own.
	installers := map[string]sdk.SetupTool{}
	for _, t := range st.Tools {
		installers[t.Name] = t
	}
	var copies, advice []string
	for _, c := range st.Copies {
		installer := installers[c.Tool].Installer
		copies = append(copies, fmt.Sprintf("%s, which your setup takes from %s: %s",
			c.Tool, installerName(installer), copyLine(c, installer)))
		how := fmt.Sprintf("Delete a tool's line in ~/%s to leave it to your setup.", sdk.MiseConfig)
		if c.Installer == sdk.Brew {
			how = "`brew uninstall <tool>` removes Homebrew's copy."
		}
		if !slices.Contains(advice, how) {
			advice = append(advice, how)
		}
	}
	section("These tools of your setup have a second copy on this computer:", copies, strings.Join(advice, "\n"))
	var keepable, others []string
	for _, installer := range []string{sdk.Brew, sdk.Mise} {
		var names []string
		for _, t := range st.NotInSetup {
			switch {
			case t.Installer != installer:
			case !t.Keepable:
				others = append(others, fmt.Sprintf("%s (%s)", t.Name, installerName(installer)))
			case t.Version != "" && t.Version != "latest":
				names = append(names, t.Name+" "+t.Version)
			default:
				names = append(names, t.Name)
			}
		}
		if len(names) > 0 {
			keepable = append(keepable, wrapList(installerName(installer)+": ", names)...)
		}
	}
	var unsent []string
	for _, ch := range st.Unsent {
		unsent = append(unsent, ch.Subject)
	}
	section(fmt.Sprintf("These changes are not at %s yet:", st.Remote), unsent,
		"`lodge sync` sends them.")
	section("On this computer and not in your setup:", keepable,
		"`lodge add <tool>` keeps one in your setup.")
	section("Lodge does not take these yet, so they stay outside your setup:", others,
		"Lodge does not keep tools by names written with a Homebrew tap or a mise backend.")
	_, err := io.WriteString(w, b.String())
	return err
}

// wrapList writes items after prefix, separated by commas, on lines of at
// most 76 characters. The lines after the first are indented by the
// prefix's width.
func wrapList(prefix string, items []string) []string {
	const width = 76
	indent := strings.Repeat(" ", len(prefix))
	var lines []string
	line := prefix
	for i, item := range items {
		if i < len(items)-1 {
			item += ","
		}
		switch {
		case line == prefix || line == indent:
			line += item
		case len(line)+1+len(item) > width:
			lines = append(lines, line)
			line = indent + item
		default:
			line += " " + item
		}
	}
	return append(lines, line)
}

// count writes n with its noun, in the singular for 1.
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// The JSON documents of --json. Their keys are a contract: add a key, do
// not rename or remove one.

type toolDocument struct {
	Name      string `json:"name"`
	About     string `json:"about,omitzero"`
	Package   string `json:"package"`
	Installer string `json:"installer"`
	Version   string `json:"version,omitzero"`
}

func newToolDocument(t sdk.SetupTool) toolDocument {
	return toolDocument{Name: t.Name, About: t.About, Package: t.Package, Installer: t.Installer, Version: t.Version}
}

type fileDocument struct {
	Path string `json:"path"`
	// The permissions are octal, as chmod takes them: "0644".
	PermissionsBefore string `json:"permissions_before,omitzero"`
	PermissionsAfter  string `json:"permissions_after,omitzero"`
}

type copyDocument struct {
	Tool      string `json:"tool"`
	Installer string `json:"installer"`
	Name      string `json:"name"`
	Version   string `json:"version,omitzero"`
}

func copyDocuments(copies []sdk.SecondCopy) []copyDocument {
	docs := []copyDocument{}
	for _, c := range copies {
		docs = append(docs, copyDocument{Tool: c.Tool, Installer: c.Installer, Name: c.Name, Version: c.Version})
	}
	return docs
}

type installedDocument struct {
	Name      string `json:"name"`
	Installer string `json:"installer"`
	Version   string `json:"version,omitzero"`
	Keepable  bool   `json:"keepable"`
}

type backupDocument struct {
	Path string `json:"path"`
	Copy string `json:"copy"`
}

type resultDocument struct {
	DryRun            bool             `json:"dry_run"`
	NothingToChange   string           `json:"nothing_to_change,omitzero"`
	Created           bool             `json:"created,omitzero"`
	Tools             []toolDocument   `json:"tools,omitzero"`
	Commit            string           `json:"commit,omitzero"`
	Subject           string           `json:"subject,omitzero"`
	Tool              *toolDocument    `json:"tool,omitzero"`
	Copies            []copyDocument   `json:"copies,omitzero"`
	File              *fileDocument    `json:"file,omitzero"`
	Saved             []string         `json:"saved,omitzero"`
	Would             []string         `json:"would,omitzero"`
	Backups           []backupDocument `json:"backups,omitzero"`
	Unsaved           []string         `json:"unsaved,omitzero"`
	Missing           []string         `json:"missing,omitzero"`
	ScriptOutput      string           `json:"script_output,omitzero"`
	NotInstalled      []toolDocument   `json:"not_installed,omitzero"`
	MiseInstallAdvice string           `json:"mise_install_advice,omitzero"`
	Sync              *syncDocument    `json:"sync,omitzero"`
	Git               *gitDocument     `json:"git,omitzero"`
	KeepBashKeys      *bool            `json:"keep_bash_keys,omitzero"`
}

type changeDocument struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
}

func changeDocuments(changes []sdk.Change) []changeDocument {
	docs := []changeDocument{}
	for _, ch := range changes {
		docs = append(docs, changeDocument{Commit: ch.Commit, Subject: ch.Subject})
	}
	return docs
}

type syncDocument struct {
	Remote   string           `json:"remote"`
	Branch   string           `json:"branch"`
	First    bool             `json:"first"`
	Restored bool             `json:"restored,omitempty"`
	Combined bool             `json:"combined"`
	Behind   bool             `json:"behind"`
	Received []changeDocument `json:"received"`
	Sent     []changeDocument `json:"sent"`
}

func newResultDocument(res *sdk.Result) resultDocument {
	doc := resultDocument{
		DryRun:       res.DryRun,
		Created:      res.Created,
		Commit:       res.Commit,
		Subject:      res.Subject,
		Saved:        res.Saved,
		Would:        res.Would,
		Unsaved:      res.Unsaved,
		Missing:      res.Missing,
		ScriptOutput: res.ScriptOutput,
	}
	for _, t := range res.Tools {
		doc.Tools = append(doc.Tools, newToolDocument(t))
	}
	if res.Tool != nil {
		t := newToolDocument(*res.Tool)
		doc.Tool = &t
	}
	if len(res.Copies) > 0 {
		doc.Copies = copyDocuments(res.Copies)
	}
	if f := res.File; f != nil {
		doc.File = &fileDocument{Path: f.Path}
		if f.Before != 0 || f.After != 0 {
			doc.File.PermissionsBefore = fmt.Sprintf("%04o", f.Before)
			doc.File.PermissionsAfter = fmt.Sprintf("%04o", f.After)
		}
	}
	for _, b := range res.Backups {
		doc.Backups = append(doc.Backups, backupDocument{Path: b.Path, Copy: b.Copy})
	}
	if res.MiseMissing {
		doc.MiseInstallAdvice = sdk.MiseInstallAdvice
	}
	for _, t := range res.NotInstalled {
		doc.NotInstalled = append(doc.NotInstalled, newToolDocument(t))
	}
	doc.KeepBashKeys = res.KeepBashKeys
	if res.Git != nil {
		g := newGitDocument(res.Git)
		doc.Git = &g
	}
	if rep := res.Sync; rep != nil {
		doc.Sync = &syncDocument{
			Remote: rep.Remote, Branch: rep.Branch, First: rep.First, Restored: rep.Restored, Combined: rep.Combined, Behind: rep.Behind,
			Received: changeDocuments(rep.Received), Sent: changeDocuments(rep.Sent),
		}
	}
	return doc
}

type statusDoc struct {
	Clean       bool           `json:"clean"`
	Source      string         `json:"source"`
	Tools       []toolDocument `json:"tools"`
	Files       []string       `json:"files"`
	Unsaved     []string       `json:"unsaved"`
	Missing     []string       `json:"missing"`
	Edited      []string       `json:"edited"`
	Existing    []string       `json:"existing"`
	Pending     []string       `json:"pending"`
	NotLoaded   []string       `json:"not_loaded"`
	Uncommitted []string       `json:"uncommitted"`
	Outdated    []string       `json:"outdated"`
	// NotInstalled are the tools of the setup that their installer does
	// not hold on this computer.
	NotInstalled      []toolDocument `json:"not_installed"`
	MiseInstallAdvice string         `json:"mise_install_advice,omitzero"`
	// The two lists below do not count for Clean.
	NotInSetup []installedDocument `json:"not_in_setup"`
	Copies     []copyDocument      `json:"copies"`
	// Remote is empty for a setup that syncs with no Git repo.
	Remote string           `json:"remote"`
	Unsent []changeDocument `json:"unsent"`
}

// statusDocument returns st as the JSON document. Every list is present,
// and is empty and not null when it has no entry.
func statusDocument(st *sdk.Status, source string) statusDoc {
	list := func(s []string) []string {
		if s == nil {
			return []string{}
		}
		return s
	}
	doc := statusDoc{
		Clean:        st.Clean(),
		Source:       source,
		Tools:        []toolDocument{},
		Files:        list(st.Files),
		Unsaved:      list(st.Unsaved),
		Missing:      list(st.Missing),
		Edited:       list(st.Edited),
		Existing:     list(st.Existing),
		Pending:      list(st.Pending),
		NotLoaded:    list(st.NotLoaded),
		Uncommitted:  list(st.Uncommitted),
		Outdated:     list(st.Outdated),
		NotInstalled: []toolDocument{},
		NotInSetup:   []installedDocument{},
		Copies:       copyDocuments(st.Copies),
		Remote:       st.Remote,
		Unsent:       changeDocuments(st.Unsent),
	}
	for _, t := range st.NotInSetup {
		doc.NotInSetup = append(doc.NotInSetup, installedDocument{Name: t.Name, Installer: t.Installer, Version: t.Version, Keepable: t.Keepable})
	}
	for _, t := range st.Tools {
		doc.Tools = append(doc.Tools, newToolDocument(t))
	}
	if st.MiseMissing {
		doc.MiseInstallAdvice = sdk.MiseInstallAdvice
	}
	for _, t := range st.NotInstalled {
		doc.NotInstalled = append(doc.NotInstalled, newToolDocument(t))
	}
	return doc
}

package lodge

import (
	"errors"
	"fmt"
	"io"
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
		if written, err := clix.OutputJSON(doc); written || err != nil {
			return err
		}
		_, err := fmt.Fprintf(cmd.OutOrStdout(), "Nothing to change: %s.\n", reason)
		return err
	}
	if err != nil {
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
	saved := res != nil && res.Commit != "" && !res.DryRun
	if saved {
		err = fmt.Errorf("the change is saved in your setup repo (%s), but this computer is not in line with it yet: %w", short(res.Commit), err)
	}
	var conflict *sdk.ConflictError
	var secret *sdk.SecretFileError
	var config *sdk.ConfigError
	var unknown *sdk.UnknownToolError
	var missing *sdk.MissingProgramError
	var advice string
	switch {
	case errors.As(err, &missing) && missing.Program == "chezmoi":
		advice = "`brew install chezmoi` installs it"
	case errors.As(err, &missing):
		advice = fmt.Sprintf("install %s, then run this again", missing.Program)
	case errors.As(err, &unknown):
		advice = "`brew search <word>` and `mise registry` show the names they know"
	case errors.As(err, &secret) && secret.Found != "":
		advice = "A setup repo can be public. Take the secret out of the file, or run the command again with --no-scan when that is not a secret"
	case errors.As(err, &secret):
		advice = "A setup repo can be public: keep a secret in a password manager"
	case errors.As(err, &conflict):
		advice = "`lodge setup --replace` writes over them, after it kept a copy of each"
	case errors.As(err, &config):
		advice = "Lodge changes no setting of yours: change these in your chezmoi configuration"
	case errors.Is(err, sdk.ErrNoSetup):
		advice = "`lodge setup` starts one, and `lodge setup <repo>` brings yours to this computer"
	case errors.Is(err, sdk.ErrHasSetup):
		advice = "`lodge setup` alone applies it again, and `lodge install <tool>` adds a tool to it"
	case saved:
		advice = "`lodge apply` tries again, and `lodge undo` takes the change back"
	default:
		return err
	}
	return fmt.Errorf("%w\n%s", err, advice)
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
		return fmt.Sprintf("Would bring the setup at %s to this computer. A dry run does not fetch it, so it cannot say what it holds.", from)
	}
	return fmt.Sprintf("Brought the setup at %s to this computer.", from)
}

func applyHeadline(res *sdk.Result) string {
	switch {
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
	if res.DryRun {
		return fmt.Sprintf("Would put %s in your setup. %s would install it%s.", name, installerName(t.Installer), version)
	}
	return fmt.Sprintf("%s is in your setup. %s installs it%s.", name, installerName(t.Installer), version)
}

func removeHeadline(res *sdk.Result) string {
	t := res.Tool
	if res.DryRun {
		return fmt.Sprintf("Would take %s out of your setup. It would stay installed.", t.Name)
	}
	return fmt.Sprintf("Removed %s from your setup. It is still installed: `%s` uninstalls it.", t.Name, uninstallCommand(t))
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

// writeResult prints what a call did, or what a dry run found it would do.
func writeResult(w io.Writer, home string, res *sdk.Result, headline string) error {
	var b strings.Builder
	if res.DryRun {
		b.WriteString("Dry run: nothing was changed.\n")
	}
	b.WriteString(headline + "\n")
	switch {
	case res.Commit != "":
		fmt.Fprintf(&b, "Change %s in your setup repo: %s\n", short(res.Commit), res.Subject)
	case res.DryRun && res.Subject != "":
		fmt.Fprintf(&b, "Would make this change in your setup repo: %s\n", res.Subject)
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
		fmt.Fprintf(&b, "Left as it is, because it has edits of yours: %s. `lodge save` keeps them in your setup.\n", inHomeList(res.Unsaved))
	}
	if len(res.Missing) > 0 {
		fmt.Fprintf(&b, "Not brought back, because it is gone from this computer: %s. `lodge setup --replace` brings it back.\n", inHomeList(res.Missing))
	}
	if res.Commit != "" && (res.Tool != nil || res.File != nil) {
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
		_, err := io.WriteString(w, b.String())
		return err
	}

	section := func(title string, items []string, advice string) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n%s\n", title)
		for _, item := range items {
			fmt.Fprintf(&b, "  %s\n", item)
		}
		b.WriteString(advice + "\n")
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
		"`lodge setup --replace` writes Lodge's version back, after it kept a copy of yours.")
	section("These files are in the way. Lodge did not write them:", paths(st.Existing),
		"`lodge setup --replace` writes over them, after it kept a copy of each.")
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
	var notLoaded []string
	for _, rel := range st.NotLoaded {
		item := inHome(rel) + " needs this at its top:"
		for line := range strings.Lines(sdk.Entry(rel)) {
			item += "\n      " + strings.TrimRight(line, "\n")
		}
		notLoaded = append(notLoaded, item)
	}
	section("These files no longer load Lodge's part, so its tools are off there:", notLoaded,
		"Put the lines back, then `lodge save`.")
	section("Your setup repo has changes that are not committed:", st.Uncommitted,
		fmt.Sprintf("Commit or revert them in %s. Lodge makes no change until then.", source))
	_, err := io.WriteString(w, b.String())
	return err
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

type backupDocument struct {
	Path string `json:"path"`
	Copy string `json:"copy"`
}

type resultDocument struct {
	DryRun          bool             `json:"dry_run"`
	NothingToChange string           `json:"nothing_to_change,omitzero"`
	Created         bool             `json:"created,omitzero"`
	Commit          string           `json:"commit,omitzero"`
	Subject         string           `json:"subject,omitzero"`
	Tool            *toolDocument    `json:"tool,omitzero"`
	File            *fileDocument    `json:"file,omitzero"`
	Saved           []string         `json:"saved,omitzero"`
	Would           []string         `json:"would,omitzero"`
	Backups         []backupDocument `json:"backups,omitzero"`
	Unsaved         []string         `json:"unsaved,omitzero"`
	Missing         []string         `json:"missing,omitzero"`
	ScriptOutput    string           `json:"script_output,omitzero"`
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
	if res.Tool != nil {
		t := newToolDocument(*res.Tool)
		doc.Tool = &t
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
		Clean:       st.Clean(),
		Source:      source,
		Tools:       []toolDocument{},
		Files:       list(st.Files),
		Unsaved:     list(st.Unsaved),
		Missing:     list(st.Missing),
		Edited:      list(st.Edited),
		Existing:    list(st.Existing),
		Pending:     list(st.Pending),
		NotLoaded:   list(st.NotLoaded),
		Uncommitted: list(st.Uncommitted),
	}
	for _, t := range st.Tools {
		doc.Tools = append(doc.Tools, newToolDocument(t))
	}
	return doc
}

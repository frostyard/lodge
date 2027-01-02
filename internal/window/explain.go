package window

import (
	"errors"
	"fmt"

	"github.com/frostyard/lodge/lodge"
)

// explain writes an error of the engine for a person, and what they can do
// next in the window. res is what the call returned with the error, or
// nil: a call that returns a result with a commit and an error saved its
// change in the setup repo, but did not bring this computer in line.
func (m *Main) explain(err error, res *lodge.Result) (text, advice string) {
	var send *lodge.SendError
	synced := res != nil && res.Sync != nil
	// A sync that failed after it received changes failed in the apply,
	// unless the sending failed.
	received := synced && len(res.Sync.Received) > 0 && !res.DryRun && !errors.As(err, &send)
	saved := res != nil && !synced && res.Commit != "" && !res.DryRun
	text = sentence(err.Error())
	// These start with a name as it is typed, a program's or a tool's:
	// it keeps its small letter.
	var command *lodge.CommandError
	var unknown *lodge.UnknownToolError
	var notHere *lodge.NotInstalledError
	if errors.As(err, &command) || errors.As(err, &unknown) || errors.As(err, &notHere) {
		text = stop(err.Error())
	}
	switch {
	case received:
		text = fmt.Sprintf("The changes from %s are in your setup repo, but this computer is not in line with them yet: %s", res.Sync.Remote, text)
	case saved:
		text = fmt.Sprintf("The change is saved in your setup repo (%s), but this computer is not in line with it yet: %s", short(res.Commit), text)
	}
	var conflict *lodge.ConflictError
	var folder *lodge.PathTypeError
	var ignored *lodge.IgnoredFileError
	var ignoredWrite *lodge.IgnoredWriteError
	var secret *lodge.SecretFileError
	var historySecret *lodge.HistorySecretError
	var setup *lodge.UnsupportedSetupError
	var config *lodge.ConfigError
	var missing *lodge.MissingProgramError
	var diverged *lodge.DivergedError
	switch {
	case errors.Is(err, lodge.ErrReplacementChanged):
		advice = "Review the files on Home before trying again."
	case errors.Is(err, lodge.ErrHistoryChanged):
		advice = "Review the newest change in History before trying again."
	case errors.Is(err, lodge.ErrLocked):
		advice = "The lodge command in a terminal, or a second window, is at work. Try again when it is done."
	case errors.As(err, &diverged) && len(diverged.Files) > 0:
		advice = "Change those lines here so that both computers have the same lines, save your edits, and sync again."
	case errors.As(err, &diverged):
		advice = "Make the same choice here that the other computer made, and sync again."
	case errors.As(err, &send):
		advice = "Your changes are still in your setup repo: Sync tries again."
	case errors.Is(err, lodge.ErrNoRemote):
		advice = "Give the address of a Git repo that you made for your setup, such as a new private repo on GitHub."
	case errors.Is(err, lodge.ErrUnsaved):
		advice = "Save your edits first, then sync again."
	case errors.As(err, &notHere):
		advice = "Install it from the Tools page, which also puts it in your setup."
	case missingChezmoi(err):
		advice = m.chezmoiAdvice()
	case errors.As(err, &missing):
		advice = fmt.Sprintf("Install %s, then try again.", missing.Program)
	case errors.As(err, &unknown) && unknown.MiseMissing:
		advice = lodge.MiseInstallAdvice
	case errors.As(err, &unknown):
		advice = "`brew search <word>` and `mise registry` show the names they know."
	case errors.As(err, &historySecret) && historySecret.Merging:
		advice = "Lodge took the merge back. Remove the secret from the content being merged before you use Sync again."
	case errors.As(err, &historySecret):
		advice = "Use Git in a terminal to remove the secret from every affected local commit, not just the current file. Keep the changes that are already on the other computer. Then use Sync again."
	case errors.As(err, &secret) && secret.Found != "":
		advice = "A setup repo can be public. Take the secret out of the file, then try again."
	case errors.As(err, &secret):
		advice = "A setup repo can be public: keep a secret in a password manager."
	case errors.As(err, &folder) || errors.As(err, &ignored) || errors.As(err, &ignoredWrite):
		// The error names the path and already says what to do.
	case errors.As(err, &conflict):
		advice = "These files are as they were. Home lists them. Lodge writes over one only when you ask it to, and it keeps a copy first."
	case errors.As(err, &setup):
		advice = unsupportedSetupAdvice
	case errors.As(err, &config):
		advice = "Lodge changes no setting of yours: change these in your chezmoi configuration."
	case errors.Is(err, lodge.ErrNoSetup):
		advice = "Home starts one, or brings yours to this computer."
	case errors.Is(err, lodge.ErrHasSetup):
		advice = "Look again: this computer has a setup now."
	case received:
		advice = "Try again with Bring in line. Sync then sends your changes."
	case saved:
		advice = "Try again with Bring in line."
	default:
		advice = "The console has what Lodge ran."
	}
	return text, advice
}

const unsupportedSetupAdvice = "Update Snow if a newer Lodge wrote this setup. If you edited .lodge.toml by hand, check your edits."

func missingChezmoi(err error) bool {
	var missing *lodge.MissingProgramError
	return errors.As(err, &missing) && missing.Program == "chezmoi"
}

func (m *Main) chezmoiAdvice() string {
	if !m.snap.BrewPrefixUnwritable {
		return "`brew install chezmoi` installs it. Then choose Look again."
	}
	advice := "Ask whoever manages Homebrew to run `brew install chezmoi`. Then choose Look again."
	if !m.snap.HasSetup && m.forms.starter.Peek() {
		advice += " After chezmoi is installed, turn off Start with Lodge's starter tools to start without installing them."
	}
	return advice
}

// sentence writes s as a sentence: a capital first, a full stop last.
func sentence(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if r[0] >= 'a' && r[0] <= 'z' {
		r[0] -= 'a' - 'A'
	}
	return stop(string(r))
}

// stop ends s with a full stop, unless it ends a sentence already.
func stop(s string) string {
	if s == "" {
		return s
	}
	switch s[len(s)-1] {
	case '.', '!', '?', ':', '\n':
		return s
	}
	return s + "."
}

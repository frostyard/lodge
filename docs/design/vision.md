# Product vision

Status: Draft. Brian Ketelsen, the owner, set the direction below in the
design conversation of 2026-12-31. He has not yet approved this text.

## Who it serves

In this order:

1. Brian, on Snow Linux, who wants one tool to own his terminal setup instead
   of a dotfiles repo he no longer looks at.
2. Snow Linux users who have never kept dotfiles and want a good terminal
   without learning chezmoi.
3. Other people on Linux who use Homebrew.
4. People who want to bring that setup to a Mac, once the command is supported there.

Each of them wants their terminal, command-line tools and Git set up the way
they like, and the same on every machine they use.

## What they should be able to do

Lodge sets up your terminal, tools and Git, and keeps that setup the same on
every machine. You use it as a window or as a command. It stores everything in
an ordinary chezmoi repo and installs tools with Homebrew or mise.

You should be able to rely on these:

- Add a common tool, with sensible settings, in one click or one command.
- Write your own additions in the usual files. Lodge never changes them
  without asking.
- See what is different on this computer, and decide what to keep.
- See whether the newest change can be undone, and undo it when it can.
- Set up a new machine from your repo, even without Lodge. Applying a full
  setup on macOS this way is a goal, not a guarantee for today's repos.

Lodge is opinionated. It requires chezmoi, it keeps one repo layout
([ADR-0004](../adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md)), and
it decides which installer a tool comes from
([ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md)).
The reference for the catalog idea is [install.doctor](https://install.doctor/):
one entry for each tool. Lodge leaves out its system-changing scripts.

## Scope

**Belongs here:** shell tools and their settings, the shell startup file, Git
settings and aliases, which installer owns each tool, checks for clashing keys
and aliases, and moving the setup between machines.

**Planned:** Zsh on Linux first, then the command on macOS. Whether the window
comes to macOS is open. See
[ADR-0026](../adr/0026-plan-zsh-and-the-macos-command.md) and
[roadmap Phase 5](../plans/roadmap.md#phase-5--zsh-and-the-macos-command-large).

**Left to other products:**

- System settings and system updates: Snow Manager
  ([ChairLift](https://github.com/frostyard/chairlift)).
- Desktop apps.
- Secrets and encrypted files.
- Windows.

**Agreed with the owner on 2026-12-31:** Lodge is a separate app from Snow
Manager; it owns the whole chezmoi setup; Homebrew is the default installer
and mise installs languages; it ships as a command and a window
([ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)).

**Still open:** the questions in the
[roadmap](../plans/roadmap.md#open-questions).

## References

- How it works: [design overview](overview.md)
- Order of work: [roadmap](../plans/roadmap.md)
- Decisions: [ADR-0004](../adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)
- Approval: not yet recorded.

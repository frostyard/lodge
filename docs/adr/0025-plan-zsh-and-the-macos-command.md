# 0025 — Plan Zsh and the macOS command

- **Status:** Accepted for roadmap scope; implementation choices remain open
- **Date:** 2027-01-01

## Context

- The maintainer asked to put Zsh and macOS compatibility on the roadmap on
  2027-01-01. A person who uses Linux and a Mac should be able to bring the
  same setup to both.
- [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md) started with
  Bash. [Apple's Terminal guide](https://support.apple.com/guide/terminal/change-the-default-shell-trml113/mac)
  identifies Zsh as the default shell.
- [ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)
  separates the command from a Linux window. The release configuration
  builds Linux archives of the command for the Homebrew cask.

## Decision

Plan Zsh on Linux first, then the Lodge command on macOS. Keep the ability
to apply a setup with chezmoi alone as a goal on both platforms. The macOS
window is not part of the first Mac milestone; whether to bring it over is
open. This does not change the scope for Fish or Windows.

## Consequences

- The Zsh milestone must preserve existing Bash setups while adding the
  Zsh equivalent of startup lines, installer wrappers and clash checks.
- A Darwin build is not a compatibility check. The macOS milestone needs
  native testing of Homebrew, startup files and setup transfer, including
  applying a setup without Lodge. Until then, neither running the command
  nor applying the whole setup on macOS is a support promise.
- The [roadmap's open questions](../plans/roadmap.md#open-questions) hold the
  choices about shell selection, migration, Mac support and testing.

## Alternatives considered

- **Port the command before adding Zsh.** A binary alone would leave the
  default Mac shell without Lodge's startup lines or clash checks.
- **Port the window and command together.** Not required to bring a setup
  to a Mac. It would tie that work to porting or replacing the Linux UI stack.

## References

- Shapes: [vision](../design/vision.md#scope),
  [overview](../design/overview.md#the-rules-that-keep-it-simple),
  [roadmap, Phase 5](../plans/roadmap.md#phase-5--zsh-and-the-macos-command-large)
- Builds on: [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
  [ADR-0018](0018-release-the-command-from-v0-8-0-as-a-cask.md)

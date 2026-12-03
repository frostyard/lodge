# 0027 — The UI package moves to frostui

- **Status:** Proposed
- **Date:** 2026-12-03

## Context

- **`@frostyard/lodge-ui` lives here**, in `ui/`, tagged `ui/vX.Y.Z`
  ([ADR-0018](0018-a-ui-package-beside-the-client.md)). It is the look that
  frostyard's apps share: the tokens, the Tailwind theme, the base layer,
  Inter, `./theme` and the React primitives. frostnotes, frostmarks,
  Porter and Frostmail's Wails client pin it as a pnpm git dependency, and
  lodge's shell links `../ui`.
- **frostyard's desktop apps are moving to Wails v3**, and they need a kit
  of controls, window layouts and desktop integration on top of that look.
  frostui, which holds frostyard's desktop kits, takes it, together with
  the look, so that the look and the kit are versioned together
  ([frostui ADR-0015](https://github.com/frostyard/frostui/blob/main/docs/adr/0015-one-suite-kit-for-wails-apps-with-the-web-look.md)).
- **lodge draws none of the desktop's parts.** Its shell takes the tokens
  and `./theme`. `WindowControls` is here only because the apps' desktop
  windows needed it.

## Decision

1. **The package moves to frostui**, as `@frostyard/frostui` in
   `suite/web/`, with its history, its tests and its changelog. Its export
   paths and token names stay the same. Its versions go on from 0.7.0 under
   frostui's tag `suite/vX.Y.Z`.
2. **lodge's shell pins it** like every other user:
   `github:frostyard/frostui#suite/vX.Y.Z&path:suite/web`. "lodge always
   builds on its own tree" stays true for `kit/` and `client/`, and the
   look becomes lodge's first outside dependency.
3. **`ui/` takes no change from the move on but its last release.**
   - **The shell re-pins first.** It drops `../ui` from its Vite
     file-system allow in the same change, while `ui/` and its gate stay.
   - **The last release, `ui/v0.7.1`**, is a pull request that changes
     only `ui/`'s README, its changelog and its version, naming the new
     home.
   - **`ui/` and its gate stay** until every user has re-pinned. Until
     then, a user that has to go back pins `ui/v0.7.0` again.
   - **Then `ui/` leaves this repository**, with `make ui-check`, its CI
     job, its Dependabot directory and its lines in `AGENTS.md`. The
     required check goes first: the job keeps passing until the
     maintainer has removed `lodge-ui (make ui-check)` from the rulesets of
     `main`, and only then does the change that removes the job merge.
4. **ADR-0018's rules for the package stay its rules in frostui.** These
   are: no preflight, no import of `tailwindcss`, React and lucide-react as
   optional peers, sharing at build time only, the CSS custom properties
   as the contract, and a change of value as a release of its own.
   ADR-0018's decision of its home and its tag series is superseded by this
   ADR.

## Consequences

- A change of the look is a frostui pull request and a frostui tag, not a
  lodge one. lodge's shell takes it with a bump, as the apps do.
- [specs/ui-package.md](../specs/ui-package.md) moves with the package,
  to frostui's `docs/specs/suite-web.md`. This repository keeps
  `specs/ui-package.md` as an indexed page that points there, with every
  heading that a doc here links to, such as `#tokens` and `#rules`. Each
  heading points to its section in frostui, so the links keep resolving.
- lodge's `make ci` loses `ui-check`; frostui's gates run the package's
  tests.

## Alternatives considered

- **Keep the package here and build the kit on it in frostui:** the look
  and the kit on top of it would be versioned apart, and a new screen could
  need a release of each.

## References

- Supersedes, for the package's home and tags: [ADR-0018](0018-a-ui-package-beside-the-client.md)
- Builds on: [ADR-0019](0019-the-accent-is-frostyards-cold-blue.md),
  [ADR-0021](0021-the-text-tokens-reach-4-5-to-1-on-every-surface.md)
- Shapes: [specs/ui-package.md](../specs/ui-package.md),
  [design/overview.md](../design/overview.md)
- Decided with: [frostui ADR-0015](https://github.com/frostyard/frostui/blob/main/docs/adr/0015-one-suite-kit-for-wails-apps-with-the-web-look.md),
  [frostui's suite design](https://github.com/frostyard/frostui/blob/main/docs/design/suite.md)
- Built in: [frostui's plan for the suite kit](https://github.com/frostyard/frostui/blob/main/docs/plans/suite.md),
  Phase 1 (lodge's steps P1-S4, P1-S9 and P1-S10)

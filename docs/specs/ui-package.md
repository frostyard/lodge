# Spec: the suite web package, `@frostyard/frostui`

The look that lodge's shell and the apps share was `@frostyard/lodge-ui`,
built in this repository's `ui/`. It moved to
[frostyard/frostui](https://github.com/frostyard/frostui) as
`@frostyard/frostui` in `suite/web/`, with its history, its tests and its
changelog ([ADR-0027](../adr/0027-the-ui-package-moves-to-frostui.md)).
lodge's shell takes it as a pnpm git dependency at a `suite/v*` tag, as the
apps do.

The spec itself is frostui's
[suite-web.md](https://github.com/frostyard/frostui/blob/main/docs/specs/suite-web.md).
This page stays as lodge's index of it, so that the links from lodge's docs
keep resolving: every heading below is a section of that spec, and each
links to it. The last release in this repository was `ui/v0.7.1`, and its
history is
[ui/CHANGELOG.md at that tag](https://github.com/frostyard/lodge/blob/ui/v0.7.1/ui/CHANGELOG.md).

Rationale: [ADR-0018](../adr/0018-a-ui-package-beside-the-client.md) (the
package beside the client),
[ADR-0019](../adr/0019-the-accent-is-frostyards-cold-blue.md) and
[ADR-0021](../adr/0021-the-text-tokens-reach-4-5-to-1-on-every-surface.md).
Where it fits: [design/overview.md](../design/overview.md#the-kit-and-the-client).

## Interface

### [Exports](https://github.com/frostyard/frostui/blob/main/docs/specs/suite-web.md#exports)

The packages and subpaths an app imports, and which of them need React.

### [Tokens](https://github.com/frostyard/frostui/blob/main/docs/specs/suite-web.md#tokens)

The CSS custom properties that are the contract: the surfaces, text, lines
and selection, accent, badge, marker and overlay, density and domain names,
with the values of both schemes.

### [The Tailwind theme](https://github.com/frostyard/frostui/blob/main/docs/specs/suite-web.md#the-tailwind-theme)

The utilities and the shared type roles that `theme.css` maps the tokens to.

### [`./theme`](https://github.com/frostyard/frostui/blob/main/docs/specs/suite-web.md#theme)

The framework-free half: the scheme, the narrow query and their hooks.

### [`./react`](https://github.com/frostyard/frostui/blob/main/docs/specs/suite-web.md#react)

The primitives that need React.

## [Rules](https://github.com/frostyard/frostui/blob/main/docs/specs/suite-web.md#rules)

The package's rules: no preflight, no import of Tailwind as a whole, no
React in the CSS or `theme.ts`, the CSS custom properties as the contract,
sharing at build time only, the `@source` line an app adds, and semver
before 1.0. frostui's spec carries them unchanged, and frostui's gates check
them there.

## [How an app consumes it](https://github.com/frostyard/frostui/blob/main/docs/specs/suite-web.md#how-an-app-consumes-it)

The dependency line at a `suite/v*` tag, the CSS imports in their order and
the `@source` line. The shell takes the package the same way as the apps.

## References

- Rationale: [ADR-0018](../adr/0018-a-ui-package-beside-the-client.md), [ADR-0019](../adr/0019-the-accent-is-frostyards-cold-blue.md), [ADR-0021](../adr/0021-the-text-tokens-reach-4-5-to-1-on-every-surface.md), [ADR-0027](../adr/0027-the-ui-package-moves-to-frostui.md)
- Context: [design/overview.md](../design/overview.md#the-kit-and-the-client); the spec is frostui's [suite-web.md](https://github.com/frostyard/frostui/blob/main/docs/specs/suite-web.md), and this repository's last release of the package is [ui/CHANGELOG.md at `ui/v0.7.1`](https://github.com/frostyard/lodge/blob/ui/v0.7.1/ui/CHANGELOG.md)
- Builds on: [ADR-0007](../adr/0007-lodge-serves-every-apps-web-build-from-disk.md)

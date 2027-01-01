# 0022 — Request APT publication for the window

- **Status:** Accepted
- **Date:** 2027-01-01

## Context

[ADR-0021](0021-package-the-window-alone-as-a-debian-package.md) kept the
window's Debian package as a GitHub release asset without requesting APT
publication. The publisher needed a producer row and Lodge needed the
organization secret `APT_PUBLISH_TOKEN`. Frostyard work item 1195 adds the
row for `frostyard-lodge-window` on trixie and forky; it has not merged yet.
The maintainer confirmed sharing the token with Lodge on 2027-01-01. Its
rights have not been tested.

## Decision

Replace point 8 of ADR-0021 only. Before GoReleaser runs, the release
workflow requires a nonempty `APT_PUBLISH_TOKEN`. After attestation, it
sends `publish-deb` to `frostyard/apt-publisher` with Lodge's repository
and release tag. The request leaves `codenames` out so the publisher uses
Lodge's configured suites.

## Consequences

- A missing token stops the workflow before GoReleaser can create the
  GitHub release. The check does not establish that the token can dispatch.
- A request is not a publication. The publisher can still refuse it, for
  example if 1195 has not merged. The GitHub release remains; once the
  cause is fixed, a maintainer can run apt-publisher's `publish.yml` by
  hand with the same repository and tag. No live dispatch was tested.

## Alternatives considered

- **Dispatch without checking the token first.** A missing token would
  fail the dispatch only after the GitHub release was created, the failure
  ADR-0021 warned about.

## References

- Shapes: [design: releases](../design/overview.md#releases),
  [window spec: the package](../specs/lodge-window.md#the-package),
  [roadmap, Phase 3](../plans/roadmap.md#phase-3--the-window-medium)
- Builds on: [ADR-0021](0021-package-the-window-alone-as-a-debian-package.md)
- [APT publisher's dispatch interface](https://github.com/frostyard/apt-publisher/blob/main/docs/specs/producer-interface.md#the-dispatch-request)

# 0028 — Expire the go-jose/v3 scan exception

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

The root module's fosite v0.49.0 depends on
`github.com/go-jose/go-jose/v3` v3.0.5. Govulncheck sees calls for
GO-2026-6810, GO-2026-6812 and GO-2026-6813. The v3 line has no released fix
for these advisories. Lodge's token and revocation endpoints now reject
client assertions before fosite handles the form. The scanner still sees
the library call paths.

## Decision

`make vulncheck` scans both modules with the pinned govulncheck. It takes
reachable findings from govulncheck's SARIF symbol scan, and reports the
three IDs above as exceptions only for go-jose/v3 v3.0.5 in the root
module through 2027-02-28 UTC. Each printed exception names its last valid
day. A scan error or invalid report fails the gate.

## Consequences

Reachable findings outside the exception fail the gate. From 2027-03-01
UTC the three IDs also fail if still reported. Issue #147 tracks the
dependency fix and removal of the exception.

## Alternatives considered

- **Fail on all three now.** The current release of fosite keeps the
  scan red after the request guard.
- **Fork fosite.** A fork would add a maintenance obligation for the OAuth
  dependency.

## References

- Gate: [AGENTS.md](../../AGENTS.md#gates)
- Mitigation: [OAuth token and revocation requests](../specs/oauth.md#tokens)
- Builds on: [ADR-0023](0023-lodge-issues-agent-access-through-oauth-and-a-consent-page.md)
- Tracking: [lodge #147](https://github.com/frostyard/lodge/issues/147)

# Changelog

Every release of `@frostyard/lodge-client`, newest first
([the spec](../docs/specs/lodge-client.md#the-rpc-subpath)). Dates are the
commits' dates. A release is a lodge tag `client/vX.Y.Z`. Older versions
are in the git tags `client/vX.Y.Z`, each with the code it shipped.

Unreleased client fragments live in `client/changelog.d/`; the client version
PR folds the ordered preview here and removes exactly the consumed fragment
files. The manual `client/vX.Y.Z` tag remains the release record.

## 0.4.0 (2026-11-21)

- `validApp` refuses the ids `gateway`, `nats` and `oauth`, as well as
  `app`, `device`, `lodge` and `mcp`. These are the 7 ids that the kit's
  `kit/manifest` reserves, so the client and lodge agree on which ids no
  app may take. Before, `validApp` accepted the 3 new ones.
- The change is why this release is a minor: an app with the id
  `gateway`, `nats` or `oauth` that ran on lodge v0.3.0 or older now fails
  in `connectLodge` with this client, which throws a `TypeError`. lodge
  refuses all 3 ids in a manifest since v0.5.0.

## 0.3.2 (2026-10-22)

- `connectLodgeAPI` rejects with the `RPCError` of a failed `rpc.hello`, so
  the caller gets its `code`, such as a protocol mismatch's 1003, and the
  daemon's message. Before, it rejected with a plain `Error` of the
  message alone, and the code was lost. Other failures keep their `Error`
  and their message.

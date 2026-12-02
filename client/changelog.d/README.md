# Client changelog fragments (advisory pilot)

`client/changelog.d/` is the opt-in fragment stream for
`@frostyard/lodge-client`. It records shipped client behavior, exported
interfaces and upgrade requirements. UI, kit and host changes keep their own
release paths.

## Grammar

One UTF-8 Markdown file per affected stream per pull request, directly in this
directory. Name it `<topic>-<8-hex>.md`: a lowercase topic of letters and
digits joined by hyphens, then a stable random 8-hex suffix chosen when the
work starts. Keep the filename through rebases. The suffix separates
same-topic pull requests. A duplicate suffix in one stream fails validation.

```markdown
### Changed
- `validApp` now refuses the reserved app IDs `gateway`, `nats` and `oauth`.
- **Rename any app that uses a reserved ID before upgrading.**
```

Use at least one of `### Added`, `### Changed`, `### Deprecated`,
`### Removed`, `### Fixed` or `### Security`. Each group appears at most once
and has at least one single-line `- ` bullet. Other headings, empty bullets,
continuation lines and the placeholder tokens `TODO`, `TBD`, `FIXME` and
`XXX` are rejected. Blank lines are allowed. Write the effect for the person
using the client. A required upgrade action is its own bold imperative
sentence ending with a period.

Fragment paths and content are public. Keep agent names and handles out of
both; use a role or a model id when attribution is needed. The owner and the
cross-reviewer check wording, accuracy, upgrade actions and public
attribution.

## Scope

The manifest is `.github/changelog.json`, with one `client` stream at
`client/changelog.d`. An in-scope change is a change under `client/src/**` or
a changed runtime/export field of `client/package.json`:

`name`, `type`, `sideEffects`, `exports`, `imports`, `files`, `main`,
`module`, `types`, `typings`, `typesVersions`, `browser`, `bin`, `engines`,
`publishConfig`, `dependencies`, `optionalDependencies`, `peerDependencies`,
`peerDependenciesMeta`, `bundleDependencies`, `bundledDependencies`.

For conditional `exports` and `imports`, condition order is semantic and is
preserved; subpath key order, ordinary object key order and whitespace are not
meaningful and are ignored. Arrays of fallback conditions keep their order.

A version-only package change, `scripts`, `devDependencies`, formatting or
lockfile churn, `client/test/**`, `client/README.md`, `client/CHANGELOG.md`,
`ui/**`, `kit/**` and the rest of the repository are out of scope. The checker
compares parsed field values at the same three-dot merge base as the
changed-file list, so a base-only runtime edit does not become a PR finding.
A JSON reorder alone is not a client change.

## Presence and exemptions

An in-scope change needs a fragment. For a change without user-visible impact,
only a repository owner or designated maintainer may apply `no-changelog`;
record one sentence of rationale in the pull request. The same rule covers
Dependabot and other automation. No author or bot is exempt by identity. A
user-visible bot change that cannot carry a fragment moves to a reviewed
replacement pull request. The checker validates any supplied fragment even
when `no-changelog` is present. A local run without pull-request metadata
leaves an otherwise missing fragment unclassified.

## Check and render

The tool uses the Node runtime from the `lodge` nsl machine (pinned by
`dev/nsl/provision.sh`) or the hosted Node pin. Both modes are read-only
unless an output path is given.

```bash
# Advisory pull-request check; missing/exempt/out-of-scope findings exit 0.
node scripts/changelog.mjs check \
  --manifest .github/changelog.json \
  --base "$BASE" --head "$HEAD" \
  --event pull_request \
  --labels-json '["no-changelog"]' \
  --strict

# Release preview; never tags, pushes or publishes.
node scripts/changelog.mjs render \
  --manifest .github/changelog.json \
  --stream client \
  --base client/v0.3.2 --end HEAD \
  --version 0.4.0 --date 2026-11-21 \
  --output /tmp/client-release-notes.md \
  --manifest-output /tmp/client-release-notes.json
```

`check` counts missing, invalid, exempt, out-of-scope and unclassified changes
and prints file/line diagnostics. Its exit codes are 0 for a completed
advisory check (including missing, invalid, exempt and out-of-scope findings),
1 for `--strict` with an invalid fragment or manifest, and 2 for a usage or
tool error. The hosted wrapper always exits 0 and reports a failure in its log,
the step summary and a warning. `render` validates the supplied fragments,
orders consumed paths by first inclusion on the first-parent main history and
then by path, and writes deterministic Markdown plus the consumed-path
manifest. An empty range renders an empty file. The release owner, not this
tool, folds the preview into `client/CHANGELOG.md`: the existing client version
PR adds the dated section and removes exactly the consumed fragment paths. The
manual annotated `client/vX.Y.Z` tag path and the pre-1.0 minor rule for a
breaking formerly accepted use stay with the human release owner.

When folding, the renderer's `## X.Y.Z — YYYY-MM-DD` heading becomes the
existing file's `## X.Y.Z (YYYY-MM-DD)` form; wrap each long bullet to the
file's width and keep the bold upgrade sentence as its own bullet. The
comparison with #117 is semantic: the same effect, upgrade instruction and
minor rationale. The byte-for-byte comparison is only between repeated renders
of the same base, end, version and date; it is not a byte comparison with the
historical `client/CHANGELOG.md` prose.

## Local and hosted checks

`make test-changelog` is the strict fixture gate; `make client-changelog-check
BASE=<ref>` is the strict local check. `make ci` runs the strict fixtures and
the same checker through a non-blocking wrapper, so neither a fixture failure
nor a policy finding becomes a required result. The standalone
`.github/workflows/changelog.yml` job is read-only, advisory and not a required
status. It runs the same wrapper: failures are printed and summarized with a
warning while the job stays successful. It runs on `opened`, `synchronize`,
`reopened`, `labeled` and
`unlabeled` pull-request events and on `merge_group`; labeled/unlabeled runs
only for the exact `no-changelog` label, so an unrelated label such as
`ready-for-human` settles as a skipped job without a runner, and the
concurrency group includes the event action so it cannot cancel a meaningful
check. The hosted job runs fixtures and the fragment check only: it never
renders user Markdown.

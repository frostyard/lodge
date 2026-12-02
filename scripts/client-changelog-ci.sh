#!/bin/sh
# Client changelog advisory job: strict fixtures and advisory checker, both
# non-blocking. A failure is printed, copied to the step summary and annotated
# as a warning, but this wrapper always exits 0 so the advisory job stays
# successful. It never renders user Markdown.
set -u

fixture_file=${CLIENT_CHANGELOG_FIXTURE_FILE:-scripts/test-changelog.mjs}
manifest=${CLIENT_CHANGELOG_MANIFEST:-.github/changelog.json}
log_dir=${RUNNER_TEMP:-/tmp}
summary=${GITHUB_STEP_SUMMARY:-/dev/null}
failed=0

report() {
  name=$1
  log=$2
  {
    echo "### Client changelog $name failed (advisory only)"
    echo '```'
    tail -n 100 "$log" 2>/dev/null || true
    echo '```'
  } >>"$summary"
  echo "::warning::Client changelog $name failed (advisory only); see the step summary."
  failed=1
}

run_fixtures() {
  log="$log_dir/client-changelog-fixtures.log"
  set +e
  node --test "$fixture_file" >"$log" 2>&1
  status=$?
  cat "$log" 2>/dev/null || true
  if [ "$status" -ne 0 ]; then report fixtures "$log"; fi
}

run_check() {
  if [ -z "${BASE:-}" ] || [ -z "${HEAD:-}" ]; then
    echo "client changelog check skipped: BASE/HEAD not set"
    return
  fi
  log="$log_dir/client-changelog-check.log"
  set +e
  if [ -n "${LABELS:-}" ] && [ "${LABELS:-}" != "null" ]; then
    node scripts/changelog.mjs check --manifest "$manifest" --base "$BASE" --head "$HEAD" --event "${EVENT:-local}" --labels-json "$LABELS" --advisory >"$log" 2>&1
  else
    node scripts/changelog.mjs check --manifest "$manifest" --base "$BASE" --head "$HEAD" --event "${EVENT:-local}" --advisory >"$log" 2>&1
  fi
  status=$?
  cat "$log" 2>/dev/null || true
  if [ "$status" -ne 0 ]; then report check "$log"; fi
}

run_fixtures
run_check
exit 0

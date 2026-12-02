import assert from "node:assert/strict";
import { after, test } from "node:test";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { execFileSync, spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { HEADINGS, comparePaths, escapeTerminal, globToRegExp, validateFragment } from "../scripts/changelog.mjs";

const repo = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const script = join(repo, "scripts", "changelog.mjs");
const temporary = [];

after(() => {
  for (const directory of temporary) rmSync(directory, { recursive: true, force: true });
});

function git(root, ...args) {
  return execFileSync("git", ["-C", root, ...args], {
    encoding: "utf8",
    env: {
      ...process.env,
      GIT_AUTHOR_NAME: "Fixture",
      GIT_AUTHOR_EMAIL: "fixture@example.test",
      GIT_COMMITTER_NAME: "Fixture",
      GIT_COMMITTER_EMAIL: "fixture@example.test",
      GIT_CONFIG_NOSYSTEM: "1",
    },
  });
}

function write(root, relative, text) {
  const path = join(root, relative);
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, text, "utf8");
  return path;
}

function manifest(streams) {
  return JSON.stringify({ schema_version: 1, streams }, null, 2) + "\n";
}

function stable(overrides = {}) {
  return {
    name: "stable",
    directory: "changelog.d",
    mode: "stable",
    tag_pattern: "^v[0-9]+\\.[0-9]+\\.[0-9]+$",
    scope: ["src/**"],
    ignore: ["**/*_test.go"],
    ...overrides,
  };
}

function newRepo(streams = [stable()]) {
  const root = mkdtempSync(join(tmpdir(), "changelog-fragments-"));
  temporary.push(root);
  git(root, "init", "-q", "-b", "main");
  git(root, "config", "user.name", "Fixture");
  git(root, "config", "user.email", "fixture@example.test");
  write(root, ".github/changelog.json", manifest(streams));
  write(root, "changelog.d/README.md", "# Fragments\n");
  git(root, "add", "-A");
  git(root, "commit", "-q", "-m", "base");
  return { root, base: git(root, "rev-parse", "HEAD").trim() };
}

function commit(root, message, files) {
  for (const [relative, text] of Object.entries(files)) write(root, relative, text);
  git(root, "add", "-A");
  git(root, "commit", "-q", "-m", message);
  return git(root, "rev-parse", "HEAD").trim();
}

function fragment(heading = "Changed", bullet = "A user-visible change.") {
  return `### ${heading}\n- ${bullet}\n`;
}

function check(root, base, extra = []) {
  return spawnSync(
    process.execPath,
    [
      script,
      "check",
      "--manifest",
      ".github/changelog.json",
      "--base",
      base,
      "--head",
      "HEAD",
      ...extra,
    ],
    { cwd: root, encoding: "utf8" }
  );
}

function parsedCheck(root, base, extra = []) {
  const completed = check(root, base, ["--json", ...extra]);
  assert.equal(completed.status, 0, completed.stdout + completed.stderr);
  return JSON.parse(completed.stdout);
}

function render(root, base, extra = []) {
  return spawnSync(
    process.execPath,
    [
      script,
      "render",
      "--manifest",
      ".github/changelog.json",
      "--stream",
      "stable",
      "--base",
      base,
      "--end",
      "HEAD",
      "--version",
      "1.1.0",
      "--date",
      "2026-12-01",
      ...extra,
    ],
    { cwd: root, encoding: "utf8" }
  );
}

test("fragment grammar accepts the approved headings and rejects malformed input", () => {
  const valid = validateFragment("ok-12345678.md", fragment());
  assert.deepEqual(valid.diagnostics, []);
  assert.deepEqual(valid.groups, [{ heading: "Changed", bullets: ["A user-visible change."] }]);

  for (const heading of HEADINGS) {
    const result = validateFragment("ok-12345678.md", fragment(heading));
    assert.deepEqual(result.diagnostics, [], heading);
  }

  const cases = [
    ["### Other\n- text\n", "unsupported heading"],
    ["### Added\n### Added\n- text\n", "duplicate heading"],
    ["### Added\n- \n", "empty bullet"],
    ["- text\n### Added\n", "before a heading"],
    ["### Added\n- TODO: write this\n", "placeholder token"],
    ["#### Added\n- text\n", "unsupported heading level"],
    ["### Added\n- text\ncontinuation\n", "unexpected line"],
    ["### Added\n", "has no bullets"],
  ];
  for (const [text, message] of cases) {
    const result = validateFragment("bad-12345678.md", text);
    assert.ok(
      result.diagnostics.some((diagnostic) => diagnostic.message.includes(message)),
      `${JSON.stringify(text)} should report ${message}: ${JSON.stringify(result.diagnostics)}`
    );
  }
});

test("glob matching handles recursive, single-segment and exact patterns", () => {
  assert.equal(globToRegExp("src/**").test("src/a/b.go"), true);
  assert.equal(globToRegExp("src/**").test("src"), false);
  assert.equal(globToRegExp("**/*_test.go").test("updex/a_test.go"), true);
  assert.equal(globToRegExp("**/*_test.go").test("a_test.go"), true);
  assert.equal(globToRegExp("go.mod").test("go.mod"), true);
  assert.equal(globToRegExp("go.mod").test("x/go.mod"), false);
});

test("missing, exempt, unclassified and out-of-scope changes are distinguished", () => {
  const repo1 = newRepo();
  commit(repo1.root, "feat: source change", { "src/a.js": "one\n" });
  const missing = parsedCheck(repo1.root, repo1.base, [
    "--event",
    "pull_request",
    "--labels-json",
    "[]",
  ]);
  assert.equal(missing.counts.in_scope, 1);
  assert.equal(missing.counts.missing, 1);
  assert.equal(missing.counts.exempt, 0);
  assert.equal(missing.counts.out_of_scope, 0);
  assert.equal(missing.streams[0].presence, "missing");

  const exempt = parsedCheck(repo1.root, repo1.base, [
    "--event",
    "pull_request",
    "--labels-json",
    '["no-changelog"]',
  ]);
  assert.equal(exempt.counts.missing, 0);
  assert.equal(exempt.counts.exempt, 1);

  const local = parsedCheck(repo1.root, repo1.base);
  assert.equal(local.counts.missing, 0);
  assert.equal(local.counts.unclassified, 1);

  const repo2 = newRepo();
  commit(repo2.root, "docs: change docs", { "docs/guide.md": "docs\n" });
  const out = parsedCheck(repo2.root, repo2.base, [
    "--event",
    "pull_request",
    "--labels-json",
    "[]",
  ]);
  assert.equal(out.counts.in_scope, 0);
  assert.equal(out.counts.missing, 0);
  assert.equal(out.counts.out_of_scope, 1);
});

test("a supplied invalid fragment fails only the strict check", () => {
  const repo1 = newRepo();
  commit(repo1.root, "feat: source and bad note", {
    "src/a.js": "one\n",
    "changelog.d/needs-work-12345678.md": "### Unknown\n- text\n",
  });
  const advisory = check(repo1.root, repo1.base, [
    "--event",
    "pull_request",
    "--labels-json",
    "[]",
  ]);
  assert.equal(advisory.status, 0, advisory.stdout + advisory.stderr);
  const strict = check(repo1.root, repo1.base, [
    "--event",
    "pull_request",
    "--labels-json",
    "[]",
    "--strict",
  ]);
  assert.equal(strict.status, 1, strict.stdout + strict.stderr);
  const payload = JSON.parse(
    check(repo1.root, repo1.base, [
      "--event",
      "pull_request",
      "--labels-json",
      "[]",
      "--json",
    ]).stdout
  );
  assert.equal(payload.counts.invalid, 1);
  assert.ok(payload.diagnostics.some((diagnostic) => diagnostic.line === 1));
});

test("filename, duplicate id and Git mode are validated", () => {
  const repo1 = newRepo();
  commit(repo1.root, "feat: bad names", {
    "src/a.js": "one\n",
    "changelog.d/Bad Name.md": fragment(),
    "changelog.d/first-12345678.md": fragment(),
    "changelog.d/second-12345678.md": fragment(),
  });
  const payload = parsedCheck(repo1.root, repo1.base, [
    "--event",
    "pull_request",
    "--labels-json",
    "[]",
  ]);
  assert.equal(payload.counts.invalid, 2);
  assert.ok(payload.diagnostics.some((diagnostic) => diagnostic.message.includes("filename")));
  assert.ok(payload.diagnostics.some((diagnostic) => diagnostic.message.includes("duplicate fragment id")));

  const repo2 = newRepo();
  write(repo2.root, "src/a.js", "one\n");
  symlinkSync("../../README.md", join(repo2.root, "changelog.d/link-22334455.md"));
  git(repo2.root, "add", "-A");
  git(repo2.root, "commit", "-q", "-m", "feat: symlink fragment");
  const linked = parsedCheck(repo2.root, repo2.base, [
    "--event",
    "pull_request",
    "--labels-json",
    "[]",
  ]);
  assert.equal(linked.counts.invalid, 1);
  assert.ok(
    linked.diagnostics.some((diagnostic) => diagnostic.message.includes("regular non-executable"))
  );
});

test("render orders by first inclusion on main then path and reruns byte for byte", () => {
  const repo1 = newRepo();
  const first = commit(repo1.root, "feat: first fragments", {
    "src/a.js": "one\n",
    "changelog.d/zeta-11111111.md": "### Changed\n- The zeta change.\n",
    "changelog.d/alpha-22222222.md": "### Added\n- The alpha change.\n",
  });
  git(repo1.root, "checkout", "-q", "-b", "side", repo1.base);
  commit(repo1.root, "feat: side fragment", {
    "src/b.js": "two\n",
    "changelog.d/beta-33333333.md": "### Fixed\n- The beta fix.\n",
  });
  git(repo1.root, "checkout", "-q", "main");
  git(repo1.root, "merge", "--no-ff", "-q", "side", "-m", "merge side");
  const head = git(repo1.root, "rev-parse", "HEAD").trim();
  assert.notEqual(first, head);

  const manifestPath = join(repo1.root, "out/manifest.json");
  const notesPath = join(repo1.root, "out/notes.md");
  const firstRun = render(repo1.root, repo1.base, [
    "--output",
    notesPath,
    "--manifest-output",
    manifestPath,
  ]);
  assert.equal(firstRun.status, 0, firstRun.stderr);
  const manifestText = readFileSync(manifestPath, "utf8");
  const notes = readFileSync(notesPath, "utf8");
  assert.deepEqual(JSON.parse(manifestText).consumed, [
    "changelog.d/alpha-22222222.md",
    "changelog.d/zeta-11111111.md",
    "changelog.d/beta-33333333.md",
  ]);
  assert.ok(notes.startsWith("## 1.1.0 — 2026-12-01\n"));
  assert.ok(notes.indexOf("### Added") < notes.indexOf("### Changed"));
  assert.ok(notes.indexOf("### Changed") < notes.indexOf("### Fixed"));
  assert.ok(notes.indexOf("alpha change") < notes.indexOf("zeta change"));
  assert.ok(notes.indexOf("zeta change") < notes.indexOf("beta fix"));

  const secondRun = render(repo1.root, repo1.base, [
    "--output",
    notesPath,
    "--manifest-output",
    manifestPath,
  ]);
  assert.equal(secondRun.status, 0, secondRun.stderr);
  assert.equal(readFileSync(notesPath, "utf8"), notes);
  assert.equal(readFileSync(manifestPath, "utf8"), manifestText);
});

test("an empty range renders an empty file and an empty consumed list", () => {
  const repo1 = newRepo();
  commit(repo1.root, "feat: no note yet", { "src/a.js": "one\n" });
  const head = git(repo1.root, "rev-parse", "HEAD").trim();
  const manifestPath = join(repo1.root, "out/manifest.json");
  const notesPath = join(repo1.root, "out/notes.md");
  const completed = spawnSync(
    process.execPath,
    [
      script,
      "render",
      "--manifest",
      ".github/changelog.json",
      "--stream",
      "stable",
      "--base",
      head,
      "--end",
      head,
      "--version",
      "1.1.0",
      "--date",
      "2026-12-01",
      "--output",
      notesPath,
      "--manifest-output",
      manifestPath,
    ],
    { cwd: repo1.root, encoding: "utf8" }
  );
  assert.equal(completed.status, 0, completed.stderr);
  assert.equal(readFileSync(notesPath, "utf8"), "");
  assert.deepEqual(JSON.parse(readFileSync(manifestPath, "utf8")).consumed, []);
});

test("distinct streams keep their own fragments and render separately", () => {
  const repo1 = newRepo([
    stable(),
    {
      name: "client",
      directory: "client/changelog.d",
      mode: "client",
      tag_pattern: "^client/v[0-9]+\\.[0-9]+\\.[0-9]+$",
      scope: ["client/src/**", "client/package.json"],
    },
  ]);
  commit(repo1.root, "feat: both streams", {
    "src/a.js": "one\n",
    "client/src/app.js": "two\n",
    "changelog.d/stable-11111111.md": "### Changed\n- Stable change.\n",
    "client/changelog.d/client-22222222.md": "### Changed\n- Client change.\n",
  });
  const payload = parsedCheck(repo1.root, repo1.base, [
    "--event",
    "pull_request",
    "--labels-json",
    "[]",
  ]);
  assert.equal(payload.counts.missing, 0);
  assert.equal(payload.counts.changed_fragments, 2);
  assert.equal(payload.counts.in_scope, 2);

  const client = spawnSync(
    process.execPath,
    [
      script,
      "render",
      "--manifest",
      ".github/changelog.json",
      "--stream",
      "client",
      "--base",
      repo1.base,
      "--end",
      "HEAD",
      "--version",
      "client/v0.4.0",
      "--date",
      "2026-12-01",
    ],
    { cwd: repo1.root, encoding: "utf8" }
  );
  assert.equal(client.status, 0, client.stderr);
  assert.match(client.stdout, /## client\/v0\.4\.0 — 2026-12-01/);
  assert.match(client.stdout, /Client change\./);
  assert.doesNotMatch(client.stdout, /Stable change\./);
});

test("an empty manifest reports every change as out of scope", () => {
  const repo1 = newRepo([]);
  commit(repo1.root, "feat: source change", { "src/a.js": "one\n" });
  const payload = parsedCheck(repo1.root, repo1.base, [
    "--event",
    "pull_request",
    "--labels-json",
    "[]",
  ]);
  assert.equal(payload.counts.missing, 0);
  assert.equal(payload.counts.invalid, 0);
  assert.equal(payload.counts.out_of_scope, 1);
});


test("terminal diagnostics escape control characters and stay one line", () => {
  assert.equal(escapeTerminal("a\\b\t\n\u001b"), "a\\\\b\\t\\n\\x1b");
  const repo1 = newRepo([stable({ name: "stable\u001b\t" })]);
  const badPath = "changelog.d/bad\tname\n-12345678.md";
  commit(repo1.root, "feat: hostile path", { [badPath]: fragment() });
  const completed = check(repo1.root, repo1.base, [
    "--event",
    "pull_request",
    "--labels-json",
    "[]",
  ]);
  assert.equal(completed.status, 0, completed.stdout + completed.stderr);
  assert.ok(completed.stdout.includes("stable\\x1b\\t"), completed.stdout);
  assert.ok(completed.stdout.includes("bad\\tname\\n-12345678.md"), completed.stdout);
  assert.ok(!completed.stdout.includes("\u001b"), "raw escape character in stdout");
  assert.ok(!completed.stdout.includes("bad\tname"), "raw tab in stdout");
  const payload = JSON.parse(
    check(repo1.root, repo1.base, ["--event", "pull_request", "--labels-json", "[]", "--json"]).stdout
  );
  assert.ok(payload.diagnostics.some((diagnostic) => diagnostic.path === badPath));
  assert.equal(payload.streams[0].name, "stable\u001b\t");
});

test("render diagnostics escape control characters in a path", () => {
  const repo1 = newRepo();
  const badPath = "changelog.d/bad\tname\n-12345678.md";
  commit(repo1.root, "feat: invalid hostile path", {
    [badPath]: "### Unknown\n- text\n",
    "src/a.js": "one\n",
  });
  const completed = render(repo1.root, repo1.base);
  assert.equal(completed.status, 2);
  const lines = completed.stderr.replace(/\n$/, "").split("\n");
  assert.equal(lines.length, 1, completed.stderr);
  assert.ok(lines[0].includes("bad\\tname\\n-12345678.md"), lines[0]);
  assert.ok(!lines[0].includes("bad\tname"), "raw tab in stderr");
  assert.equal(completed.stdout, "");
});

test("a deletion and both sides of a rename count as in scope", () => {
  const removed = newRepo();
  commit(removed.root, "feat: shipped file", { "src/a.js": "one\n" });
  const removalBase = git(removed.root, "rev-parse", "HEAD").trim();
  git(removed.root, "rm", "-q", "src/a.js");
  git(removed.root, "commit", "-q", "-m", "feat: remove shipped file");
  const deletion = parsedCheck(removed.root, removalBase, [
    "--event",
    "pull_request",
    "--labels-json",
    "[]",
  ]);
  assert.equal(deletion.counts.in_scope, 1);
  assert.equal(deletion.counts.missing, 1);

  const movedOut = newRepo();
  commit(movedOut.root, "feat: shipped file", { "src/a.js": "one\n" });
  const outBase = git(movedOut.root, "rev-parse", "HEAD").trim();
  mkdirSync(join(movedOut.root, "docs"), { recursive: true });
  git(movedOut.root, "mv", "src/a.js", "docs/a.md");
  git(movedOut.root, "commit", "-q", "-m", "docs: move file out of shipped scope");
  const out = parsedCheck(movedOut.root, outBase, [
    "--event",
    "pull_request",
    "--labels-json",
    "[]",
  ]);
  assert.equal(out.counts.in_scope, 1);
  assert.equal(out.counts.out_of_scope, 1);
  assert.equal(out.counts.missing, 1);

  const movedIn = newRepo();
  commit(movedIn.root, "docs: file outside shipped scope", { "docs/a.md": "one\n" });
  const inBase = git(movedIn.root, "rev-parse", "HEAD").trim();
  mkdirSync(join(movedIn.root, "src"), { recursive: true });
  git(movedIn.root, "mv", "docs/a.md", "src/a.js");
  git(movedIn.root, "commit", "-q", "-m", "feat: move file into shipped scope");
  const into = parsedCheck(movedIn.root, inBase, [
    "--event",
    "pull_request",
    "--labels-json",
    "[]",
  ]);
  assert.equal(into.counts.in_scope, 1);
  assert.equal(into.counts.out_of_scope, 1);
  assert.equal(into.counts.missing, 1);
});

test("path comparison is locale independent", () => {
  assert.equal(comparePaths("Z", "a"), -1);
  assert.equal(comparePaths("a", "Z"), 1);
  assert.equal(comparePaths("a", "a"), 0);
});


test("advisory workflow limits label events and keeps meaningful checks", () => {
  const workflow = readFileSync(join(repo, ".github/workflows/changelog.yml"), "utf8");
  assert.match(workflow, /types: \[opened, synchronize, reopened, labeled, unlabeled\]/);
  assert.match(workflow, /merge_group:\s*\n\s*types: \[checks_requested\]/);
  for (const action of ["opened", "synchronize", "reopened", "labeled", "unlabeled"]) {
    assert.match(workflow, new RegExp(`github\\.event\\.action == '${action}'`), action);
  }
  assert.match(workflow, /github\.event\.label\.name == 'no-changelog'/);
  assert.match(workflow, /concurrency:/);
  assert.match(workflow, /group: (?:client-)?changelog-.*github\.event\.action/);
  assert.match(workflow, /scripts\/client-changelog-ci\.sh/);
  assert.doesNotMatch(workflow, /changelog\.mjs render/);
});


function clientStream(overrides = {}) {
  return {
    name: "client",
    directory: "client/changelog.d",
    mode: "client",
    tag_pattern: "^client/v[0-9]+\\.[0-9]+\\.[0-9]+$",
    scope: ["client/src/**"],
    ignore: ["**/*.test.*", "**/__tests__/**"],
    runtime_json: {
      "client/package.json": [
        "name", "type", "sideEffects", "exports", "imports", "files", "main",
        "module", "types", "typings", "typesVersions", "browser", "bin",
        "engines", "publishConfig", "dependencies", "optionalDependencies",
        "peerDependencies", "peerDependenciesMeta", "bundleDependencies",
        "bundledDependencies",
      ],
    },
    ...overrides,
  };
}

function clientPackage(overrides = {}) {
  return JSON.stringify({
    name: "@frostyard/lodge-client",
    version: "0.3.2",
    type: "module",
    sideEffects: false,
    exports: {
      ".": { types: "./src/index.ts", import: "./src/index.ts", default: "./src/index.ts" },
      "./rpc": { types: "./src/rpc.ts", import: "./src/rpc.ts", default: "./src/rpc.ts" },
    },
    imports: { "#internal": { import: "./src/internal.ts", default: "./src/internal.ts" } },
    files: ["src"],
    dependencies: { dep: "1.0.0" },
    optionalDependencies: { fsevents: "2.3.3" },
    peerDependencies: { typescript: ">=7" },
    peerDependenciesMeta: { typescript: { optional: true } },
    scripts: { check: "vitest run" },
    devDependencies: { vitest: "5.1.2" },
    ...overrides,
  }, null, 2) + "\n";
}

function clientRepo() {
  const repo1 = newRepo([clientStream()]);
  write(repo1.root, "client/changelog.d/README.md", "# Client fragments\n");
  write(repo1.root, "client/src/a.ts", "export const a = 1;\n");
  write(repo1.root, "client/package.json", clientPackage());
  git(repo1.root, "add", "-A");
  git(repo1.root, "commit", "-q", "-m", "fixture client");
  return { ...repo1, base: git(repo1.root, "rev-parse", "HEAD").trim() };
}

function clientCheck(root, base, extra = []) {
  return check(root, base, ["--event", "pull_request", "--labels-json", "[]", ...extra]);
}

function clientCheckAt(root, base, head, extra = []) {
  return spawnSync(
    process.execPath,
    [script, "check", "--manifest", ".github/changelog.json", "--base", base, "--head", head,
     "--event", "pull_request", "--labels-json", "[]", ...extra],
    { cwd: root, encoding: "utf8" }
  );
}

test("client scope ignores version, dev-only, formatting, docs, tests, locks and other streams", () => {
  const repo1 = clientRepo();
  commit(repo1.root, "chore: version only", {
    "client/package.json": clientPackage({ version: "0.4.0" }),
  });
  let payload = JSON.parse(clientCheck(repo1.root, repo1.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 0);
  assert.equal(payload.counts.out_of_scope, 1);
  assert.equal(payload.counts.missing, 0);

  commit(repo1.root, "chore: dev-only and formatting", {
    "client/package.json": clientPackage({ version: "0.4.0", devDependencies: { vitest: "5.2.0" } }),
  });
  payload = JSON.parse(clientCheck(repo1.root, repo1.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 0);

  commit(repo1.root, "docs: unrelated", {
    "client/README.md": "docs\n",
    "client/test/a.test.ts": "test\n",
    "client/pnpm-lock.yaml": "lock\n",
    "ui/src/a.ts": "ui\n",
    "kit/a.go": "package kit\n",
  });
  payload = JSON.parse(clientCheck(repo1.root, repo1.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 0);
  assert.equal(payload.counts.out_of_scope, 6);
});

test("client runtime fields compare at the three-dot merge base", () => {
  const repo1 = clientRepo();
  git(repo1.root, "checkout", "-q", "-b", "pr", repo1.base);
  commit(repo1.root, "chore: PR dev-only edit", {
    "client/package.json": clientPackage({ devDependencies: { vitest: "5.3.0" } }),
  });
  const prHead = git(repo1.root, "rev-parse", "HEAD").trim();
  git(repo1.root, "checkout", "-q", "main");
  commit(repo1.root, "chore: base-only runtime edit", {
    "client/package.json": clientPackage({ browser: "./src/browser.ts" }),
  });
  const movedBase = git(repo1.root, "rev-parse", "HEAD").trim();
  let payload = JSON.parse(
    clientCheckAt(repo1.root, movedBase, prHead, ["--json"]).stdout
  );
  assert.equal(payload.counts.in_scope, 0);
  assert.equal(payload.counts.missing, 0);

  const repo2 = clientRepo();
  git(repo2.root, "checkout", "-q", "-b", "pr", repo2.base);
  commit(repo2.root, "feat: PR runtime edit", {
    "client/package.json": clientPackage({ exports: { ".": "./src/next.ts" } }),
  });
  const runtimeHead = git(repo2.root, "rev-parse", "HEAD").trim();
  git(repo2.root, "checkout", "-q", "main");
  commit(repo2.root, "chore: base-only runtime edit", {
    "client/package.json": clientPackage({ browser: "./src/browser.ts" }),
  });
  const movedBase2 = git(repo2.root, "rev-parse", "HEAD").trim();
  payload = JSON.parse(
    clientCheckAt(repo2.root, movedBase2, runtimeHead, ["--json"]).stdout
  );
  assert.equal(payload.counts.in_scope, 1);
  assert.equal(payload.counts.missing, 1);
});

test("client runtime and export fields are in scope and need a fragment", () => {
  const repo1 = clientRepo();
  commit(repo1.root, "feat: exports change", {
    "client/package.json": clientPackage({ exports: { ".": "./src/index.ts", "./rpc": "./src/rpc.ts" } }),
  });
  let payload = JSON.parse(clientCheck(repo1.root, repo1.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 1);
  assert.equal(payload.counts.missing, 1);

  commit(repo1.root, "feat: add note", {
    "client/changelog.d/client-11111111.md": "### Changed\n- The export changed.\n",
  });
  payload = JSON.parse(clientCheck(repo1.root, repo1.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 1);
  assert.equal(payload.counts.missing, 0);
  assert.equal(payload.counts.changed_fragments, 1);
});

test("client runtime dependencies and imports require a fragment", () => {
  const repo1 = clientRepo();
  commit(repo1.root, "feat: runtime dependency", {
    "client/package.json": clientPackage({ dependencies: { dep: "2.0.0" } }),
  });
  let payload = JSON.parse(clientCheck(repo1.root, repo1.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 1);
  assert.equal(payload.counts.missing, 1);

  const repo2 = clientRepo();
  commit(repo2.root, "feat: optional and peer metadata", {
    "client/package.json": clientPackage({
      optionalDependencies: { fsevents: "3.0.0" },
      peerDependenciesMeta: { typescript: { optional: false } },
    }),
  });
  payload = JSON.parse(clientCheck(repo2.root, repo2.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 1);

  const repo3 = clientRepo();
  commit(repo3.root, "feat: imports condition", {
    "client/package.json": clientPackage({
      imports: { "#internal": { default: "./src/internal.ts", import: "./src/internal.ts" } },
    }),
  });
  payload = JSON.parse(clientCheck(repo3.root, repo3.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 1);
});

test("client conditional-order changes are semantic and subpath/format changes are not", () => {
  const repo1 = clientRepo();
  commit(repo1.root, "feat: reorder nested conditions", {
    "client/package.json": clientPackage({
      exports: {
        ".": { default: "./src/index.ts", types: "./src/index.ts", import: "./src/index.ts" },
        "./rpc": { default: "./src/rpc.ts", types: "./src/rpc.ts", import: "./src/rpc.ts" },
      },
    }),
  });
  let payload = JSON.parse(clientCheck(repo1.root, repo1.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 1);

  const repo2 = clientRepo();
  commit(repo2.root, "chore: reorder subpaths only", {
    "client/package.json": clientPackage({
      exports: {
        "./rpc": { types: "./src/rpc.ts", import: "./src/rpc.ts", default: "./src/rpc.ts" },
        ".": { types: "./src/index.ts", import: "./src/index.ts", default: "./src/index.ts" },
      },
    }),
  });
  payload = JSON.parse(clientCheck(repo2.root, repo2.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 0);

  const repo3 = clientRepo();
  const reformatted = JSON.stringify(JSON.parse(clientPackage()), null, 4) + "\n";
  commit(repo3.root, "chore: formatting only", { "client/package.json": reformatted });
  payload = JSON.parse(clientCheck(repo3.root, repo3.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 0);
});

test("client consumer metadata and publication fields are in scope", () => {
  const repo1 = clientRepo();
  commit(repo1.root, "feat: browser and types metadata", {
    "client/package.json": clientPackage({
      browser: { "./src/index.ts": "./src/browser.ts" },
      typings: "./src/index.d.ts",
      typesVersions: { "*": { rpc: ["./src/rpc.ts"] } },
      publishConfig: { access: "public" },
      bundleDependencies: ["dep"],
      bundledDependencies: ["dep"],
    }),
  });
  const payload = JSON.parse(clientCheck(repo1.root, repo1.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 1);
  assert.equal(payload.counts.missing, 1);
});

test("client package JSON normalization failure is reported and in scope", () => {
  const repo1 = clientRepo();
  commit(repo1.root, "feat: malformed package metadata", {
    "client/package.json": "{ not json\n",
  });
  const payload = JSON.parse(clientCheck(repo1.root, repo1.base, ["--json"]).stdout);
  assert.equal(payload.counts.in_scope, 1);
  assert.ok(payload.diagnostics.some((diagnostic) => /invalid JSON/.test(diagnostic.message)));
});

test("client label add and remove switch exempt and missing", () => {
  const repo1 = clientRepo();
  commit(repo1.root, "feat: shipped source", { "client/src/a.ts": "export const a = 2;\n" });
  const exempt = JSON.parse(
    check(repo1.root, repo1.base, ["--event", "pull_request", "--labels-json", '["no-changelog"]', "--json"]).stdout
  );
  assert.equal(exempt.counts.exempt, 1);
  assert.equal(exempt.counts.missing, 0);
  const removed = JSON.parse(clientCheck(repo1.root, repo1.base, ["--json"]).stdout);
  assert.equal(removed.counts.exempt, 0);
  assert.equal(removed.counts.missing, 1);
});

test("client render uses the client stream and ordered consumed paths", () => {
  const repo1 = clientRepo();
  commit(repo1.root, "feat: client note", {
    "client/src/a.ts": "export const a = 2;\n",
    "client/changelog.d/zeta-11111111.md": "### Changed\n- The zeta client change.\n",
    "client/changelog.d/alpha-22222222.md": "### Changed\n- The alpha client change.\n",
  });
  const out = join(repo1.root, "out");
  const notes = join(out, "notes.md");
  const manifest = join(out, "manifest.json");
  const args = [
    "render", "--manifest", ".github/changelog.json", "--stream", "client",
    "--base", repo1.base, "--end", "HEAD", "--version", "0.4.0",
    "--date", "2026-11-21", "--output", notes, "--manifest-output", manifest,
  ];
  const first = spawnSync(process.execPath, [script, ...args], { cwd: repo1.root, encoding: "utf8" });
  assert.equal(first.status, 0, first.stderr);
  const firstNotes = readFileSync(notes, "utf8");
  assert.match(firstNotes, /^## 0\.4\.0 — 2026-11-21$/m);
  assert.deepEqual(JSON.parse(readFileSync(manifest, "utf8")).consumed, [
    "client/changelog.d/alpha-22222222.md",
    "client/changelog.d/zeta-11111111.md",
  ]);
  const second = spawnSync(process.execPath, [script, ...args], { cwd: repo1.root, encoding: "utf8" });
  assert.equal(second.status, 0, second.stderr);
  assert.equal(readFileSync(notes, "utf8"), firstNotes);
});

test("client drift before tag changes the consumed inventory", () => {
  const repo1 = clientRepo();
  commit(repo1.root, "feat: first candidate", {
    "client/src/a.ts": "export const a = 2;\n",
    "client/changelog.d/first-11111111.md": "### Changed\n- First candidate.\n",
  });
  const out = join(repo1.root, "out");
  const notes = join(out, "candidate.md");
  const manifest = join(out, "candidate.json");
  const args = [
    "render", "--manifest", ".github/changelog.json", "--stream", "client",
    "--base", repo1.base, "--end", "HEAD", "--version", "0.4.0",
    "--date", "2026-11-21", "--output", notes, "--manifest-output", manifest,
  ];
  assert.equal(spawnSync(process.execPath, [script, ...args], { cwd: repo1.root, encoding: "utf8" }).status, 0);
  const firstConsumed = JSON.parse(readFileSync(manifest, "utf8")).consumed;
  assert.deepEqual(firstConsumed, ["client/changelog.d/first-11111111.md"]);

  commit(repo1.root, "feat: intervening shipped change", {
    "client/src/a.ts": "export const a = 3;\n",
    "client/changelog.d/second-22222222.md": "### Fixed\n- Intervening fix.\n",
  });
  assert.equal(spawnSync(process.execPath, [script, ...args], { cwd: repo1.root, encoding: "utf8" }).status, 0);
  const secondConsumed = JSON.parse(readFileSync(manifest, "utf8")).consumed;
  assert.deepEqual(secondConsumed, [
    "client/changelog.d/first-11111111.md",
    "client/changelog.d/second-22222222.md",
  ]);
  assert.notDeepEqual(firstConsumed, secondConsumed);
  assert.match(readFileSync(notes, "utf8"), /Intervening fix/);
});

test("client advisory workflow is read-only, label-filtered and never renders", () => {
  const workflow = readFileSync(join(repo, ".github/workflows/changelog.yml"), "utf8");
  assert.match(workflow, /Client changelog advisory/);
  assert.match(workflow, /NODE_VERSION: "24\.21\.0"/);
  assert.match(workflow, /actions\/setup-node@[0-9a-f]{40}/);
  assert.match(workflow, /persist-credentials: false/);
  assert.match(workflow, /github\.event\.label\.name == 'no-changelog'/);
  assert.match(workflow, /group: client-changelog-.*github\.event\.action/);
  assert.match(workflow, /scripts\/client-changelog-ci\.sh/);
  assert.doesNotMatch(workflow, /changelog\.mjs render/);
  const wrapper = readFileSync(join(repo, "scripts/client-changelog-ci.sh"), "utf8");
  assert.match(wrapper, /node scripts\/changelog\.mjs check/);
  const makefile = readFileSync(join(repo, "Makefile"), "utf8");
  assert.match(makefile, /client-changelog-advisory/);
  assert.match(makefile, /test-changelog:.*node --test scripts\/test-changelog\.mjs/s);
});


function advisoryWrapper(environment) {
  const env = { ...process.env, ...environment };
  delete env.NODE_TEST_CONTEXT;
  return spawnSync("sh", [join(repo, "scripts", "client-changelog-ci.sh")], {
    cwd: repo,
    encoding: "utf8",
    env,
  });
}

test("client advisory wrapper reports pass and forced failures without failing", () => {
  const directory = mkdtempSync(join(tmpdir(), "client-changelog-wrapper-"));
  temporary.push(directory);
  const pass = join(directory, "pass.test.mjs");
  const fail = join(directory, "fail.test.mjs");
  writeFileSync(pass, 'import { test } from "node:test";\ntest("pass", () => {});\n');
  writeFileSync(fail, 'import assert from "node:assert/strict";\nimport { test } from "node:test";\ntest("fail", () => assert.fail("harmless forced fixture failure"));\n');
  const manifest = join(repo, ".github/changelog.json");

  const passSummary = join(directory, "pass-summary.md");
  writeFileSync(passSummary, "");
  const passRun = advisoryWrapper({
    CLIENT_CHANGELOG_FIXTURE_FILE: pass,
    CLIENT_CHANGELOG_MANIFEST: manifest,
    GITHUB_STEP_SUMMARY: passSummary,
    RUNNER_TEMP: directory,
    BASE: "HEAD",
    HEAD: "HEAD",
    EVENT: "local",
  });
  assert.equal(passRun.status, 0, passRun.stderr);
  assert.doesNotMatch(passRun.stdout, /::warning::/);
  assert.equal(readFileSync(passSummary, "utf8"), "");

  const fixtureSummary = join(directory, "fixture-summary.md");
  const fixtureRun = advisoryWrapper({
    CLIENT_CHANGELOG_FIXTURE_FILE: fail,
    CLIENT_CHANGELOG_MANIFEST: manifest,
    GITHUB_STEP_SUMMARY: fixtureSummary,
    RUNNER_TEMP: directory,
    BASE: "HEAD",
    HEAD: "HEAD",
    EVENT: "local",
  });
  assert.equal(fixtureRun.status, 0, fixtureRun.stderr);
  assert.match(fixtureRun.stdout, /harmless forced fixture failure/);
  assert.match(fixtureRun.stdout, /::warning::Client changelog fixtures failed/);
  assert.match(readFileSync(fixtureSummary, "utf8"), /Client changelog fixtures failed/);

  const checkSummary = join(directory, "check-summary.md");
  const checkRun = advisoryWrapper({
    CLIENT_CHANGELOG_FIXTURE_FILE: pass,
    CLIENT_CHANGELOG_MANIFEST: join(directory, "missing-manifest.json"),
    GITHUB_STEP_SUMMARY: checkSummary,
    RUNNER_TEMP: directory,
    BASE: "HEAD",
    HEAD: "HEAD",
    EVENT: "local",
  });
  assert.equal(checkRun.status, 0, checkRun.stderr);
  assert.match(checkRun.stdout, /::warning::Client changelog check failed/);
  assert.match(readFileSync(checkSummary, "utf8"), /Client changelog check failed/);
});

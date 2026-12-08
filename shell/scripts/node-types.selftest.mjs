// The Node declaration guard's decisions, without a toolchain: a deliberate
// major mismatch, a mixed-major graph, an empty or unreadable read, a missing
// pin and a wrong pin must each fail, and an aligned graph must pass. The last
// tests run the guard's own entry point with a fake compiler in a disposable
// shell layout, so a compiler failure that stops being forwarded fails here.
// `node --test` runs it as part of `pnpm run check`; Vitest's patterns do not
// pick it up.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { cpSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import { check, listedFiles, nodeTypesDir, versionMajor } from "./node-types.mjs";

const HERE = dirname(fileURLToPath(import.meta.url));
const ROOT = "/repo/shell/node_modules/.pnpm";

/** A directory holding one `@types/node` version. */
function dir(version) {
  return `${ROOT}/@types+node@${version}/node_modules/@types/node`;
}

/** Listed declaration files of one version. */
function files(...versions) {
  return versions.flatMap((version) => [`${dir(version)}/globals.d.ts`, `${dir(version)}/buffer.d.ts`]);
}

/** Reads each directory's version; an unlisted directory throws. */
function readVersions(names) {
  const byDir = new Map(names.map((version) => [dir(version), version]));
  return (path) => {
    const version = byDir.get(path);
    if (version === undefined) throw new Error(`ENOENT: ${path}/package.json`);
    return version;
  };
}

const problemsOf = (args) => check(args).problems.join("\n");

test("aligned declarations pass and report the files", () => {
  const result = check({
    files: [...files("24.19.4"), "/repo/shell/src/main.ts"],
    runtimeVersion: "24.21.0",
    pinnedVersion: "24.19.4",
    readVersion: readVersions(["24.19.4"]),
  });
  assert.deepEqual(result.problems, []);
  assert.equal(result.versions.length, 1);
  assert.equal(result.versions[0].version, "24.19.4");
  assert.equal(result.versions[0].files, 2);
});

test("a loaded transitive major mismatch fails and names both majors", () => {
  const problems = problemsOf({
    files: files("26.6.5"),
    runtimeVersion: "24.21.0",
    pinnedVersion: "24.19.4",
    readVersion: readVersions(["26.6.5"]),
  });
  assert.match(problems, /loaded @types\/node 26\.6\.5 \(major 26, 2 declaration files/);
  assert.match(problems, /Node 24\.21\.0 has major 24/);
});

test("a mixed 24 and 26 graph fails on the stray major", () => {
  const result = check({
    files: [...files("24.19.4"), ...files("26.6.5")],
    runtimeVersion: "24.21.0",
    pinnedVersion: "24.19.4",
    readVersion: readVersions(["24.19.4", "26.6.5"]),
  });
  assert.equal(result.versions.length, 2);
  assert.equal(result.problems.length, 1);
  assert.match(result.problems[0], /loaded @types\/node 26\.6\.5 \(major 26, 2 declaration files/);
});

test("a pin that disagrees with the running Node fails", () => {
  const problems = problemsOf({
    files: files("24.19.4"),
    runtimeVersion: "24.21.0",
    pinnedVersion: "26.6.5",
    readVersion: readVersions(["24.19.4"]),
  });
  assert.match(problems, /pins @types\/node 26\.6\.5 \(major 26\), but Node 24\.21\.0 has major 24/);
  assert.match(problems, /loaded @types\/node 24\.19\.4, not the pinned 26\.6\.5/);
});

test("an empty read fails instead of passing silently", () => {
  const problems = problemsOf({
    files: [],
    runtimeVersion: "24.21.0",
    pinnedVersion: "24.19.4",
    readVersion: readVersions([]),
  });
  assert.match(problems, /tsc listed no files/);
});

test("a read with no @types/node fails instead of passing silently", () => {
  const problems = problemsOf({
    files: ["/repo/shell/src/main.ts"],
    runtimeVersion: "24.21.0",
    pinnedVersion: "24.19.4",
    readVersion: readVersions([]),
  });
  assert.match(problems, /loaded no @types\/node declarations/);
});

test("an unreadable version fails instead of passing silently", () => {
  const problems = problemsOf({
    files: files("24.19.4"),
    runtimeVersion: "24.21.0",
    pinnedVersion: "24.19.4",
    readVersion: () => {
      throw new Error("EACCES: permission denied");
    },
  });
  assert.match(problems, /cannot read the @types\/node version: EACCES/);
});

test("a pin the type check did not load fails", () => {
  const problems = problemsOf({
    files: files("24.19.4"),
    runtimeVersion: "24.21.0",
    pinnedVersion: "24.19.3",
    readVersion: readVersions(["24.19.4"]),
  });
  assert.match(problems, /not the pinned 24\.19\.3/);
});

test("a missing or inexact pin fails", () => {
  const args = { files: files("24.19.4"), runtimeVersion: "24.21.0", readVersion: readVersions(["24.19.4"]) };
  assert.match(problemsOf({ ...args, pinnedVersion: undefined }), /declares no "@types\/node" devDependency/);
  assert.match(problemsOf({ ...args, pinnedVersion: "^24.0.0" }), /not an exact X\.Y\.Z version/);
});

test("listedFiles keeps paths and drops diagnostics", () => {
  const output = [
    "/repo/shell/src/main.ts(3,7): error TS2322: wrong type",
    "",
    "/repo/shell/src/main.ts",
    "/repo/shell/node_modules/.pnpm/@types+node@24.19.4/node_modules/@types/node/globals.d.ts",
    "  /repo/shell/tsconfig.json",
  ].join("\n");
  const listed = listedFiles(output);
  assert.ok(listed.includes("/repo/shell/src/main.ts"));
  assert.ok(
    listed.includes("/repo/shell/node_modules/.pnpm/@types+node@24.19.4/node_modules/@types/node/globals.d.ts"),
  );
  assert.ok(listed.includes("/repo/shell/tsconfig.json"));
  assert.ok(!listed.some((line) => line.includes("error TS")));
});

test("nodeTypesDir reads the pnpm store path, and null elsewhere", () => {
  assert.equal(
    nodeTypesDir("/repo/shell/node_modules/.pnpm/@types+node@24.19.4/node_modules/@types/node/fs.d.ts"),
    dir("24.19.4"),
  );
  assert.equal(nodeTypesDir("/repo/shell/src/main.ts"), null);
  assert.equal(nodeTypesDir("/repo/shell/node_modules/@types/other/index.d.ts"), null);
});

test("versionMajor reads a major, and null for anything else", () => {
  assert.equal(versionMajor("24.21.0"), 24);
  assert.equal(versionMajor("26.6.5"), 26);
  assert.equal(versionMajor("latest"), null);
  assert.equal(versionMajor(undefined), null);
});

/**
 * A disposable shell layout holding the real guard at `scripts/`, a manifest
 * with one exact pin, and a fake compiler at the path the guard runs.
 */
function shellLayout(t, pin) {
  const root = mkdtempSync(join(tmpdir(), "shell-node-types-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  mkdirSync(join(root, "scripts"), { recursive: true });
  cpSync(join(HERE, "node-types.mjs"), join(root, "scripts", "node-types.mjs"));
  writeFileSync(join(root, "package.json"), JSON.stringify({ devDependencies: { "@types/node": pin } }, null, 2));
  mkdirSync(join(root, "node_modules", "typescript", "bin"), { recursive: true });
  return root;
}

/** Writes a fake `tsc` that prints `lines` and exits `code`. */
function fakeCompiler(root, lines, code) {
  writeFileSync(
    join(root, "node_modules", "typescript", "bin", "tsc"),
    `console.log(${JSON.stringify(lines.join("\n"))});\nprocess.exit(${code});\n`,
  );
}

/** Runs the guard's entry point in `root` and returns its result. */
function runGuard(root) {
  return spawnSync(process.execPath, [join(root, "scripts", "node-types.mjs")], { encoding: "utf8" });
}

// The review's mutation: with main()'s compiler-status check made unreachable,
// a type error passed the whole ordinary check. The entry point must forward a
// failing compiler's exit status and its diagnostics, never only its listing.
test("the entry point forwards a compiler failure and its diagnostics", (t) => {
  const root = shellLayout(t, `${versionMajor(process.versions.node)}.0.0`);
  fakeCompiler(root, ["src/main.ts(3,7): error TS2322: Type 'string' is not assignable to type 'number'."], 2);

  const run = runGuard(root);

  assert.equal(run.status, 2, run.stderr);
  assert.match(run.stdout, /error TS2322: Type 'string' is not assignable to type 'number'/);
  assert.match(run.stderr, /the type check failed \(exit 2\); its diagnostics are above/);
});

// The positive half: the same entry point passes only an aligned graph, so the
// failure above cannot be a test that always fails.
test("the entry point passes an aligned graph", (t) => {
  const version = `${versionMajor(process.versions.node)}.0.0`;
  const root = shellLayout(t, version);
  const nodeTypes = join(root, "node_modules", ".pnpm", `@types+node@${version}`, "node_modules", "@types", "node");
  mkdirSync(nodeTypes, { recursive: true });
  writeFileSync(join(nodeTypes, "package.json"), JSON.stringify({ version }));
  writeFileSync(join(nodeTypes, "globals.d.ts"), "declare var present: number;\n");
  mkdirSync(join(root, "src"), { recursive: true });
  writeFileSync(join(root, "src", "main.ts"), "");
  fakeCompiler(root, [join(nodeTypes, "globals.d.ts"), join(root, "src", "main.ts")], 0);

  const run = runGuard(root);

  assert.equal(run.status, 0, run.stderr);
  assert.match(run.stdout, new RegExp(`loaded @types/node ${version.replaceAll(".", "\\.")}: 1 declaration files`));
  assert.match(run.stdout, /every loaded @types\/node major matches/);
});

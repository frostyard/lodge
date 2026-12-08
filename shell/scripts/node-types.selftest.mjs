// The Node declaration guard's decisions, without a toolchain: a deliberate
// major mismatch, an empty or unreadable read, a missing pin and a wrong pin
// must each fail, and an aligned graph must pass. `node --test` runs it as part
// of `pnpm run check`; Vitest's patterns do not pick it up.
import assert from "node:assert/strict";
import test from "node:test";

import { check, listedFiles, nodeTypesDir, versionMajor } from "./node-types.mjs";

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

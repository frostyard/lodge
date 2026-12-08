// The shell's type check must load only the Node declarations of the major the
// CI runtime runs (#137). TypeScript reaches `@types/node` indirectly, through
// Vite's and Vitest's type entries, so a check of `package.json` alone cannot
// see it: pnpm resolves Vite's optional peer to the newest major. This guard
// reads the files `tsc` actually loaded, names every `@types/node` version it
// found, and fails when a major differs from the running Node. It runs the type
// check itself, so a type error still fails with its own diagnostics.
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const EXACT_VERSION = /^\d+\.\d+\.\d+$/;
const ABSOLUTE_PATH = /^(?:\/|[A-Za-z]:[\\/])/;
const SOURCE_FILE = /\.(?:[cm]?[jt]sx?|json)$/;

/** The file paths in `tsc --listFiles` output, without its diagnostics. */
export function listedFiles(output) {
  return output
    .split("\n")
    .map((line) => line.trim())
    .filter((line) => ABSOLUTE_PATH.test(line) && SOURCE_FILE.test(line));
}

/** The `@types/node` directory holding `file`, or null. */
export function nodeTypesDir(file) {
  const parts = file.replaceAll("\\", "/").split("/");
  const at = parts.lastIndexOf("@types");
  if (at === -1 || parts[at + 1] !== "node") return null;
  return parts.slice(0, at + 2).join("/");
}

/** The major of a Node version, or null when it cannot be read. */
export function versionMajor(version) {
  const match = /^(\d+)\.\d+\.\d+/.exec(version ?? "");
  return match === null ? null : Number(match[1]);
}

/**
 * Groups the listed declaration files by the `@types/node` version they come
 * from. `readVersion` reads one directory's version and throws when it cannot,
 * which is a problem rather than an empty read.
 */
export function nodeTypesEvidence(files, readVersion) {
  const counts = new Map();
  for (const file of files) {
    const dir = nodeTypesDir(file);
    if (dir === null) continue;
    counts.set(dir, (counts.get(dir) ?? 0) + 1);
  }

  const versions = new Map();
  const problems = [];
  for (const [dir, count] of counts) {
    let version;
    try {
      version = readVersion(dir);
    } catch (error) {
      problems.push(`${dir}: cannot read the @types/node version: ${error.message}`);
      continue;
    }
    const entry = versions.get(version) ?? { version, files: 0, dirs: [] };
    entry.files += count;
    entry.dirs.push(dir);
    versions.set(version, entry);
  }

  const ordered = [...versions.values()].sort((a, b) => a.version.localeCompare(b.version, "en", { numeric: true }));
  for (const entry of ordered) entry.dirs.sort();
  return { versions: ordered, problems };
}

/**
 * The guard's decision: every loaded `@types/node` major must be the running
 * Node's major and the exact pin in `shell/package.json`, and the evidence must
 * be neither empty nor unreadable.
 */
export function check({ files, runtimeVersion, pinnedVersion, readVersion }) {
  if (files.length === 0) {
    return {
      versions: [],
      problems: ["tsc listed no files, so the guard cannot read the declarations the type check loaded"],
    };
  }

  const { versions, problems } = nodeTypesEvidence(files, readVersion);
  if (versions.length === 0 && problems.length === 0) {
    problems.push("the type check loaded no @types/node declarations, so nothing shows which Node API it accepts");
  }

  const runtimeMajor = versionMajor(runtimeVersion);
  if (runtimeMajor === null) {
    problems.push(`cannot read a major from the running Node version ${JSON.stringify(runtimeVersion)}`);
  }

  for (const entry of versions) {
    const major = versionMajor(entry.version);
    if (major === null) {
      problems.push(
        `${entry.dirs[0]}: cannot read a Node major from @types/node version ${JSON.stringify(entry.version)}`,
      );
      continue;
    }
    if (major !== runtimeMajor) {
      problems.push(
        `the type check loaded @types/node ${entry.version} (major ${major}, ${entry.files} declaration files in ${entry.dirs[0]}), but Node ${runtimeVersion} has major ${runtimeMajor}`,
      );
    }
  }

  switch (true) {
    case pinnedVersion === undefined:
      problems.push(
        'shell/package.json declares no "@types/node" devDependency, so the loaded major has no declared target',
      );
      break;
    case !EXACT_VERSION.test(pinnedVersion):
      problems.push(
        `shell/package.json pins @types/node ${JSON.stringify(pinnedVersion)}, which is not an exact X.Y.Z version`,
      );
      break;
    default: {
      const pinnedMajor = versionMajor(pinnedVersion);
      if (pinnedMajor !== runtimeMajor) {
        problems.push(
          `shell/package.json pins @types/node ${pinnedVersion} (major ${pinnedMajor}), but Node ${runtimeVersion} has major ${runtimeMajor}`,
        );
      }
      if (versions.length > 0 && !versions.some((entry) => entry.version === pinnedVersion)) {
        problems.push(
          `the type check loaded @types/node ${versions.map((entry) => entry.version).join(", ")}, not the pinned ${pinnedVersion}`,
        );
      }
    }
  }

  return { versions, problems };
}

function main() {
  const shellDir = resolve(dirname(fileURLToPath(import.meta.url)), "..");
  const manifest = JSON.parse(readFileSync(join(shellDir, "package.json"), "utf8"));
  const pinnedVersion = manifest.devDependencies?.["@types/node"];
  const readVersion = (dir) => JSON.parse(readFileSync(join(dir, "package.json"), "utf8")).version;

  const result = spawnSync(
    process.execPath,
    [join(shellDir, "node_modules", "typescript", "bin", "tsc"), "--noEmit", "--listFiles"],
    {
      cwd: shellDir,
      encoding: "utf8",
      maxBuffer: 64 * 1024 * 1024,
    },
  );
  if (result.error) {
    console.error(`node-types: cannot run the type check: ${result.error.message}`);
    return 1;
  }
  if (result.status !== 0) {
    process.stdout.write(`${result.stdout ?? ""}${result.stderr ?? ""}`);
    console.error(`node-types: the type check failed (exit ${result.status}); its diagnostics are above`);
    return result.status ?? 1;
  }

  const { versions, problems } = check({
    files: listedFiles(`${result.stdout ?? ""}${result.stderr ?? ""}`),
    runtimeVersion: process.versions.node,
    pinnedVersion,
    readVersion,
  });

  for (const entry of versions) {
    console.log(
      `node-types: loaded @types/node ${entry.version}: ${entry.files} declaration files in ${entry.dirs.join(", ")}`,
    );
  }

  if (problems.length > 0) {
    for (const problem of problems) console.error(`node-types: ${problem}`);
    console.error(
      `node-types: the shell type check must load only Node ${process.versions.node} declarations (pinned ${pinnedVersion})`,
    );
    return 1;
  }

  console.log(
    `node-types: every loaded @types/node major matches Node ${process.versions.node} and the pinned ${pinnedVersion}`,
  );
  return 0;
}

if (process.argv[1] !== undefined && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  process.exitCode = main();
}

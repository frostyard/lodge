// Flow-level guards: the real positive flow and negative control, driven
// with a fake browser and captured forwarder lines. No browser and no lodge.
//
//   node --test dev/extension-e2e/runner/flow.test.mjs
//
// A held-permission run must fail when the browser blocks registration, and
// must check the wire (no OPTIONS, exactly 1 POST /oauth/register) whatever
// the register answer was. The negative control keeps blocking as its
// expected answer.

import assert from "node:assert/strict";
import { test } from "node:test";
import { runFlow, runNegative, turns } from "./flow.mjs";

const NOW = 1_800_000_000_000;
const ORIGIN = "http://127.0.0.1:8600";
const NS_PER_MS = 1_000_000n;
const BASE_NS = BigInt(NOW) * NS_PER_MS;

// at is a forwarder nanosecond stamp, offset in nanoseconds from NOW.
function at(ns) {
	return (BASE_NS + BigInt(ns)).toString();
}

function line(overrides = {}) {
	return {
		time: "2026-12-03T00:00:00.000000000Z",
		time_ns: at(500_000),
		target: "127.0.0.1:8600",
		method: "POST",
		path: "/oauth/register",
		host: "127.0.0.1:8600",
		origin: "chrome-extension://fake",
		sec_fetch_site: "none",
		status: 403,
		...overrides,
	};
}

class FakeDriver {
	name = "fake-browser";
	permissionNote = "fake: the host permission is held";
	negativeNote = "fake: fresh profile, no grant";
	extensionOrigin = "chrome-extension://fake";

	constructor({ granted, register }) {
		this.granted = granted;
		this.register = register;
	}

	async eval(expression) {
		if (expression.includes(".prime(")) return true;
		if (expression.includes(".grant()")) return { state: "done", granted: true };
		if (expression.includes('"address"')) return { ok: true, pattern: "http://127.0.0.1/*" };
		if (expression.includes('"permission"')) {
			return { ok: true, pattern: "http://127.0.0.1/*", granted: this.granted };
		}
		if (expression.includes('"register"')) return this.register;
		throw new Error(`unexpected evaluate: ${expression}`);
	}

	async click() {}
}

async function drive({ kind = "positive", granted = true, register, entries }) {
	const failures = [];
	const driver = new FakeDriver({ granted, register });
	const base = { driver, origin: ORIGIN, readEntries: () => entries, now: () => NOW, fail: (t) => failures.push(t) };
	const run = kind === "negative" ? await runNegative(base) : await runFlow({ ...base, grant: true });
	return { run, failures };
}

const blocked = { ok: false, blocked: true, status: 0, message: "Failed to fetch" };
const refused = { ok: false, status: 403, message: "browsers may not call lodge's OAuth routes" };

test("positive: a refused OPTIONS then a blocked registration fails", async () => {
	const { run, failures } = await drive({
		register: blocked,
		entries: [line({ method: "OPTIONS", status: 403 })],
	});
	assert.ok(failures.some((f) => /blocked \/oauth\/register/.test(f)), `want a blocked failure, got ${JSON.stringify(failures)}`);
	assert.ok(failures.some((f) => /OPTIONS request\(s\)/.test(f)), `want the ADR-0026 stop, got ${JSON.stringify(failures)}`);
	assert.ok(failures.some((f) => /0 POST \/oauth\/register/.test(f)), `want the wire count failure, got ${JSON.stringify(failures)}`);
	assert.equal(run.adrStop, true);
	assert.equal(run.optionsRegister, 1);
	assert.equal(run.registerPosts, 0);
});

test("positive: a blocked registration with no OPTIONS still fails", async () => {
	const { run, failures } = await drive({ register: blocked, entries: [] });
	assert.ok(failures.some((f) => /blocked \/oauth\/register/.test(f)), `want a blocked failure, got ${JSON.stringify(failures)}`);
	assert.ok(failures.some((f) => /0 POST \/oauth\/register/.test(f)), `want the wire count failure, got ${JSON.stringify(failures)}`);
	assert.equal(run.adrStop, undefined);
	assert.equal(run.registerPosts, 0);
});

test("positive: the exact 403 with 1 POST and no OPTIONS passes", async () => {
	const { run, failures } = await drive({ register: refused, entries: [line()] });
	assert.deepEqual(failures, []);
	assert.equal(run.register.state, "refused");
	assert.equal(run.register.httpStatus, 403);
	assert.equal(run.registerPosts, 1);
	assert.equal(run.options, 0);
});

test("positive: an OPTIONS beside the exact 403 stops the run", async () => {
	const { run, failures } = await drive({
		register: refused,
		entries: [line(), line({ method: "OPTIONS", status: 403, time_ns: at(600_000) })],
	});
	assert.ok(failures.some((f) => /OPTIONS request\(s\)/.test(f)));
	assert.equal(run.adrStop, true);
});

test("negative control: a blocked registration after a refused OPTIONS passes", async () => {
	const { run, failures } = await drive({
		kind: "negative",
		granted: false,
		register: blocked,
		entries: [line({ method: "OPTIONS", status: 403 })],
	});
	assert.deepEqual(failures, []);
	assert.equal(run.register.state, "blocked");
	assert.equal(run.registerPosts, 0);
	assert.equal(run.optionsRegister, 1);
});

test("negative control: a POST that reached lodge fails", async () => {
	const { run, failures } = await drive({
		kind: "negative",
		granted: false,
		register: blocked,
		entries: [line()],
	});
	assert.ok(failures.some((f) => /reached lodge without a host permission/.test(f)));
	assert.equal(run.registerPosts, 1);
});

test("wire window: the final millisecond is included, exclusively its next", () => {
	const got = turns(
		[
			line({ time_ns: at(-1), status: 401 }),
			line({ time_ns: at(0), status: 402 }),
			line({ time_ns: at(NS_PER_MS - 1n), status: 403 }),
			line({ time_ns: at(NS_PER_MS), status: 404 }),
		],
		ORIGIN,
		NOW,
		NOW,
	);
	assert.deepEqual(
		got.map((e) => e.status),
		[402, 403],
		"the window must start at this millisecond and end before the next one",
	);
});

test("wire window: requests are ordered by the forwarder's nanoseconds", () => {
	const got = turns(
		[
			line({ time_ns: at(300_000), status: 3 }),
			line({ time_ns: at(100_000), status: 1 }),
			line({ time_ns: at(200_000), status: 2 }),
		],
		ORIGIN,
		NOW,
		NOW,
	);
	assert.deepEqual(
		got.map((e) => e.status),
		[1, 2, 3],
	);
});

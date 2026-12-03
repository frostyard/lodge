// The browser checks' flow: the positive run, the negative control, and the
// wire checks over the forwarder's log. It is 1 module so flow.test.mjs can
// drive the real path with a fake browser and captured wire input, without a
// browser or a real lodge.
//
// The P1-S2 positive flow requires HTTP 201 and every checked stage through
// revoke on each held-permission run. HTTP 403 with the refusal message is
// still classified and reported as a refusal, but it fails the positive run:
// unchanged lodge is P1-S1's baseline, kept at its committed revision, not a
// P1-S2 pass. A blocked request or a missing answer is a failure too, and the
// wire counts are checked whatever the register verdict was, so a blocked
// register cannot hide an OPTIONS request or a missing POST.

import { classifyRegister } from "./register.mjs";

export const STAGES = [
	"address",
	"permission",
	"register",
	"signin",
	"initialize",
	"tools",
	"access",
	"tools-after-approval",
	"call",
	"refresh",
	"revoke",
];

// pathname is the request path of 1 forwarder entry, without its query.
export function pathname(entry) {
	try {
		return new URL(entry.path ?? "", "http://forwarder").pathname;
	} catch {
		return "";
	}
}

// turns reads the forwarder entries in [fromMs, toMs]: the window starts at
// fromMs and ends exclusively at the next millisecond, so an event in the
// final millisecond (its nanoseconds included) is not dropped. The
// comparison is in BigInt over the forwarder's decimal nanosecond string, so
// no timestamp is rounded and order is exact. Entries are returned in log
// order.
export function turns(entries, origin, fromMs, toMs) {
	const target = new URL(origin).host;
	const fromNS = BigInt(fromMs) * 1_000_000n;
	const nextNS = (BigInt(toMs) + 1n) * 1_000_000n;
	return entries
		.filter((e) => e.target === target && BigInt(e.time_ns) >= fromNS && BigInt(e.time_ns) < nextNS)
		.sort((a, b) => (BigInt(a.time_ns) < BigInt(b.time_ns) ? -1 : BigInt(a.time_ns) > BigInt(b.time_ns) ? 1 : 0));
}

function rows(entries) {
	return entries.map((e) => ({
		method: e.method,
		path: e.path,
		origin: e.origin ?? "",
		secFetchSite: e.sec_fetch_site ?? "",
		status: e.status ?? 0,
	}));
}

function newRun(driver, origin, kind) {
	return {
		kind,
		origin,
		extensionOrigin: driver.extensionOrigin,
		runtimeUUID: driver.runtimeUUID,
		stages: [],
		requests: [],
		options: 0,
		optionsRegister: 0,
		registerPosts: 0,
		permission: {},
		register: {},
		pass: true,
	};
}

// finishRun windows the forwarder log and records the wire counts by method
// and exact path.
export function finishRun(run, entries, startedMs, endedMs) {
	const window = turns(entries, run.origin, startedMs, endedMs);
	run.requests = rows(window);
	run.options = window.filter((e) => e.method === "OPTIONS").length;
	run.optionsRegister = window.filter((e) => e.method === "OPTIONS" && pathname(e) === "/oauth/register").length;
	run.registerPosts = window.filter((e) => e.method === "POST" && pathname(e) === "/oauth/register").length;
	return run;
}

// checkPositiveWire checks what reached lodge in a positive run: no OPTIONS
// (ADR-0026 stops if 1 appears) and exactly 1 POST /oauth/register. It runs
// whatever the register verdict was, so a blocked or failed register cannot
// skip it.
export function checkPositiveWire(run, fail) {
	if (run.options > 0) {
		fail(
			`${run.browser} ${run.origin}: ${run.options} OPTIONS request(s) with the host permission granted; ADR-0026 stops here`,
		);
		run.adrStop = true;
	}
	if (run.registerPosts !== 1) {
		fail(
			`${run.browser} ${run.origin}: ${run.registerPosts} POST /oauth/register requests reached lodge with the host permission held, want 1`,
		);
	}
	return run;
}

async function waitOutcome(driver, id, what) {
	const start = Date.now();
	for (;;) {
		const out = await driver.eval(`window.e2e.outcome(${id})`);
		if (out.done) return out;
		if (Date.now() - start > 120_000) throw new Error(`timeout waiting for ${what}`);
		await new Promise((r) => setTimeout(r, 200));
	}
}

// runFlow drives the extension at 1 lodge address with the host permission
// held, and records what was reached.
export async function runFlow({
	driver,
	origin,
	grant,
	readEntries,
	now,
	fail,
	approvalDelayMs = 0,
	sleep = (ms) => new Promise((r) => setTimeout(r, ms)),
}) {
	const started = now();
	const run = newRun(driver, origin, "positive");
	run.browser = driver.name;
	const reached = new Set();
	// stage records the pipeline's own state; the HTTP status is kept
	// beside it, never in place of it.
	const stage = (name, state, detail = {}) => {
		run.stages.push({ stage: name, state, ...detail });
		if (state === "done" || state === "refused" || state === "success") reached.add(name);
	};

	const addr = await driver.eval(`window.e2e.run("address", { origin: ${JSON.stringify(origin)} })`);
	if (!addr.ok) {
		fail(`${driver.name} ${origin}: address refused: ${addr.message}`);
		run.pass = false;
		finishRun(run, readEntries(), started, now());
		return checkPositiveWire(run, fail);
	}
	stage("address", "done", { pattern: addr.pattern });

	if (grant) {
		await driver.eval(`window.e2e.prime(${JSON.stringify(origin)})`);
		await driver.click("#connect");
		const got = await (async () => {
			const start = Date.now();
			for (;;) {
				const g = await driver.eval("window.e2e.grant()");
				if (g.state === "done") return g;
				if (Date.now() - start > 60_000) return { state: "done", error: "timeout" };
				await new Promise((r) => setTimeout(r, 100));
			}
		})();
		run.permission.asked = true;
		run.permission.how = driver.permissionNote;
		run.permission.requested = true;
		run.permission.requestResult = got.granted === true;
		if (got.error) run.permission.error = got.error;
		if (got.granted !== true) fail(`${driver.name} ${origin}: the browser did not grant the host permission: ${got.error ?? ""}`);
	}

	const perm = await driver.eval('window.e2e.run("permission")');
	run.permission.pattern = perm.pattern;
	run.permission.contains = perm.granted === true;
	if (perm.granted !== true) {
		fail(`${driver.name} ${origin}: permissions.contains is false for ${perm.pattern}`);
		run.pass = false;
	}
	stage("permission", "done", { pattern: perm.pattern, contains: perm.granted === true });

	const reg = await driver.eval('window.e2e.run("register")');
	const verdict = classifyRegister(reg);
	run.register = {
		state: verdict.state,
		httpStatus: verdict.httpStatus,
		message: reg.message,
		clientId: reg.clientId,
	};
	stage("register", verdict.state, {
		httpStatus: verdict.httpStatus,
		...(verdict.state === "success" ? { clientId: reg.clientId, redirectUri: reg.redirectUri } : {}),
		...(verdict.why ? { why: verdict.why } : {}),
	});

	// P1-S2's positive run requires a registration. The exact 403 is a
	// refusal, reported as one, and a failure here: on unchanged lodge this
	// is P1-S1's baseline, not a P1-S2 pass. The browser blocking the
	// request, or no answer, is a failure even though the harness held the
	// permission.
	if (verdict.state === "blocked") {
		fail(
			`${driver.name} ${origin}: the browser blocked /oauth/register although the host permission ${perm.pattern} is held: ${verdict.why ?? ""}`,
		);
		run.pass = false;
	} else if (verdict.state === "refused") {
		fail(
			`${driver.name} ${origin}: /oauth/register was refused with the P1-S1 403; P1-S2 requires a 201 registration for every held-permission run`,
		);
		run.pass = false;
	} else if (verdict.state !== "success") {
		fail(`${driver.name} ${origin}: register: ${verdict.why}`);
		run.pass = false;
	}

	if (verdict.state === "success") {
		// The sign-in: the background opens the web-auth flow, and the
		// runner approves lodge's consent page in that window.
		const signin = await driver.eval('window.e2e.start("signin")');
		await driver.approveConsent();
		const signed = await waitOutcome(driver, signin, "the sign-in");
		stage("signin", signed.ok ? "done" : "failed", signed.ok ? { scope: signed.scope } : { message: signed.message });
		if (!signed.ok) fail(`${driver.name} ${origin}: sign-in failed: ${signed.message}`);

		if (signed.ok) {
			const init = await driver.eval('window.e2e.run("initialize")');
			stage("initialize", init.ok ? "done" : "failed", init.ok ? { server: init.server } : { message: init.message });
			if (!init.ok) fail(`${driver.name} ${origin}: MCP initialize failed: ${init.message}`);

			const before = await driver.eval('window.e2e.run("tools")');
			stage("tools", before.ok ? "done" : "failed", { tools: before.tools ?? [] });
			if (!before.ok) fail(`${driver.name} ${origin}: tools/list failed: ${before.message}`);

			const access = await driver.eval('window.e2e.start("access")');
			// The admin may approve long after the request: wait that long,
			// then let approveConsent return only once the decision is
			// answered. The tools list is refreshed after that, never on the
			// click alone (#126 item 1).
			const delayedMs = approvalDelayMs;
			if (delayedMs > 0) await sleep(delayedMs);
			const decisionUrl = await driver.approveConsent();
			const asked = await waitOutcome(driver, access, "the access request");
			run.approval = { delayedMs, decisionUrl };
			stage(
				"access",
				asked.ok ? "done" : "failed",
				asked.ok
					? { request: asked.request, delayedMs, decisionUrl }
					: { message: asked.message, delayedMs, decisionUrl },
			);
			if (!asked.ok) fail(`${driver.name} ${origin}: request_access failed: ${asked.message}`);

			const after = await driver.eval('window.e2e.run("tools")');
			const names = after.tools ?? [];
			stage("tools-after-approval", names.includes("notelite_list_notes") ? "done" : "failed", {
				tools: names,
				detail: `notelite_list_notes listed: ${names.includes("notelite_list_notes")}`,
			});
			if (!names.includes("notelite_list_notes")) {
				fail(`${driver.name} ${origin}: notelite_list_notes is not listed after the approval: ${JSON.stringify(names)}`);
			}

			const call = await driver.eval(
				`window.e2e.run("call", { name: "notelite_list_notes", args: { folder: "/" } })`,
			);
			stage("call", call.ok ? "done" : "failed", { tool: call.tool, status: call.status, text: call.text });
			if (!call.ok) fail(`${driver.name} ${origin}: notelite_list_notes failed: ${call.text}`);

			const refreshed = await driver.eval('window.e2e.run("refresh")');
			stage("refresh", refreshed.ok ? "done" : "failed", { status: refreshed.status, message: refreshed.message });
			if (!refreshed.ok) fail(`${driver.name} ${origin}: refresh failed: ${refreshed.message}`);

			const revoked = await driver.eval('window.e2e.run("revoke")');
			stage("revoke", revoked.ok ? "done" : "failed", { status: revoked.status, message: revoked.message });
			if (!revoked.ok) fail(`${driver.name} ${origin}: revoke failed: ${revoked.message}`);
		}
	}

	// Every stage not reached is named as unexercised.
	for (const name of STAGES) {
		if (!reached.has(name)) {
			run.stages.push({ stage: name, state: "unexercised", why: "the flow stopped before this stage" });
		}
	}

	// P1-S2's positive run must complete every checked stage through revoke,
	// not only reach a verdict at register: a run that stopped early cannot
	// pass on the wire counts alone.
	const required = STAGES.slice(STAGES.indexOf("register"));
	const unfinished = required.filter((name) => {
		const got = run.stages.findLast((s) => s.stage === name);
		return !got || (got.state !== "done" && got.state !== "success");
	});
	if (unfinished.length > 0) {
		fail(`${driver.name} ${origin}: P1-S2 requires every stage through revoke; not completed: ${unfinished.join(", ")}`);
		run.pass = false;
	}

	finishRun(run, readEntries(), started, now());
	return checkPositiveWire(run, fail);
}

// runNegative is the control: the same POST with no host permission. The
// browser's own answer is the evidence: a preflight OPTIONS that lodge
// refuses, and no POST sent. Blocking is the expected answer here, and the
// only one.
export async function runNegative({ driver, origin, readEntries, now, fail }) {
	const started = now();
	const run = newRun(driver, origin, "negative");
	run.browser = driver.name;
	const stage = (name, state, detail = {}) => run.stages.push({ stage: name, state, ...detail });

	const addr = await driver.eval(`window.e2e.run("address", { origin: ${JSON.stringify(origin)} })`);
	stage("address", addr.ok ? "done" : "failed", addr.ok ? { pattern: addr.pattern } : { message: addr.message });

	const perm = await driver.eval('window.e2e.run("permission")');
	run.permission = {
		asked: false,
		how: driver.negativeNote,
		pattern: perm.pattern,
		contains: perm.granted === true,
	};
	if (perm.granted !== false) {
		fail(`${driver.name} ${origin}: the negative control holds the host permission ${perm.pattern}`);
		run.pass = false;
	}
	stage("permission", perm.granted === false ? "done" : "failed", { pattern: perm.pattern, contains: perm.granted === true });

	const reg = await driver.eval('window.e2e.run("register", { requirePermission: false })');
	const verdict = classifyRegister(reg);
	run.register = {
		state: verdict.state,
		httpStatus: verdict.httpStatus,
		message: reg.message,
	};
	stage("register", verdict.state, {
		httpStatus: verdict.httpStatus,
		...(verdict.why ? { why: verdict.why } : {}),
	});

	finishRun(run, readEntries(), started, now());
	if (verdict.state !== "blocked") {
		fail(`${driver.name} ${origin}: the negative control got ${verdict.state} (HTTP ${verdict.httpStatus}), want the browser to block it: ${verdict.why ?? ""}`);
		run.pass = false;
	}
	if (run.registerPosts > 0) {
		fail(`${driver.name} ${origin}: ${run.registerPosts} POST /oauth/register request(s) reached lodge without a host permission`);
		run.pass = false;
	}
	if (run.optionsRegister === 0) {
		run.stages.push({ stage: "preflight", state: "none", why: "the browser blocked the request before any OPTIONS" });
	}
	return run;
}

// Runs the browser-extension checks' P1-S1 flow in headless Chromium and
// Firefox ESR, and writes the report (docs/plans/0002-browser-extension.md
// in frostyard/frostmarks, P1-S1).
//
// The harness extension does the design's setup through the real lodge
// development build. On unchanged main it stops at POST /oauth/register,
// which lodge refuses with 403 "browsers may not call lodge's OAuth
// routes"; the later steps exist and are reported as unexercised. If lodge
// admits the extension's origin, the flow goes on through the sign-in, the
// access request, the tools, a call and revoke.
//
// Each browser runs twice:
//   - positive: the host permission is held, permissions.contains is
//     asserted true, and the same POST must be refused with the exact 403
//     refusal and no OPTIONS (an OPTIONS with the permission held stops
//     ADR-0026);
//   - negative control: a fresh profile and an extension install that holds
//     no host permission, permissions.contains is asserted false, and the
//     same POST shows what the browser itself does: a preflight OPTIONS
//     that lodge refuses, and no POST sent.
//
// register.mjs decides what a register answer means, and guards.test.mjs
// checks that rule without a browser. It fails visibly on an unexpected
// status or message, a missing host permission, an OPTIONS request in a
// positive run, or a POST the browser sends without the permission.

import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { ChromiumDriver } from "./chromium.mjs";
import { FirefoxDriver } from "./firefox.mjs";
import { classifyRegister } from "./register.mjs";

const STAGES = [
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

const env = process.env;
const origins = (env.LODGE_ORIGINS ?? "http://127.0.0.1:8600,http://127.0.0.1:8610").split(",");
const forwarderLog = env.FORWARDER_LOG;
const reportDir = env.REPORT_DIR ?? ".";
const extensionDirs = {
	"chromium-positive": env.EXTENSION_CHROMIUM ?? "../extension-chromium",
	"chromium-negative": env.EXTENSION_CHROMIUM_NOGRANT ?? "../extension-chromium-nogrant",
	"firefox-positive": env.EXTENSION_FIREFOX ?? "../extension-firefox",
	"firefox-negative": env.EXTENSION_FIREFOX ?? "../extension-firefox",
};
const proxy = env.FORWARDER_ADDR ?? "http://127.0.0.1:8608";

const failures = [];
const fail = (text) => {
	failures.push(text);
	console.error(`extension-e2e: FAIL: ${text}`);
};
const step = (text) => console.log(`extension-e2e: ${text}`);

// pathname is the request path of 1 forwarder entry, without its query.
function pathname(entry) {
	try {
		return new URL(entry.path ?? "", "http://forwarder").pathname;
	} catch {
		return "";
	}
}

// turns reads the forwarder's JSON lines in [from, to] (Unix milliseconds)
// for one origin, in log order. It windows on the forwarder's Unix
// nanoseconds, so a trimmed Go timestamp cannot misorder 2 requests.
function turns(origin, from, to) {
	if (!forwarderLog) return [];
	const target = new URL(origin).host;
	const fromNS = from * 1e6;
	const toNS = to * 1e6;
	return readFileSync(forwarderLog, "utf8")
		.split("\n")
		.filter(Boolean)
		.map((line) => JSON.parse(line))
		.filter((e) => e.target === target && e.time_ns >= fromNS && e.time_ns <= toNS)
		.sort((a, b) => a.time_ns - b.time_ns);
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

async function waitOutcome(driver, id, what) {
	const start = Date.now();
	for (;;) {
		const out = await driver.eval(`window.e2e.outcome(${id})`);
		if (out.done) return out;
		if (Date.now() - start > 120_000) throw new Error(`timeout waiting for ${what}`);
		await new Promise((r) => setTimeout(r, 200));
	}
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
		registerPosts: 0,
		registerOptions: 0,
		permission: {},
		register: {},
		pass: true,
	};
}

// finishRun windows the forwarder log and records the counts by method and
// the exact /oauth/register path.
function finishRun(run, started) {
	const entries = turns(run.origin, started, Date.now());
	run.requests = rows(entries);
	run.options = entries.filter((e) => e.method === "OPTIONS").length;
	run.registerPosts = entries.filter((e) => e.method === "POST" && pathname(e) === "/oauth/register").length;
	run.registerOptions = entries.filter((e) => e.method === "OPTIONS" && pathname(e) === "/oauth/register").length;
	return run;
}

// runFlow drives the extension at 1 lodge address with the host permission
// held, and records what was reached.
async function runFlow(driver, origin, { grant }) {
	const started = Date.now();
	const run = newRun(driver, origin, "positive");
	const reached = new Set();
	// stage records the pipeline's own state; the HTTP status is kept
	// beside it, never in place of it.
	const stage = (name, state, detail = {}) => {
		run.stages.push({ stage: name, state, ...detail });
		if (state === "done" || state === "refused") reached.add(name);
	};

	const addr = await driver.eval(`window.e2e.run("address", { origin: ${JSON.stringify(origin)} })`);
	if (!addr.ok) {
		fail(`${driver.name} ${origin}: address refused: ${addr.message}`);
		run.pass = false;
		return finishRun(run, started);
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
	if (verdict.state === "failure") {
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
			await driver.approveConsent();
			const asked = await waitOutcome(driver, access, "the access request");
			stage("access", asked.ok ? "done" : "failed", asked.ok ? { request: asked.request } : { message: asked.message });
			if (!asked.ok) fail(`${driver.name} ${origin}: request_access failed: ${asked.message}`);

			const after = await driver.eval('window.e2e.run("tools")');
			const names = after.tools ?? [];
			stage("tools-after-approval", names.includes("notelite_list_notes") ? "done" : "failed", { tools: names });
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
			run.stages.push({ stage: name, state: "unexercised", why: "the flow stopped at register" });
		}
	}

	finishRun(run, started);
	if (reached.has("register")) {
		if (run.options > 0) {
			fail(`${driver.name} ${origin}: ${run.options} OPTIONS request(s) with the host permission granted; ADR-0026 stops here`);
		}
		if (run.registerPosts !== 1) {
			fail(`${driver.name} ${origin}: ${run.registerPosts} POST /oauth/register requests reached lodge with the host permission held, want 1`);
		}
	}
	return run;
}

// runNegative is the control: the same POST with no host permission. The
// browser's own answer is the evidence: a preflight OPTIONS that lodge
// refuses, and no POST sent.
async function runNegative(driver, origin) {
	const started = Date.now();
	const run = newRun(driver, origin, "negative");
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

	finishRun(run, started);
	// The only expected answer here is the browser blocking the request: no
	// POST reaches lodge, so lodge's 403 refusal cannot appear either.
	if (verdict.state !== "blocked") {
		fail(`${driver.name} ${origin}: the negative control got ${verdict.state} (HTTP ${verdict.httpStatus}), want the browser to block it: ${verdict.why ?? ""}`);
		run.pass = false;
	}
	if (run.registerPosts > 0) {
		fail(`${driver.name} ${origin}: ${run.registerPosts} POST /oauth/register request(s) reached lodge without a host permission`);
		run.pass = false;
	}
	if (run.registerOptions === 0) {
		run.stages.push({ stage: "preflight", state: "none", why: "the browser blocked the request before any OPTIONS" });
	}
	return run;
}

async function runInstance(kind, driver) {
	const report = {
		name: driver.name,
		kind,
		extensionOrigin: driver.extensionOrigin,
		runtimeUUID: driver.runtimeUUID,
		runs: [],
	};
	try {
		await driver.start();
		report.version = driver.version;
		report.extension = driver.extension;
		step(`${driver.name} ${kind} ${driver.version} started`);
		await driver.harness();
		report.extensionOrigin = driver.extensionOrigin;
		report.runtimeUUID = driver.runtimeUUID;
		if (kind === "positive") {
			let granted = false;
			for (const [i, origin] of origins.entries()) {
				const run = await runFlow(driver, origin, { grant: i === 0 && !granted });
				granted = granted || run.permission.contains === true;
				report.runs.push(run);
			}
		} else {
			report.runs.push(await runNegative(driver, origins[0]));
		}
	} catch (err) {
		report.error = String(err?.message ?? err);
		fail(`${driver.name} ${kind}: ${report.error}`);
	} finally {
		await driver.stop().catch(() => {});
	}
	return report;
}

function markdown(report) {
	const lines = [];
	lines.push("# Browser-extension checks: P1-S1");
	lines.push("");
	lines.push(`- lodge base: ${env.LODGE_BASE ?? "unknown"}`);
	lines.push(`- lodge head: ${env.LODGE_HEAD ?? "unknown"}`);
	lines.push(`- forwarder: ${proxy} (the browsers' proxy; it rewrites no header)`);
	lines.push("");
	for (const b of report.browsers) {
		lines.push(`## ${b.name} ${b.version ?? ""} — ${b.kind}`);
		if (b.extensionOrigin) lines.push(`- extension origin: ${b.extensionOrigin}`);
		if (b.runtimeUUID) lines.push(`- Firefox runtime extension UUID: ${b.runtimeUUID}`);
		if (b.error) lines.push(`- error: ${b.error}`);
		for (const run of b.runs) {
			lines.push("");
			lines.push(`### ${run.origin}`);
			if (run.extensionOrigin) lines.push(`- extension origin: ${run.extensionOrigin}`);
			if (run.runtimeUUID) lines.push(`- Firefox runtime extension UUID: ${run.runtimeUUID}`);
			lines.push(
				`- host permission: asked=${Boolean(run.permission.asked)} (${run.permission.how ?? "not asked"}), ` +
					`pattern=${run.permission.pattern ?? ""}, permissions.contains=${run.permission.contains}`,
			);
			lines.push(
				`- register: ${run.register.state} (HTTP ${run.register.httpStatus ?? 0}) ` +
					`message=${JSON.stringify(run.register.message ?? "")}`,
			);
			lines.push(
				`- OPTIONS requests: ${run.options} (${run.registerOptions} on /oauth/register); ` +
					`POST /oauth/register requests reaching lodge: ${run.registerPosts}`,
			);
			lines.push("");
			lines.push("| method | path | Origin | Sec-Fetch-Site | status |");
			lines.push("| --- | --- | --- | --- | --- |");
			for (const r of run.requests) {
				lines.push(`| ${r.method} | ${r.path} | ${r.origin || "—"} | ${r.secFetchSite || "—"} | ${r.status} |`);
			}
			lines.push("");
			lines.push("| stage | state | detail |");
			lines.push("| --- | --- | --- |");
			for (const s of run.stages) {
				const detail = s.why ?? s.message ?? "";
				const http = s.httpStatus !== undefined ? `HTTP ${s.httpStatus}` : "";
				lines.push(`| ${s.stage} | ${s.state} | ${[http, detail].filter(Boolean).join("; ")} |`);
			}
		}
	}
	lines.push("");
	lines.push(failures.length === 0 ? "Result: pass" : `Result: FAIL (${failures.length})`);
	return lines.join("\n") + "\n";
}

async function main() {
	const report = {
		generated: new Date().toISOString(),
		base: env.LODGE_BASE,
		head: env.LODGE_HEAD,
		proxy,
		browsers: [],
	};
	const instances = [
		["positive", new ChromiumDriver({ executable: env.CHROMIUM ?? "chromium", extensionDir: extensionDirs["chromium-positive"], proxy })],
		["negative", new ChromiumDriver({ executable: env.CHROMIUM ?? "chromium", extensionDir: extensionDirs["chromium-negative"], proxy })],
		["positive", new FirefoxDriver({ executable: env.FIREFOX ?? "firefox-esr", extensionDir: extensionDirs["firefox-positive"], proxy, port: Number(env.FIREFOX_PORT ?? 9222) })],
		["negative", new FirefoxDriver({ executable: env.FIREFOX ?? "firefox-esr", extensionDir: extensionDirs["firefox-negative"], proxy, port: Number((env.FIREFOX_PORT ?? 9222) + 1) })],
	];
	for (const [kind, driver] of instances) {
		if (kind === "negative") driver.negativeNote = "fresh profile and a no-grant install; no permissions.request is made";
		report.browsers.push(await runInstance(kind, driver));
	}
	report.pass = failures.length === 0;
	report.failures = failures;
	mkdirSync(reportDir, { recursive: true });
	writeFileSync(join(reportDir, "report.json"), JSON.stringify(report, null, 2) + "\n");
	writeFileSync(join(reportDir, "report.md"), markdown(report));
	console.log("");
	console.log(markdown(report));
	if (!report.pass) {
		console.error(`extension-e2e: ${failures.length} failure(s)`);
		process.exit(1);
	}
}

await main();

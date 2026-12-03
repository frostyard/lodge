// Runs the browser-extension checks' P1-S1 flow in headless Chromium and
// Firefox ESR, and writes the report (docs/plans/0002-browser-extension.md
// in frostyard/frostmarks, P1-S1).
//
// The harness extension does the design's setup through the real lodge
// development build. A positive run requires 201 at POST /oauth/register and
// every checked stage through revoke; unchanged lodge's 403 is reported as a
// refusal and fails the run. P1-S1's baseline run is kept at that step's
// committed revision.
//
// Each browser runs twice: a positive run that holds the host permission
// (201, every stage through revoke, no OPTIONS, exactly 1 POST on the wire),
// and a negative control with no host permission (the browser blocks the
// POST after a refused preflight). flow.mjs holds both, register.mjs decides what
// a register answer means, and the guards under runner/ check the rules
// without a browser.

import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { ChromiumDriver } from "./chromium.mjs";
import { FirefoxDriver } from "./firefox.mjs";
import { runFlow, runNegative } from "./flow.mjs";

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
// The admin's approval of the access request comes after a delay, so a run
// proves the tools list waits for the decision, not for a fast click.
const approvalDelayMs = Number(env.E2E_APPROVAL_DELAY_MS ?? 3000);

const failures = [];
const fail = (text) => {
	failures.push(text);
	console.error(`extension-e2e: FAIL: ${text}`);
};
const step = (text) => console.log(`extension-e2e: ${text}`);

// readEntries parses the forwarder's JSON lines; flow.mjs windows them.
function readEntries() {
	if (!forwarderLog) return [];
	return readFileSync(forwarderLog, "utf8")
		.split("\n")
		.filter(Boolean)
		.map((line) => JSON.parse(line));
}

const now = () => Date.now();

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
		let granted = false;
		if (kind === "positive") {
			for (const [i, origin] of origins.entries()) {
				const run = await runFlow({
					driver,
					origin,
					grant: i === 0 && !granted,
					readEntries,
					now,
					fail,
					approvalDelayMs,
				});
				granted = granted || run.permission.contains === true;
				report.runs.push(run);
			}
		} else {
			report.runs.push(await runNegative({ driver, origin: origins[0], readEntries, now, fail }));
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
	lines.push("# Browser-extension checks: extension origins (P1-S2)");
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
				`- OPTIONS requests: ${run.options} (${run.optionsRegister} on /oauth/register); ` +
					`POST /oauth/register requests reaching lodge: ${run.registerPosts}` +
					`${run.adrStop ? "; ADR-0026 stop: an OPTIONS with the permission held" : ""}`,
			);
			if (run.approval) {
				lines.push(
					`- access approval: delayed ${run.approval.delayedMs} ms after the request, ` +
						`decision answered at ${run.approval.decisionUrl || "(the page closed)"}`,
				);
			}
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
				const detail = s.why ?? s.message ?? s.detail ?? "";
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

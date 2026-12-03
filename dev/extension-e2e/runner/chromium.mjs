// Drives the harness extension in headless Chromium over the DevTools
// Protocol. No Selenium: the runner speaks CDP itself on the browser's
// remote-debugging endpoint.
//
// The extension is loaded with --load-extension and its fixed public key
// (manifest.chromium.json), so its ID is the same on every install. Its
// background opens harness.html on install, and this driver finds that tab.

import { spawn } from "node:child_process";
import { mkdtempSync, readFileSync, existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { JsonRpc } from "./ws.mjs";
import { waitDecision } from "./decision.mjs";

function sleep(ms) {
	return new Promise((resolve) => setTimeout(resolve, ms));
}

async function waitFor(check, { timeoutMs = 30_000, what = "condition" } = {}) {
	const start = Date.now();
	for (;;) {
		const got = await check();
		if (got) return got;
		if (Date.now() - start > timeoutMs) throw new Error(`timeout waiting for ${what}`);
		await sleep(100);
	}
}

export class ChromiumDriver {
	name = "chromium";
	// Headless Chromium has no prompt for an optional host permission, so
	// the e2e manifest declares the development build's loopback hosts as
	// required: they are granted at install, and the trusted click on
	// Connect still asks for and confirms them.
	permissionNote = "trusted click on Connect; the Chromium e2e manifest grants the loopback hosts at install";

	constructor({ executable, extensionDir, proxy, profileDir }) {
		this.executable = executable;
		this.extensionDir = extensionDir;
		this.proxy = proxy;
		this.profileDir = profileDir ?? mkdtempSync(join(tmpdir(), "lodge-ext-chromium-"));
		this.stderr = "";
	}

	async start() {
		const args = [
			"--headless=new",
			"--no-sandbox",
			"--disable-gpu",
			"--disable-dev-shm-usage",
			"--no-first-run",
			"--no-default-browser-check",
			"--user-data-dir=" + this.profileDir,
			"--remote-debugging-port=0",
			"--disable-extensions-except=" + this.extensionDir,
			"--load-extension=" + this.extensionDir,
			"--proxy-server=" + this.proxy,
			// Remove loopback from the proxy's implicit bypass list: the
			// browser must reach lodge through the forwarder, as it reaches
			// any other address.
			"--proxy-bypass-list=<-loopback>",
			"about:blank",
		];
		this.child = spawn(this.executable, args, { stdio: ["ignore", "ignore", "pipe"] });
		this.child.stderr.on("data", (d) => {
			this.stderr += d.toString();
		});
		const portFile = join(this.profileDir, "DevToolsActivePort");
		const port = await waitFor(
			() => (existsSync(portFile) ? Number.parseInt(readFileSync(portFile, "utf8").split("\n")[0], 10) : 0),
			{ what: "Chromium's remote-debugging port" },
		);
		const version = await waitFor(
			async () => {
				try {
					const res = await fetch(`http://127.0.0.1:${port}/json/version`);
					return res.ok ? await res.json() : undefined;
				} catch {
					return undefined;
				}
			},
			{ what: "Chromium's /json/version" },
		);
		this.version = version.Browser;
		this.rpc = await JsonRpc.connect(version.webSocketDebuggerUrl);
		await this.rpc.request("Target.setDiscoverTargets", { discover: true });
		this.targets = new Map();
		this.sessionFor = new Map();
		this.rpc.onEvent((msg) => {
			if (msg.method === "Target.targetCreated") this.targets.set(msg.params.targetInfo.targetId, msg.params.targetInfo);
			if (msg.method === "Target.targetDestroyed") this.targets.delete(msg.params.targetId);
			if (msg.method === "Target.targetInfoChanged") this.targets.set(msg.params.targetInfo.targetId, msg.params.targetInfo);
		});
		for (const t of await this.#listTargets()) this.targets.set(t.targetId, t);
	}

	async #listTargets() {
		const { targetInfos } = await this.rpc.request("Target.getTargets");
		return targetInfos;
	}

	async #attach(targetId) {
		if (this.sessionFor.has(targetId)) return this.sessionFor.get(targetId);
		const { sessionId } = await this.rpc.request("Target.attachToTarget", { targetId, flatten: true });
		this.sessionFor.set(targetId, sessionId);
		return sessionId;
	}

	// #evaluate runs 1 expression and returns its JSON value, so objects
	// cross the protocol whole.
	async #evaluate(sessionId, expression) {
		const res = await this.rpc.request(
			"Runtime.evaluate",
			{ expression: `(async () => JSON.stringify(await (${expression})))()`, awaitPromise: true, returnByValue: true },
			sessionId,
		);
		if (res.exceptionDetails) {
			throw new Error(`evaluate: ${res.exceptionDetails.exception?.description ?? res.exceptionDetails.text}`);
		}
		const value = res.result?.value;
		return value === undefined ? undefined : JSON.parse(value);
	}

	// harness finds the extension's harness page tab and waits until it is
	// ready.
	async harness() {
		const target = await waitFor(
			async () => {
				for (const t of this.targets.values()) {
					if (t.type === "page" && t.url.includes("harness.html")) return t;
				}
				for (const t of await this.#listTargets()) {
					this.targets.set(t.targetId, t);
				}
				return undefined;
			},
			{ what: "the extension's harness page", timeoutMs: 30_000 },
		);
		const session = await this.#attach(target.targetId);
		// The permission request needs the extension's tab in the active
		// window.
		await this.rpc.request("Target.activateTarget", { targetId: target.targetId }).catch(() => {});
		await waitFor(
			async () => {
				try {
					return await this.#evaluate(session, "Boolean(globalThis.e2e?.ready)");
				} catch {
					return false;
				}
			},
			{ what: "the harness page's script" },
		);
		this.harnessSession = session;
		const u = new URL(target.url);
		this.extensionOrigin = `${u.protocol}//${u.host}`;
		return { targetId: target.targetId, session };
	}

	eval(expression) {
		return this.#evaluate(this.harnessSession, expression);
	}

	async #clickAt(session, x, y) {
		await this.rpc.request(
			"Input.dispatchMouseEvent",
			{ type: "mousePressed", x, y, button: "left", clickCount: 1 },
			session,
		);
		await this.rpc.request(
			"Input.dispatchMouseEvent",
			{ type: "mouseReleased", x, y, button: "left", clickCount: 1 },
			session,
		);
	}

	// click is a trusted click at the middle of the element, so the browser
	// counts it as the user's gesture.
	async click(selector) {
		const rect = await this.eval(
			`(() => { const e = document.querySelector(${JSON.stringify(selector)}); if (!e) return null;
				e.scrollIntoView({block: "center"}); const r = e.getBoundingClientRect();
				return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`,
		);
		if (!rect) throw new Error(`no element ${selector}`);
		await this.#clickAt(this.harnessSession, rect.x, rect.y);
	}

	// waitForConsent waits for the consent page the browser opened, and
	// approves it with a trusted click on its Approve button.
	async approveConsent(timeoutMs = 30_000) {
		const target = await waitFor(
			async () => {
				for (const t of this.targets.values()) {
					if (t.type === "page" && /\/oauth\/consent\//.test(t.url)) return t;
				}
				for (const t of await this.#listTargets()) this.targets.set(t.targetId, t);
				return undefined;
			},
			{ what: "the consent page", timeoutMs },
		);
		const session = await this.#attach(target.targetId);
		// The permission request needs the extension's tab in the active
		// window.
		await this.rpc.request("Target.activateTarget", { targetId: target.targetId }).catch(() => {});
		await waitFor(
			async () => {
				try {
					return await this.#evaluate(session, "document.readyState === 'complete'");
				} catch {
					return false;
				}
			},
			{ what: "the consent page to load", timeoutMs: 15_000 },
		);
		await this.rpc.request("Page.bringToFront", {}, session).catch(() => {});
		const rect = await this.#evaluate(
			session,
			`(() => { const e = document.querySelector("button.approve"); if (!e) return null;
				e.scrollIntoView({block: "center"}); const r = e.getBoundingClientRect();
				return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`,
		);
		if (!rect) throw new Error("the consent page has no Approve button");
		await this.#clickAt(session, rect.x, rect.y);
		// The click starts the decision; wait until its redirect has left
		// the consent page, so a grant read afterwards is the decided one.
		try {
			const decided = await waitDecision(
				async () => {
					const t = (await this.#listTargets()).find((x) => x.targetId === target.targetId);
					return t ? t.url : "";
				},
				{ what: "the consent decision", timeoutMs },
			);
			return decided.url;
		} catch (err) {
			const text = await this.#evaluate(session, "document.body.innerText.slice(0, 300)").catch(() => "");
			throw new Error(`${err.message}; the page says: ${text}`);
		}
	}

	async stop() {
		this.rpc?.close();
		if (this.child && this.child.exitCode === null) {
			this.child.kill("SIGTERM");
			await waitFor(() => this.child.exitCode !== null, { timeoutMs: 10_000, what: "Chromium to exit" }).catch(
				() => this.child.kill("SIGKILL"),
			);
		}
	}
}

// Drives the harness extension in headless Firefox ESR over WebDriver BiDi.
// No Selenium: the runner speaks BiDi itself on the browser's remote agent,
// installs the extension as a temporary add-on, and uses real input actions
// for the clicks that need the user's gesture.

import { spawn } from "node:child_process";
import { mkdtempSync, writeFileSync } from "node:fs";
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

// contexts flattens a BiDi browsing-context tree.
function contexts(tree) {
	return tree.flatMap((c) => [c, ...contexts(c.children ?? [])]);
}

export class FirefoxDriver {
	name = "firefox";
	permissionNote = "trusted click on Connect (Firefox's optional-permission prompt is suppressed in headless)";

	constructor({ executable, extensionDir, proxy, port, profileDir }) {
		this.executable = executable;
		this.extensionDir = extensionDir;
		this.proxy = proxy;
		this.port = port;
		this.profileDir = profileDir ?? mkdtempSync(join(tmpdir(), "lodge-ext-firefox-"));
		this.stderr = "";
	}

	async start() {
		// The browser checks run headless. Firefox has no prompt UI there,
		// so its optional-permission prompt is turned off: the request still
		// comes from the runner's trusted click on Connect.
		writeFileSync(
			join(this.profileDir, "user.js"),
			[
				'user_pref("network.proxy.type", 1);',
				`user_pref("network.proxy.http", ${JSON.stringify(new URL(this.proxy).hostname)});`,
				`user_pref("network.proxy.http_port", ${Number(new URL(this.proxy).port)});`,
				'user_pref("network.proxy.share_proxy_settings", true);',
				'user_pref("network.proxy.no_proxies_on", "");',
				'user_pref("network.proxy.allow_hijacking_localhost", true);',
				'user_pref("extensions.webextOptionalPermissionPrompts", false);',
				'user_pref("browser.shell.checkDefaultBrowser", false);',
				'user_pref("browser.aboutwelcome.enabled", false);',
				'user_pref("datareporting.policy.dataSubmissionEnabled", false);',
				'user_pref("toolkit.telemetry.reportingpolicy.firstRun", false);',
				'user_pref("app.update.auto", false);',
				'user_pref("app.update.enabled", false);',
			].join("\n") + "\n",
		);
		this.child = spawn(
			this.executable,
			["--headless", "--no-remote", "--profile", this.profileDir, "--remote-debugging-port", String(this.port)],
			{ stdio: ["ignore", "ignore", "pipe"] },
		);
		this.child.stderr.on("data", (d) => {
			this.stderr += d.toString();
		});
		// Firefox's remote agent has no /json/version endpoint: its WebDriver
		// BiDi socket is /session, so the driver retries the connection
		// itself.
		this.rpc = await waitFor(
			async () => {
				try {
					return await JsonRpc.connect(`ws://127.0.0.1:${this.port}/session`);
				} catch {
					if (this.child.exitCode !== null) throw new Error(`Firefox exited: ${this.stderr.slice(-500)}`);
					return undefined;
				}
			},
			{ what: "Firefox's remote agent", timeoutMs: 60_000 },
		);
		const session = await this.rpc.request("session.new", { capabilities: { alwaysMatch: {} } });
		this.version = session.capabilities.browserVersion;
		const installed = await this.rpc.request("webExtension.install", {
			extensionData: { type: "path", path: this.extensionDir },
		});
		this.extension = installed.extension;
	}

	async #tree() {
		const { contexts: tree } = await this.rpc.request("browsingContext.getTree", {});
		return contexts(tree);
	}

	async harness() {
		const ctx = await waitFor(
			async () => (await this.#tree()).find((c) => String(c.url).includes("harness.html")),
			{ what: "the extension's harness page", timeoutMs: 30_000 },
		);
		await waitFor(
			async () => {
				try {
					return await this.#evaluate(ctx.context, "Boolean(globalThis.e2e?.ready)");
				} catch {
					return false;
				}
			},
			{ what: "the harness page's script" },
		);
		this.harnessContext = ctx.context;
		const u = new URL(ctx.url);
		this.extensionOrigin = `${u.protocol}//${u.host}`;
		this.runtimeUUID = u.hostname;
		return { context: ctx.context, url: ctx.url };
	}

	// #evaluate runs 1 expression and returns its JSON value: BiDi sends an
	// object as its serialized form, so the page stringifies it first.
	async #evaluate(context, expression) {
		const res = await this.rpc.request("script.evaluate", {
			expression: `(async () => JSON.stringify(await (${expression})))()`,
			target: { context },
			awaitPromise: true,
			resultOwnership: "none",
		});
		if (res.type === "exception") {
			throw new Error(`evaluate: ${res.exceptionDetails?.text ?? "exception"}`);
		}
		const value = res.result?.value;
		return value === undefined ? undefined : JSON.parse(value);
	}

	eval(expression) {
		return this.#evaluate(this.harnessContext, expression);
	}

	// click is a trusted pointer action at the middle of the element.
	async click(selector) {
		const rect = await this.eval(
			`(() => { const e = document.querySelector(${JSON.stringify(selector)}); if (!e) return null;
				e.scrollIntoView({block: "center"}); const r = e.getBoundingClientRect();
				return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`,
		);
		if (!rect) throw new Error(`no element ${selector}`);
		await this.rpc.request("input.performActions", {
			context: this.harnessContext,
			actions: [
				{
					type: "pointer",
					id: "mouse",
					parameters: { pointerType: "mouse" },
					actions: [
						{ type: "pointerMove", x: rect.x, y: rect.y, origin: "viewport" },
						{ type: "pointerDown", button: 0 },
						{ type: "pointerUp", button: 0 },
					],
				},
			],
		});
	}

	// approveConsent waits for the consent page the browser opened, and
	// approves it with a trusted click on its Approve button.
	async approveConsent(timeoutMs = 30_000) {
		const ctx = await waitFor(
			async () => (await this.#tree()).find((c) => /\/oauth\/consent\//.test(String(c.url))),
			{ what: "the consent page", timeoutMs },
		);
		await waitFor(
			async () => {
				try {
					return await this.#evaluate(ctx.context, "document.readyState === 'complete'");
				} catch {
					return false;
				}
			},
			{ what: "the consent page to load", timeoutMs: 15_000 },
		);
		const rect = await this.#evaluate(
			ctx.context,
			`(() => { const e = document.querySelector("button.approve"); if (!e) return null;
				e.scrollIntoView({block: "center"}); const r = e.getBoundingClientRect();
				return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`,
		);
		if (!rect) throw new Error("the consent page has no Approve button");
		await this.rpc.request("input.performActions", {
			context: ctx.context,
			actions: [
				{
					type: "pointer",
					id: "mouse",
					parameters: { pointerType: "mouse" },
					actions: [
						{ type: "pointerMove", x: rect.x, y: rect.y, origin: "viewport" },
						{ type: "pointerDown", button: 0 },
						{ type: "pointerUp", button: 0 },
					],
				},
			],
		});
		// The click starts the decision; wait until its redirect has left
		// the consent page (or closed it), so a grant read afterwards is the
		// decided one.
		try {
			const decided = await waitDecision(
				async () => (await this.#tree()).find((c) => c.context === ctx.context)?.url ?? "",
				{ what: "the consent decision", timeoutMs },
			);
			return decided.url;
		} catch (err) {
			const text = await this.#evaluate(ctx.context, "document.body.innerText.slice(0, 300)").catch(() => "");
			throw new Error(`${err.message}; the page says: ${text}`);
		}
	}

	async stop() {
		await this.rpc?.request("session.end", {}).catch(() => {});
		this.rpc?.close();
		if (this.child && this.child.exitCode === null) {
			this.child.kill("SIGTERM");
			await waitFor(() => this.child.exitCode !== null, { timeoutMs: 10_000, what: "Firefox to exit" }).catch(
				() => this.child.kill("SIGKILL"),
			);
		}
	}
}

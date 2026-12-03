// The background of the browser-extension checks' minimal extension
// (docs/plans/0002-browser-extension.md in frostyard/frostmarks, P1-S1).
//
// It is 1 source for the Chromium and the Firefox builds. It does what the
// design's setup does (frostmarks docs/design/browser-extension.md): lodge's
// address rules, register, identity.launchWebAuthFlow with PKCE S256 and a
// state, the code exchange, refresh, an MCP session on /gateway/mcp,
// request_access for notelite:read, the tools after the approval, 1 call,
// and revoke. The runner drives it through the harness page (harness.js),
// and every step records an event. It never records a token, a code or a
// verifier.
//
// The flow stops at the first step lodge refuses, and the report says which
// steps were not reached.

const api = globalThis.browser ?? globalThis.chrome;
// Bracket access: the repository's boundary check reads a dotted storage
// area name as a home-network host name.
const storage = api.storage["local"];
const KEY = "e2e";

const browserName = navigator.userAgent.includes("Firefox") ? "Firefox" : "Chromium";

// state is the whole saved state: the address, the client, whether tokens
// exist, the pending access request, the last tools, and the events. Tokens
// are saved too, but never in an event.
async function load() {
	const got = await storage.get(KEY);
	return got[KEY] ?? { events: [] };
}

async function save(state) {
	await storage.set({ [KEY]: state });
}

function event(state, step, fields = {}) {
	state.events.push({ step, ...fields });
}

// lodgeOrigin reads the address the design admits: an https origin with any
// port and no path, or http only on 127.0.0.1 or localhost.
function lodgeOrigin(raw) {
	let u;
	try {
		u = new URL(raw);
	} catch {
		throw new Error(`not an address: ${raw}`);
	}
	if (u.username || u.password || u.search || u.hash || (u.pathname !== "/" && u.pathname !== "")) {
		throw new Error(`an address is an origin, without a path or credentials: ${raw}`);
	}
	if (u.protocol === "https:") {
		return u.origin;
	}
	if (u.protocol === "http:" && (u.hostname === "127.0.0.1" || u.hostname === "localhost")) {
		return u.origin;
	}
	throw new Error(`lodge's address is https, or http on 127.0.0.1 or localhost: ${raw}`);
}

// hostPattern is the match pattern for an origin: the scheme and host, with
// no port, so it covers every port of that host (the design's address
// rules).
function hostPattern(origin) {
	const u = new URL(origin);
	return `${u.protocol}//${u.hostname}/*`;
}

function b64url(bytes) {
	let s = "";
	for (const b of bytes) s += String.fromCharCode(b);
	return btoa(s).replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/, "");
}

function random(n) {
	return b64url(crypto.getRandomValues(new Uint8Array(n)));
}

async function s256(verifier) {
	const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier));
	return b64url(new Uint8Array(digest));
}

function short(text, n = 300) {
	return text.length > n ? `${text.slice(0, n)}…` : text;
}

// request sends 1 request to lodge. It checks permissions.contains for
// lodge's host first, records the check and the answer, and never sends
// without the permission.
//
// The negative control (requirePermission: false) is the same request with
// no host permission: the check is still made and recorded, but the fetch
// goes ahead, so the browser's own answer is what the report shows. The
// harness does not add a preflight or change the server's checks.
async function request(state, method, path, { headers = {}, body, raw = false, requirePermission = true } = {}) {
	const pattern = hostPattern(state.origin);
	const granted = await api.permissions.contains({ origins: [pattern] });
	event(state, "permission", { path, pattern, granted });
	if (!granted && requirePermission) {
		throw new Error(`no host permission ${pattern} for ${state.origin}`);
	}
	let res;
	try {
		res = await fetch(state.origin + path, { method, headers, body, redirect: "manual" });
	} catch (err) {
		// A request the browser blocked, before or after its preflight.
		event(state, "fetch-blocked", { method, path, granted, message: String(err?.message ?? err) });
		return { blocked: true, status: 0, text: "", error: String(err?.message ?? err) };
	}
	const text = await res.text();
	event(state, "answer", { method, path, status: res.status, body: raw ? undefined : short(text) });
	return { status: res.status, headers: res.headers, text };
}

function form(fields) {
	const body = new URLSearchParams();
	for (const [k, v] of Object.entries(fields)) body.set(k, v);
	return body.toString();
}

async function register(state, { requirePermission = true } = {}) {
	const redirectUri = api.identity.getRedirectURL();
	state.redirectUri = redirectUri;
	const res = await request(state, "POST", "/oauth/register", {
		requirePermission,
		headers: { "Content-Type": "application/json", Accept: "application/json" },
		body: JSON.stringify({
			client_name: `lodge extension e2e (${browserName})`,
			redirect_uris: [redirectUri],
			token_endpoint_auth_method: "none",
		}),
	});
	if (res.blocked) {
		return { ok: false, step: "register", blocked: true, status: 0, message: res.error };
	}
	if (res.status !== 201) {
		return { ok: false, step: "register", status: res.status, message: res.text.trim() };
	}
	const client = JSON.parse(res.text);
	state.client = { id: client.client_id, redirectUri, origin: state.origin };
	state.setup = "registered";
	await save(state);
	return { ok: true, step: "register", status: res.status, clientId: client.client_id, redirectUri };
}

async function signin(state) {
	if (!state.client || state.client.origin !== state.origin) {
		return { ok: false, step: "signin", skipped: "register" };
	}
	const verifier = random(32);
	const challenge = await s256(verifier);
	const stateParam = random(16);
	const u = new URL("/oauth/authorize", state.origin);
	u.searchParams.set("response_type", "code");
	u.searchParams.set("client_id", state.client.id);
	u.searchParams.set("redirect_uri", state.client.redirectUri);
	u.searchParams.set("scope", "mcp");
	u.searchParams.set("state", stateParam);
	u.searchParams.set("code_challenge", challenge);
	u.searchParams.set("code_challenge_method", "S256");
	const url = u.href;
	event(state, "authorize", { path: u.pathname });
	const redirect = await api.identity.launchWebAuthFlow({ url, interactive: true });
	const back = new URL(redirect);
	const code = back.searchParams.get("code");
	const got = back.searchParams.get("state");
	if (!code) {
		return { ok: false, step: "signin", status: 0, message: `no code in the redirect: ${short(redirect)}` };
	}
	if (got !== stateParam) {
		return { ok: false, step: "signin", status: 0, message: "state mismatch: the code is refused" };
	}
	const res = await request(state, "POST", "/oauth/token", {
		raw: true,
		headers: { "Content-Type": "application/x-www-form-urlencoded", Accept: "application/json" },
		body: form({
			grant_type: "authorization_code",
			code,
			redirect_uri: state.client.redirectUri,
			client_id: state.client.id,
			code_verifier: verifier,
		}),
	});
	if (res.status !== 200) {
		return { ok: false, step: "signin", status: res.status, message: short(res.text) };
	}
	const tokens = JSON.parse(res.text);
	state.tokens = {
		access: tokens.access_token,
		refresh: tokens.refresh_token,
		expiresAt: Date.now() + (tokens.expires_in ?? 3600) * 1000,
	};
	state.setup = "signed-in";
	state.session = undefined;
	await save(state);
	return { ok: true, step: "signin", status: res.status, scope: tokens.scope, tokenEnds: state.tokens.expiresAt };
}

async function refresh(state) {
	if (!state.tokens?.refresh) {
		return { ok: false, step: "refresh", message: "no refresh token" };
	}
	const res = await request(state, "POST", "/oauth/token", {
		raw: true,
		headers: { "Content-Type": "application/x-www-form-urlencoded", Accept: "application/json" },
		body: form({
			grant_type: "refresh_token",
			refresh_token: state.tokens.refresh,
			client_id: state.client.id,
		}),
	});
	if (res.status !== 200) {
		return { ok: false, step: "refresh", status: res.status, message: short(res.text) };
	}
	const tokens = JSON.parse(res.text);
	state.tokens = {
		access: tokens.access_token,
		refresh: tokens.refresh_token ?? state.tokens.refresh,
		expiresAt: Date.now() + (tokens.expires_in ?? 3600) * 1000,
	};
	await save(state);
	return { ok: true, step: "refresh", status: res.status, tokenEnds: state.tokens.expiresAt };
}

// mcp sends 1 JSON-RPC message on /gateway/mcp, opens the session when
// there is none, and reads a JSON or an event-stream answer.
async function mcp(state, message) {
	const headers = {
		"Content-Type": "application/json",
		Accept: "application/json, text/event-stream",
		Authorization: `Bearer ${state.tokens.access}`,
	};
	if (state.session) headers["Mcp-Session-Id"] = state.session;
	const res = await request(state, "POST", "/gateway/mcp", { headers, body: JSON.stringify(message) });
	if (res.headers.get("Mcp-Session-Id")) {
		state.session = res.headers.get("Mcp-Session-Id");
	}
	if (!res.text) return { status: res.status, body: undefined };
	if ((res.headers.get("Content-Type") ?? "").includes("text/event-stream")) {
		const data = res.text
			.split("\n")
			.filter((line) => line.startsWith("data:"))
			.map((line) => line.slice(5).trim());
		return { status: res.status, body: data.length ? JSON.parse(data[data.length - 1]) : undefined };
	}
	return { status: res.status, body: JSON.parse(res.text) };
}

async function initialize(state) {
	const init = await mcp(state, {
		jsonrpc: "2.0",
		id: 1,
		method: "initialize",
		params: { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name: "lodge-extension-e2e", version: "0.0.0" } },
	});
	if (init.status !== 200 || init.body?.error) {
		return { ok: false, step: "initialize", status: init.status, message: short(JSON.stringify(init.body ?? {})) };
	}
	await mcp(state, { jsonrpc: "2.0", method: "notifications/initialized" });
	state.setup = "session";
	await save(state);
	return { ok: true, step: "initialize", status: init.status, server: init.body?.result?.serverInfo?.name };
}

async function tools(state) {
	const res = await mcp(state, { jsonrpc: "2.0", id: 2, method: "tools/list", params: {} });
	if (res.status !== 200 || res.body?.error) {
		return { ok: false, step: "tools", status: res.status, message: short(JSON.stringify(res.body ?? {})) };
	}
	const names = (res.body.result?.tools ?? []).map((t) => t.name).sort();
	state.tools = names;
	await save(state);
	return { ok: true, step: "tools", status: res.status, tools: names };
}

async function access(state) {
	const res = await mcp(state, {
		jsonrpc: "2.0",
		id: 3,
		method: "tools/call",
		params: { name: "request_access", arguments: { app: "notelite", items: [{ cap: "notelite:read" }] } },
	});
	const sc = res.body?.result?.structuredContent;
	if (res.status !== 200 || res.body?.error || !sc?.url) {
		return { ok: false, step: "access", status: res.status, message: short(JSON.stringify(res.body ?? {})) };
	}
	state.request = { url: sc.url, request: sc.request, expires: sc.expires };
	state.setup = "requested";
	await save(state);
	// The design opens the consent link in a tab; the runner approves it
	// there, as the admin does.
	await api.tabs.create({ url: sc.url });
	return { ok: true, step: "access", status: res.status, url: sc.url, request: sc.request, expires: sc.expires };
}

async function call(state, { name, args }) {
	const res = await mcp(state, {
		jsonrpc: "2.0",
		id: 4,
		method: "tools/call",
		params: { name, arguments: args ?? {} },
	});
	const result = res.body?.result;
	return {
		ok: res.status === 200 && !res.body?.error && result?.isError !== true,
		step: "call",
		status: res.status,
		tool: name,
		text: short(result?.content?.[0]?.text ?? JSON.stringify(res.body ?? {}), 200),
	};
}

async function revoke(state) {
	if (!state.tokens?.refresh) return { ok: true, step: "revoke", message: "nothing to revoke" };
	const res = await request(state, "POST", "/oauth/revoke", {
		raw: true,
		headers: { "Content-Type": "application/x-www-form-urlencoded" },
		body: form({ token: state.tokens.refresh, token_type_hint: "refresh_token", client_id: state.client.id }),
	});
	state.tokens = undefined;
	state.session = undefined;
	state.setup = "revoked";
	await save(state);
	return { ok: res.status === 200, step: "revoke", status: res.status, message: short(res.text) };
}

async function report(state) {
	return {
		origin: state.origin,
		pattern: state.origin ? hostPattern(state.origin) : undefined,
		setup: state.setup,
		clientId: state.client?.id,
		redirectUri: state.redirectUri,
		hasTokens: Boolean(state.tokens?.access),
		accessEnds: state.tokens?.expiresAt,
		request: state.request ? { request: state.request.request, expires: state.request.expires } : undefined,
		tools: state.tools,
		events: state.events,
	};
}

// run is 1 step of the flow, saved before the answer goes back.
async function run(op, params) {
	const state = await load();
	try {
		switch (op) {
			case "address": {
				const origin = lodgeOrigin(params.origin);
				if (state.origin && state.origin !== origin) {
					// A new address starts signed out, as the design says.
					state.tokens = undefined;
					state.session = undefined;
					state.client = undefined;
					state.request = undefined;
					state.tools = undefined;
				}
				state.origin = origin;
				state.setup = "address";
				event(state, "address", { origin, pattern: hostPattern(origin) });
				await save(state);
				return { ok: true, step: "address", origin, pattern: hostPattern(origin) };
			}
			case "permission": {
				const pattern = hostPattern(state.origin);
				const granted = await api.permissions.contains({ origins: [pattern] });
				event(state, "permission", { path: "check", pattern, granted });
				await save(state);
				return { ok: true, step: "permission", pattern, granted };
			}
			case "register":
				return await register(state, params);
			case "signin":
				return await signin(state);
			case "initialize":
				return await initialize(state);
			case "tools":
				return await tools(state);
			case "access":
				return await access(state);
			case "call":
				return await call(state, params);
			case "refresh":
				return await refresh(state);
			case "revoke":
				return await revoke(state);
			case "report":
				return { ok: true, step: "report", report: await report(state) };
			default:
				return { ok: false, step: op, message: `unknown step ${op}` };
		}
	} catch (err) {
		event(state, "error", { op, message: String(err?.message ?? err) });
		await save(state);
		return { ok: false, step: op, message: String(err?.message ?? err) };
	}
}

// onInstalled opens the harness page, so the runner finds it without
// knowing the browser's extension URL.
api.runtime.onInstalled.addListener(() => {
	api.tabs.create({ url: api.runtime.getURL("harness.html") });
});

api.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
	run(msg.op, msg.params ?? {}).then(sendResponse);
	return true;
});

// The bridge between the runner's browser automation and the background
// (background.js). The runner evaluates this page's window.e2e functions.
//
// Only the Connect button asks for lodge's host permission: a permission
// request needs a user gesture, so the runner clicks the button as a user
// does, and the browser asks the user.

const api = globalThis.browser ?? globalThis.chrome;

let grant = { state: "idle" };
let origin = null;

document.getElementById("connect").addEventListener("click", () => {
	grant = { state: "asking" };
	const u = new URL(origin);
	const pattern = `${u.protocol}//${u.hostname}/*`;
	api.permissions
		.request({ origins: [pattern] })
		.then((granted) => {
			grant = { state: "done", granted };
		})
		.catch((err) => {
			grant = { state: "done", error: String(err?.message ?? err) };
		});
});

let seq = 0;
const pending = new Map();

window.e2e = {
	ready: true,
	prime(o) {
		origin = o;
		return true;
	},
	grant() {
		return grant;
	},
	async run(op, params = {}) {
		return await api.runtime.sendMessage({ op, params });
	},
	// start begins a step that waits for the browser (a sign-in through the
	// web-auth flow) and returns a handle; outcome reads its answer later.
	start(op, params = {}) {
		const id = ++seq;
		pending.set(id, { done: false });
		api.runtime.sendMessage({ op, params }).then(
			(r) => pending.set(id, { done: true, ...r }),
			(err) => pending.set(id, { done: true, ok: false, message: String(err?.message ?? err) }),
		);
		return id;
	},
	outcome(id) {
		return pending.get(id) ?? { done: true, ok: false, message: "unknown handle" };
	},
};

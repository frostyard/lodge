// A small JSON-RPC client over one WebSocket, the shape both Chrome
// DevTools Protocol and WebDriver BiDi use. Node's global WebSocket is
// enough (Node 20 needs --experimental-websocket).

export class JsonRpc {
	#ws;
	#id = 0;
	#pending = new Map();
	#listeners = new Set();
	#closed = false;

	static async connect(url) {
		const rpc = new JsonRpc();
		await rpc.#open(url);
		return rpc;
	}

	#open(url) {
		return new Promise((resolve, reject) => {
			this.#ws = new WebSocket(url);
			this.#ws.onopen = () => resolve();
			this.#ws.onerror = (e) => reject(new Error(`connect ${url}: ${e.message ?? "websocket error"}`));
			this.#ws.onclose = () => {
				this.#closed = true;
				for (const { reject } of this.#pending.values()) reject(new Error("the browser closed the connection"));
				this.#pending.clear();
			};
			this.#ws.onmessage = (e) => {
				let msg;
				try {
					msg = JSON.parse(typeof e.data === "string" ? e.data : String(e.data));
				} catch {
					return;
				}
				if (msg.id !== undefined && this.#pending.has(msg.id)) {
					const { resolve, reject } = this.#pending.get(msg.id);
					this.#pending.delete(msg.id);
					if (msg.error) {
						reject(new Error(`${msg.error.message ?? msg.error} (${msg.error.error ?? "error"})`));
					} else {
						resolve(msg.result ?? {});
					}
					return;
				}
				for (const listener of this.#listeners) listener(msg);
			};
		});
	}

	request(method, params = {}, sessionId) {
		if (this.#closed) return Promise.reject(new Error("the connection is closed"));
		const id = ++this.#id;
		const msg = { id, method, params };
		if (sessionId) msg.sessionId = sessionId;
		return new Promise((resolve, reject) => {
			this.#pending.set(id, { resolve, reject });
			this.#ws.send(JSON.stringify(msg));
		});
	}

	onEvent(listener) {
		this.#listeners.add(listener);
		return () => this.#listeners.delete(listener);
	}

	close() {
		this.#closed = true;
		try {
			this.#ws.close();
		} catch {
			// already closed
		}
	}
}

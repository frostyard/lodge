// Guards for the browser checks' register rule: only HTTP 403 with the
// exact refusal message is a refusal, and only HTTP 201 is a registration.
// The rest of the plan's steps are unexercised on unchanged lodge, so this
// is the place the rule is checked without a browser.
//
//   node --test dev/extension-e2e/runner/guards.test.mjs
//
// A looser classifier (any answered status is a refusal) fails the 401, 404
// and 500 cases and the wrong-message 403 case.

import assert from "node:assert/strict";
import { test } from "node:test";
import { classifyRegister, EXPECTED_REFUSAL } from "./register.mjs";

const cases = [
	["correct 403 is a refusal", { ok: false, status: 403, message: EXPECTED_REFUSAL }, "refused"],
	["401 is a failure", { ok: false, status: 401, message: "unauthorized" }, "failure"],
	["404 is a failure", { ok: false, status: 404, message: "not found" }, "failure"],
	["500 is a failure", { ok: false, status: 500, message: "server error" }, "failure"],
	["wrong-message 403 is a failure", { ok: false, status: 403, message: "browsers may not call lodge" }, "failure"],
	["empty-message 403 is a failure", { ok: false, status: 403, message: "" }, "failure"],
	["201 is a success", { ok: true, status: 201, clientId: "abc" }, "success"],
	["a success with a non-201 status is a failure", { ok: true, status: 200 }, "failure"],
	["a blocked request is blocked", { ok: false, blocked: true, status: 0, message: "Failed to fetch" }, "blocked"],
	["no answer at all is a failure", { ok: false, status: 0, message: "" }, "failure"],
];

for (const [name, result, want] of cases) {
	test(`register: ${name}`, () => {
		const got = classifyRegister(result);
		assert.equal(got.state, want, `${name}: got ${JSON.stringify(got)}`);
	});
}

test("register: the refusal message is exact", () => {
	assert.equal(classifyRegister({ ok: false, status: 403, message: ` ${EXPECTED_REFUSAL}` }).state, "failure");
	assert.equal(classifyRegister({ ok: false, status: 403, message: `${EXPECTED_REFUSAL}.` }).state, "failure");
});

test("register: a failure carries a reason and the HTTP status", () => {
	const got = classifyRegister({ ok: false, status: 500, message: "server error" });
	assert.equal(got.httpStatus, 500);
	assert.match(got.why, /500/);
});

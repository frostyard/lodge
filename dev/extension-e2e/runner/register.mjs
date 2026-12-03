// What a POST /oauth/register answer means (frostmarks'
// docs/plans/0002-browser-extension.md, P1-S1).
//
// Against unchanged lodge the only answer is 403 with exactly this message:
// any other status or message is a failure, not a refusal. The positive
// flow accepts refusal or success, and the negative control accepts the
// browser blocking the request.
//
// The browser checks use classifyRegister for every register answer, and
// guards.test.mjs runs it over the wrong statuses and messages, so a change
// that loosens it fails the guard before any browser starts.

export const EXPECTED_REFUSAL = "browsers may not call lodge's OAuth routes";

// classifyRegister returns {"state": ...} for one register answer:
//   - success: HTTP 201 (the only status that registers a client);
//   - refused: HTTP 403 with exactly the refusal message;
//   - blocked: the browser did not send the request;
//   - failure: anything else, with why.
export function classifyRegister(result) {
	const status = result.status ?? 0;
	if (result.ok === true) {
		if (status === 201) return { state: "success", httpStatus: status };
		return {
			state: "failure",
			httpStatus: status,
			why: `the extension reported success with HTTP ${status}; only 201 registers a client`,
		};
	}
	if (result.blocked === true) {
		return { state: "blocked", httpStatus: status, why: result.message ?? "the browser blocked the request" };
	}
	if (status === 403) {
		if (result.message === EXPECTED_REFUSAL) return { state: "refused", httpStatus: status };
		return {
			state: "failure",
			httpStatus: status,
			why: `HTTP 403 with the wrong message ${JSON.stringify(result.message ?? "")}, want ${JSON.stringify(EXPECTED_REFUSAL)}`,
		};
	}
	return { state: "failure", httpStatus: status, why: `unexpected HTTP ${status}: ${result.message ?? ""}` };
}

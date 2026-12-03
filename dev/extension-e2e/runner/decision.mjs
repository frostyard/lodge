// The consent page's decision, and when it has finished (#126 item 1).
//
// The Approve click starts a POST to /oauth/consent/<id> that commits the
// decision and then answers with a redirect: /oauth/grants for an access
// request, and the client's redirect URI for a sign-in. Until the page has
// left /oauth/consent/, the decision is not answered, and a reader of the
// grant (the MCP tool list) can still see it as pending. The drivers wait
// here, so the harness refreshes tools/list only after the decision.

const CONSENT_PATH = /\/oauth\/consent\//;

// onConsentPage reports whether url is still the consent page's.
export function onConsentPage(url) {
	return CONSENT_PATH.test(String(url ?? ""));
}

// waitDecision polls urlOf until the consent page has left its path, and
// returns the page's URL afterwards. A page that has closed counts as
// answered: the redirect to the client's URI is what closes it. A page that
// stays reports its line, which is a refused or a failed decision, not a
// slow one.
export async function waitDecision(
	urlOf,
	{
		timeoutMs = 30_000,
		stepMs = 100,
		sleep = (ms) => new Promise((r) => setTimeout(r, ms)),
		now = () => Date.now(),
	} = {},
) {
	const start = now();
	for (;;) {
		const url = await urlOf();
		if (!onConsentPage(url)) return { url: url ?? "", waitedMs: now() - start };
		if (now() - start > timeoutMs) {
			throw new Error(`timeout waiting for the consent decision: the page is still ${url}`);
		}
		await sleep(stepMs);
	}
}

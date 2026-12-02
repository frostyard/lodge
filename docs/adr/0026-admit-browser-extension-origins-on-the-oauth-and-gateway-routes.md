# 0026 — Admit browser-extension origins on the OAuth and gateway routes

- **Status:** Proposed
- **Date:** 2026-12-02

## Context

- **lodge's OAuth routes and its MCP gateway refuse any `Origin`.** The
  routes `/.well-known/oauth-…`, `/oauth/register`, `/oauth/token` and
  `/oauth/revoke`
  ([lodge-http.md, OAuth routes](../specs/lodge-http.md#oauth-routes)),
  and `/gateway/mcp`
  ([ADR-0024](0024-agents-reach-apps-on-hearth-through-one-mcp-gateway.md)),
  are for MCP clients. Step 2 of each route's checks answers 403 to a
  request that has an `Origin` header. A browser sends one on every
  cross-origin request and every `POST`, so a page from another site always
  does. Such a page on a tailnet device therefore cannot register a client, swap
  a code or call the gateway with that device's tailnet identity.
- **A browser extension sends its own origin.** A `fetch` from an extension
  page sends `Origin: chrome-extension://<id>` in Chromium and
  `Origin: moz-extension://<uuid>` in Firefox. The browser sets this header,
  and a web page cannot send either value. In Chromium, `<id>` is 32
  letters `a` to `p`, fixed by the extension's key. In Firefox, `<uuid>` is
  a random UUID that each install of an extension gets.
- **frostmarks wants a toolbar extension that saves a bookmark with no
  window**
  ([frostmarks ADR-0010](https://github.com/frostyard/frostmarks/blob/main/docs/adr/0010-save-from-a-browser-extension-that-signs-in-through-lodge.md)).
  Such an extension is an MCP client of lodge in every other way. It
  registers (RFC 7591), signs in through `/oauth/authorize` and the consent
  page, swaps its code with PKCE, refreshes its token, and calls
  frostmarks' tools on the gateway.
- **A spike on 2026-12-02 tried the sign-in against unchanged lodge.**
  - Chromium 156 sent `POST /oauth/register` with
    `Origin: chrome-extension://…` and `Sec-Fetch-Site: none`, and lodge
    answered 403 "browsers may not call lodge's OAuth routes".
  - Firefox 153 ESR sent a CORS preflight, `OPTIONS /oauth/register`, with
    `Origin: moz-extension://…`, and lodge refused that too.
  - The extension declared a host permission on lodge. The spike did not
    record whether Firefox had granted it.
  - Chromium's redirect URI (`https://<id>.chromiumapp.org/`) passed
    registration from a client that sent no `Origin`. Firefox's
    (`https://<hash>.extensions.allizom.org/`) was observed, but not
    registered.
- **The consent page is the gate for every client.** Only an admin approves
  a sign-in or an access request, from lodge's own page
  ([ADR-0023](0023-lodge-issues-agent-access-through-oauth-and-a-consent-page.md)).
  A client that can register and sign in gets nothing until then.

## Decision

- **The OAuth routes and `/gateway/mcp` admit a browser extension's
  `Origin`.** Step 2 of their checks passes a request that has exactly 1
  `Origin` header whose value is 1 of these. Every other `Origin` is still
  403, with the same lines as today:
  - `chrome-extension://` and 32 characters `a` to `p`;
  - `moz-extension://` and a UUID in lower-case hexadecimal, 8-4-4-4-12.
- **The routes are exactly these:**
  - `GET` and `HEAD` on `/.well-known/oauth-authorization-server` and
    `/.well-known/oauth-protected-resource`, with its path forms such as
    `/.well-known/oauth-protected-resource/gateway/mcp`;
  - `POST` on `/oauth/register`, `/oauth/token` and `/oauth/revoke`;
  - `POST`, `GET` and `DELETE` on `/gateway/mcp`.

  `/oauth/authorize`, the consent and grants pages and `/gateway/events`
  are not among them.
- **Nothing else changes for such a request.** It passes the same Host,
  method and peer checks (identity checks a and b), and needs the same
  token, as one without an `Origin`.
- **lodge adds no CORS.** It answers no preflight, and it sends no
  `Access-Control-*` header. The `OPTIONS` method stays refused (405), as
  any method a route does not take. An extension that holds a granted
  host permission on lodge makes its requests without CORS, so it sends
  no preflight.
- **Every other route is unchanged.** The consent and grants pages, the
  shell, `/app/<id>/…`, the content node, `/nats` and the control socket
  keep their checks. An extension's sign-in reaches the consent page as a
  top-level navigation, which the consent routes already admit from any
  site.
- **lodge does not tell 1 extension from another.** Any extension in a
  browser on an allowed device can register and ask for access, as any
  MCP client on that device can. The consent page shows the client's name
  and its redirect URI's origin, and an admin approves or declines.

## Consequences

- An extension signs in and calls an app's tools with no window of its own
  and no new mechanism in lodge. frostmarks' extension is the first.
- The rule "browsers may not call lodge's OAuth routes" becomes "web pages
  may not". A web page still cannot reach these routes with a device's
  tailnet identity: it cannot send an extension's `Origin`.
- Every extension a person installs gets the same reach as a native MCP
  client on that device: it can register a client and put a sign-in or
  access request in front of an admin. It gets no access without an
  admin's approval.
- An extension without a granted host permission on lodge still fails at
  the preflight. The extension asks for that permission before it signs
  in. That Firefox then sends no preflight is not yet observed. The
  implementing step checks it in a real Firefox and Chromium. If a
  browser still sends one, this decision is amended before the change
  merges.
- This is a change on an identity and sign-in path. Its implementation is
  an `L1` path in `.github/risk-paths.json`, and its PR carries
  `risk:high`.
- [lodge-http.md](../specs/lodge-http.md#oauth-routes) changes step 2 of
  the OAuth routes and of the gateway, in the PR that implements this
  decision.

## Alternatives considered

- **Admit only extension origins in a list in lodge's config.** Firefox
  gives each install a random UUID, so every install and reinstall would
  need a new config line before it could sign in. The admin's consent
  already decides which client gets access.
- **Answer CORS preflights for extension origins.** This needs more
  response headers and a new method on routes that write tokens. An
  extension that holds a granted host permission does not need it.
- **Save through a small lodge window instead of a token.** frostmarks'
  save page already does that. Its window is what the extension exists to
  remove.
- **Pair the extension with a code from lodge's control socket.** That
  needs a second way to issue a credential, next to OAuth and the consent
  page.

## References

- Shapes: [specs/lodge-http.md](../specs/lodge-http.md#oauth-routes),
  [specs/oauth.md](../specs/oauth.md)
- Builds on:
  [ADR-0005](0005-browsers-sign-in-with-their-tailnet-identity.md),
  [ADR-0023](0023-lodge-issues-agent-access-through-oauth-and-a-consent-page.md),
  [ADR-0024](0024-agents-reach-apps-on-hearth-through-one-mcp-gateway.md)
- Asked for by: frostmarks'
  [browser extension design](https://github.com/frostyard/frostmarks/blob/main/docs/design/browser-extension.md)
  and its
  [ADR-0010](https://github.com/frostyard/frostmarks/blob/main/docs/adr/0010-save-from-a-browser-extension-that-signs-in-through-lodge.md)
- Built in: frostmarks'
  [plan 0002](https://github.com/frostyard/frostmarks/blob/main/docs/plans/0002-browser-extension.md),
  Phase 1

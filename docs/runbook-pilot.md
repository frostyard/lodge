# Runbook: the pilot of apps on hearth

This runbook checks the pilot of frostyard/core
[ADR-0085](https://github.com/frostyard/core/blob/main/docs/adr/0085-build-new-first-party-apps-on-hearth-with-lodge-as-their-hub.md):
frostmarks, the first app on [frostyard/hearth](https://github.com/frostyard/hearth),
behind lodge as its hub. The pilot has 7 exit criteria, in core's
[plan 0002](https://github.com/frostyard/core/blob/main/docs/plans/0002-org-portfolio-roadmap.md)
(the incubating repositories). Each one is a line below, L1 to L7, in the
same order. Each line has numbered steps, and each step has its expected
result. The run ends with the [record](#record) of each line as pass or
fail. It is Phase 10 of lodge's
[roadmap](plans/0001-roadmap.md#phase-10--the-pilot-run).

The parts that the run uses:

- lodge's OAuth server, consent and grants pages
  ([oauth.md](specs/oauth.md),
  [ADR-0023](adr/0023-lodge-issues-agent-access-through-oauth-and-a-consent-page.md));
- the MCP gateway, `/gateway/mcp`
  ([lodge-http.md](specs/lodge-http.md#the-mcp-gateway),
  [ADR-0024](adr/0024-agents-reach-apps-on-hearth-through-one-mcp-gateway.md));
- the broker and the event subscriptions, `/gateway/events`
  ([lodge-http.md](specs/lodge-http.md#event-subscriptions),
  [ADR-0022](adr/0022-lodge-embeds-a-nats-broker-for-app-events.md));
- frostmarks, lodge's app `marks`
  ([its README](https://github.com/frostyard/frostmarks/blob/main/README.md));
- the agent's maintained MCP client, [pi](https://github.com/earendil-works/pi)
  (`@earendil-works/pi-coding-agent`) 1.8.0, for L1 and L4, and
  MCP Inspector's connection CLI, `mcpdo` 2.17.0, for the second client in
  L5 ([MCP Inspector](https://github.com/modelcontextprotocol/inspector),
  the version [`dev/mcp-e2e/package.json`](../dev/mcp-e2e/package.json)
  pins).

## The 2 client roles

The pilot needs 2 independent MCP clients: the owner's agent, and a second
standard one in L5. The clients this runbook named before 2026-12-08, Pi
Pocket's `mcp` module and pi-pocket-team's events bridge, are retired: both
repositories are archived. The maintained clients today are:

| Capability | Agent: pi 1.8.0 | Second client: mcpdo 2.17.0 |
| --- | --- | --- |
| MCP OAuth, scope `mcp`, loopback redirect | ✓ | ✓ |
| Follows `notifications/tools/list_changed` on an open session | ✓ | ✓ |
| Asks only for the scope it uses | — | — |
| Subscribes on `/gateway/events` | — | — |
| Pulls and acknowledges events on `/nats` | — | — |
| Wakes an agent from an event, and tags the bookmark | — | — |

- Both clients ask for every OAuth scope that lodge advertises, which is
  `mcp` and `events`. That is why the consent page shows both scopes
  checked in L1 and L5: uncheck `events` there, because neither client
  uses it. L4 is the one line that keeps both scopes, to show a principal
  revoke ends both.
- **No maintained client has an events consumer.** A client can sign in
  with scope `events`, but neither of these opens `/gateway/events`, pulls
  its consumer on `/nats`, or wakes an agent. L2's wake is therefore a
  concrete outstanding prerequisite, and the [dated record](#record-of-this-revision-2026-12-08)
  says so. A person, or a CLI tool that runs a tag command, does not pass
  L2: the criterion asks for an agent that an event wakes.

## Who does what

- **The owner** runs every step in a browser on a tailnet device that
  lodge allows, signed in with a login on lodge's admin list. `LODGE` below
  is lodge's name, `lodge.<tailnet>.ts.net`.
- **The agent** is the owner's maintained MCP agent. This revision uses pi
  1.8.0 with the principal `pilot-agent`; the owner tells it what to do in
  its chat. Another maintained agent may take the role if it does the same
  steps, and the record names the client and version that ran.
- **The second client** is MCP Inspector's `mcpdo` 2.17.0, run in a
  terminal by the owner, with the principal `inspector`.
- L3, L6 and L7 need no person and no agent's data: anyone can run them,
  an agent too.

## Before the run

Check each item. A missing item is not a failed line: fix it first.

The grants page is `https://LODGE/oauth/grants`. With lodge v0.6.0 and
later, open it from lodge's shell: select **Agent access**, the key at the
foot of the rail, or on a phone the last row of the switcher (a tap on the
bar opens it). It opens in a new tab
([shell.md](specs/shell.md#agent-access)). With an earlier lodge, type the
address.

1. lodge v0.5.0 or later and frostmarks v0.1.0 or later run on lodge's
   host ([packaging/README.md](../packaging/README.md#update) records the
   release of lodge that the host runs).
   Expected: `https://LODGE` shows Bookmarks in the rail. On lodge's host,
   `lodgectl apps` lists `marks` with version `0.1.0` or later and state
   `up`. Record both versions, for the record's scope notes.
2. The owner's login is a lodge admin.
   Expected: **Agent access** opens the grants page, which lists the
   principals.
   A refusal names the step (`lodgectl allow admin LOGIN`).
3. The agent's gateway entry is on and signed in, and the agent's
   principal holds no grant. If the entry is not there yet, add it once
   and sign in (pi 1.8.0 needs Node.js 22.19 or later):

   ```sh
   npm install -g @earendil-works/pi-coding-agent@1.8.0
   pi mcp add lodge --url https://LODGE/gateway/mcp --description "lodge apps"
   pi mcp login lodge
   ```

   The consent page shows client `pi`, a `principal` field, and the
   scopes `mcp` and `events` both checked, because pi asks for every scope
   lodge advertises. Type `pilot-agent`, uncheck `events`, leave `mcp`
   checked, and approve.
   Expected: `pi mcp list` shows `lodge` connected with 1 tool,
   `request_access`. The grants page lists principal `pilot-agent` with
   client `pi`, scope `mcp`, and no grant item on any app. An approval adds
   items to a grant and never replaces it, so an item from an earlier run
   changes the results of L1. Write down each item that `pilot-agent`
   holds, to ask for it again in [After the run](#after-the-run), and
   select **Remove** on each.
   If the grants page shows scope `mcp events`, the sign-in kept the
   `events` scope: remove that client, and sign in again with `events`
   unchecked.
4. No events client subscribes for the agent.
   Expected: the grants page lists no subscription; a maintained client
   makes none (see [The 2 client roles](#the-2-client-roles)). If an older
   client left a subscription, write down its topic and mode, to subscribe
   again in [After the run](#after-the-run), then delete it
   (`DELETE /gateway/events/<sub>`). A delete ends the events that wait in
   it: let the client read them first if it can.
5. The bookmarklet of frostmarks is in the browser.
   Expected: on any page, it opens `https://LODGE/marks/save?...` in a new
   window. The bookmarklet is in frostmarks' web UI, under
   **Bookmarklet**.
6. 2 folders exist in frostmarks.
   Open `https://LODGE/marks`, and make the folders `/pilot` and `/other`.
   Expected: both folders show in the folder list.

## L1: the agent gets access through the consent page

Done when: the owner tells the agent to get bookmark access; lodge's
consent page shows the requested scopes; the owner narrows and approves;
the agent's bookmark tools appear in its 1 gateway entry with no
configuration change.

1. Tell the agent: "Call `request_access` on the `lodge` MCP server for app
   `marks`, with `marks:read` and `marks:write`, each on folder `/`. Give
   me the consent link."
   Expected: the agent gives a link `https://LODGE/oauth/consent/<id>`.
   pi reaches MCP tools through its codemode by default, so the agent may
   run a short codemode script rather than call a named tool directly.

2. Open the link.
   Expected: lodge's consent page shows client `pi`, principal
   `pilot-agent`, app Bookmarks (`marks`), and 2 items, each checked:
   `marks:read` with folder `/`, and `marks:write` with folder `/`.

3. Narrow: change the folder of both items to `/pilot`. Select
   **Approve**.
   Expected: lodge opens the grants page. Principal `pilot-agent` has a
   grant on `marks` with 2 items, `marks:read` on `/pilot` and
   `marks:write` on `/pilot`.

4. In the same chat, tell the agent: "List the tools of `lodge` again,
   then list the bookmarks in `/pilot`."
   Expected: `request_access` and 11 tools named `marks_<tool>`, such as
   `marks_list_bookmarks`, `marks_search_bookmarks` and
   `marks_update_bookmark`. The list of `/pilot` works (no bookmark yet).
   Nobody changed pi's `mcp.json`, and pi did not sign in again: lodge sent
   `notifications/tools/list_changed` on the open session, and pi follows a
   changed tool list. The successful call in the same chat is the
   observable evidence; `pi mcp list` opens a new connection and is not.

5. Tell the agent: "List the bookmarks in `/other`."
   Expected: a tool error,
   `permission denied: needs marks:read on folder=/other`: the grant does
   not read that folder.

## L2: a saved bookmark wakes the agent, and the agent tags it

Done when: a bookmark saved from the bookmarklet reaches the agent as an
event; with a "now" subscription it wakes the agent, and the agent tags the
bookmark.

**Status: 1 prerequisite is outstanding.** As of 2026-12-08 no maintained
agent client has an events consumer. Pi Pocket's bridge is archived, and
pi 1.8.0 has no code that subscribes, pulls or wakes. The line cannot pass
until a maintained client provides the wake, and this runbook does not
count a person or a CLI tag as a pass.

The missing integration, in concrete terms, is a maintained client for the
agent role that:

1. signs in through lodge's OAuth flow with scope `events`, and unchecks
   `mcp` on the consent page;
2. sends `PUT /gateway/events/<sub>` with
   `{"topic":"marks.bookmark.created"}` and its token
   ([lodge-http.md](specs/lodge-http.md#event-subscriptions));
3. reads the consumer name in the answer, pulls that consumer on `/nats`,
   and acknowledges each event;
4. hands each event to the agent as a turn with the event's subject,
   selector and bookmark ID; and
5. lets the agent call `marks_update_bookmark` with
   `{"id":"<the bookmark>","addTags":["<tag>"]}` through the L1 gateway
   entry.

The client must be maintained, and its own documentation must name the
wake. An extension that a person runs by hand is not the agent waking.

What can be run today, without that client:

- `go test ./internal/events -run 'TestOneFolderOfMany|TestNarrowing|TestRevoke' -v`
  in a checkout of lodge. Expected: `PASS`. These are the broker and
  subscription tests, not a wake.
- CI on `main` at the commit that this revision was checked against:
  [run 47969442241](https://github.com/frostyard/lodge/actions/runs/47969442241),
  green. Its `make test` runs those tests unfiltered.
- The bookmarklet still saves to `/pilot`, and `https://LODGE/marks`
  lists the bookmark. That proves the app side, not the wake.

When a maintained events client exists, run the line as:

1. Tell the agent: "Follow new bookmarks now: subscribe with topic prefix
   `marks.bookmark`, and deliver each event as it arrives (the pilot's
   `now` mode, not a digest). When a new bookmark comes in `/pilot`, add
   the tag `pilot-agent` to it."
   Expected: the client's first call shows its sign-in card or link. On
   lodge's consent page, uncheck `mcp`, leave `events` checked, and
   approve. The client lists 1 subscription on `marks.bookmark`.
2. Save a page with the bookmarklet into `/pilot`.
   Expected: the save page shows the URL and title, and saves the bookmark.
   `https://LODGE/marks` lists it in `/pilot`.
3. Wait 3 minutes (or the client's own wake delay), then look at the
   bookmark. Expected: it has the tag `pilot-agent`, and the agent's
   session shows 1 event with type
   `org.frostyard.marks.bookmark.created` and selector `/pilot`.
4. Check that the agent's own change did not wake it again: the event that
   the tag makes has author `pilot-agent`, and the client drops its own
   author's events.

Delivery is at least once. After a crash or a restart, a wake can carry an
event again, marked `repeat=maybe`, and the agent checks its ID. A repeat
is not a failure. This line uses mode `now` only.

## L3: a grant on 1 folder receives only that folder's events

Done when: a grant that reads 1 folder receives only that folder's events
(an automated test).

1. Open GitHub > frostyard/lodge > Actions > CI, and the last run on
   `main`.
   Expected: green. Its tests include `TestOneFolderOfMany` in
   [internal/events/acceptance_test.go](../internal/events/acceptance_test.go):
   of 100 events in 10 folders, a grant on 1 folder receives exactly that
   folder's 10. `TestNarrowing` and `TestRevoke` are beside it.
   The run at the checked commit is
   [47969442241](https://github.com/frostyard/lodge/actions/runs/47969442241).
2. In a checkout of lodge's `main`, run the tests:

   ```sh
   go test ./internal/events -run 'TestOneFolderOfMany|TestNarrowing|TestRevoke' -v
   ```

   Expected: `PASS` for each. They run the broker and the subscription
   service in the test, not a live lodge.
3. The live corroboration: a subscription on `marks.bookmark.created` that
   reads `/pilot` gets no event from `/other`. That needs the L2 client,
   so it is outstanding with L2. It is not this line's criterion: the
   automated test is.

## L4: a revoke ends the tools and the events together

Done when: revoking the grant removes the tools and ends the event
subscription together.

This line uses a dedicated disposable principal, `pilot-revoke`, in its
own gateway entry, so it never touches `pilot-agent` or `inspector`. The
principal holds both scopes on 1 client, which is what a principal revoke
must end at once.

**Distinguish the 2 removals.** **Remove** on a grant item narrows the
grant and is not this line's check: removing `marks:write` removes the
write tools and leaves the read tools and the events; removing
`marks:read` removes the read tools and the consumer's filters, and leaves
the write tools. Removing every item removes all `marks_<tool>` tools and
leaves a consumer only its resync subject, but the subscription stays
open. **Revoke** on the principal revokes each of its clients (the gateway
entry and any events client), deletes its tokens and grants, closes the
broker connection, and deletes the consumer.

1. Add a second entry, which signs in separately because the name differs,
   and sign in with both scopes:

   ```sh
   pi mcp add lodge-revoke --url https://LODGE/gateway/mcp
   pi mcp login lodge-revoke
   ```

   Expected: the consent page shows client `pi`, principal field, and both
   scopes checked. Type `pilot-revoke`, leave `mcp` and `events` checked,
   and approve. `pi mcp list` shows both `lodge` and `lodge-revoke`
   connected, each with `request_access`.

2. Tell the agent: "On `lodge-revoke`, call `request_access` for app
   `marks` with `marks:read` and `marks:write` on `/pilot`." Open the
   link, keep both items checked, and approve.
   Expected: `lodge-revoke` lists `request_access` and the `marks_*`
   tools. Make 1 write call to a bookmark in `/pilot` with
   `addTags:["pilot-revoke"]`, and see the tag in `https://LODGE/marks`.
   This is the pilot's own bookmark; the cleanup removes it.

3. Open the grants page (**Agent access**), at principal `pilot-revoke`.
   Expected: 1 client, with scope `mcp events`, because both scopes were
   approved on the same sign-in. Select **Revoke**.

4. Check the old authorization, without signing in again. Tell the agent:
   "List the bookmarks in `/pilot` through `lodge-revoke`."
   Expected: the call fails with an auth error, and no tool call works.
   Then in the terminal:

   ```sh
   pi mcp list
   ```

   Expected: `lodge-revoke` is not connected and reports a 401 or that it
   needs sign-in. Do not complete a new sign-in. If a consent page opens,
   close it. The token that the run held is refused; that is the proof.

5. The event half, live: a subscription ends after the revoke, and the
   old `events` token is refused. That needs the L2 client, so it is
   outstanding with L2. The same 3 effects are proved at the broker by
   `go test ./internal/events -run TestRevoke -v`: the connection closes,
   the consumer is gone, and a new connection with the old token is
   refused with `Authorization Violation`. The tool half above is live.

6. Clean up only this principal's things:

   ```sh
   pi mcp logout lodge-revoke
   pi mcp remove lodge-revoke
   ```

   Expected: the stored credentials are deleted before the entry is
   removed (`remove` keeps stored credentials), and the grants page no
   longer lists `pilot-revoke`. The bookmark tag and bookmark are removed
   in [After the run](#after-the-run).

## L5: a second, standard MCP client signs in through the same OAuth flow

Done when: a second, standard MCP client (not pi-pocket) connects through
the same OAuth flow.

The client is MCP Inspector's connection CLI, `mcpdo`, at version
`2.17.0`, the version that [`dev/mcp-e2e/package.json`](../dev/mcp-e2e/package.json)
pins. It declares Node.js `^22.23.4 || ^24.22.1 || >=26.12.1`; check
`node --version` before the run. Lodge's development machine pins Node
24.21.0, below that floor, and `make mcp-e2e` still passed there on
2026-12-08, but that is not a supported choice for this line.

Run it on a computer of the tailnet where the owner's browser runs: its
sign-in comes back to a loopback address on that computer.

1. In a terminal, make a catalog of this run's own, and start the
   sign-in:

   ```sh
   mcpdo() { npx -y -p @modelcontextprotocol/inspector@2.17.0 mcpdo "$@"; }
   mcpdo --version
   c=$(mktemp -d)
   export MCP_CATALOG_PATH=$c/mcp.json
   echo '{"mcpServers":{"lodge":{"type":"http","url":"https://LODGE/gateway/mcp"}}}' > "$MCP_CATALOG_PATH"
   mcpdo connect lodge
   ```

   Expected: `mcpdo --version` prints `2.17.0`, and `connect` opens
   lodge's consent page in the browser, or prints its address: open it.
   The page shows a sign-in for a new client, a field `principal`, and the
   scopes `mcp` and `events` both checked, because Inspector asks for
   every scope lodge advertises. Uncheck `events`, leave `mcp` checked,
   and type `inspector` as the principal. The client's redirect goes to a
   `127.0.0.1` or `localhost` address.

2. Select **Approve**.
   Expected: the browser goes to `mcpdo`'s loopback address, and `mcpdo`
   reports the connection `@lodge`. The grants page lists principal
   `inspector` with 1 client, scope `mcp`.

3. In the same terminal:

   ```sh
   mcpdo connections/show @lodge
   mcpdo @lodge tools/list
   ```

   Expected: the server's name is `lodge`, its capabilities have
   `"listChanged": true`, and the only tool is `request_access`.

4. Ask for read access:

   ```sh
   mcpdo @lodge tools/call request_access '{"app":"marks","items":[{"cap":"marks:read","sel":{"folder":"/pilot"}}]}'
   ```

   Expected: a result with a `url`, `https://LODGE/oauth/consent/<id>`.
   Open it. The page shows client, principal `inspector`, app Bookmarks
   and 1 item, `marks:read` with folder `/pilot`. Select **Approve**.

5. List and call the tools:

   ```sh
   mcpdo @lodge tools/list
   mcpdo @lodge tools/call marks_list_bookmarks '{"folder":"/pilot"}'
   mcpdo @lodge tools/call marks_update_bookmark '{"id":"<a bookmark ID from the list>","addTags":["inspector"]}'
   ```

   Expected: `tools/list` shows `request_access` and the 4 read tools:
   `marks_get_bookmark`, `marks_list_bookmarks`, `marks_list_folders` and
   `marks_search_bookmarks`. The list call returns the bookmarks of
   `/pilot`. The update call fails with
   `Tool 'marks_update_bookmark' not found on server.`
   (`tool_not_found`): Inspector checks the session's list and sends
   nothing. The bookmark's tags do not change.
   A client that sends the call anyway gets lodge's answer,
   `insufficient_scope: principal inspector holds no marks:write for app
   marks: call request_access to ask for it`; the bookmark still does not
   change. Either answer is the observable write denial.

6. Clean up. On the grants page (**Agent access**), at principal
   `inspector`, select **Revoke**. Then check the old authorization
   without a new sign-in:

   ```sh
   mcpdo --stored-auth-only @lodge tools/list
   ```

   Expected: exit status 3, `{"error":{"code":"auth_required","message":"Unauthorized"}}`.
   Then run `mcpdo disconnect lodge --clear-auth` and `mcpdo daemon stop`,
   and remove the catalog (`rm -r "$c"`).

## L6: frostmarks works with no lodge

Done when: the bookmark manager works with no lodge: its daemon, CLI and
stdio MCP.

Run these steps on any Linux computer with Go 1.27.4 or later, with no
lodge on it. They follow
[frostmarks' README](https://github.com/frostyard/frostmarks/blob/main/README.md#use),
in a new temporary directory, with its own state and socket: the run never
touches the bookmarks of a frostmarks that the computer has already.

1. Make the directory, and install the 2 commands of the release in it:

   ```sh
   d=$(mktemp -d)
   mkdir -p "$d/bin"
   GOBIN=$d/bin go install github.com/frostyard/frostmarks/cmd/frostmarksd@v0.3.0
   GOBIN=$d/bin go install github.com/frostyard/frostmarks/cmd/marksctl@v0.3.0
   ```

   Expected: `$d/bin` holds `frostmarksd` and `marksctl`. v0.3.0 was the
   newest release on 2026-12-08; an older `v0.1.0` or later also has these
   commands, and the record names the version.

2. Start the daemon on the directory's state and socket, and use the CLI:

   ```sh
   s=$d/frostmarks.sock
   $d/bin/frostmarksd -state-dir "$d/state" -socket "$s" 2>"$d/daemon.log" &
   pid=$!
   i=0
   until [ -S "$s" ]; do
     i=$((i + 1))
     [ "$i" -le 100 ] || { echo "no socket"; exit 1; }
     sleep 0.1
   done
   $d/bin/marksctl -socket "$s" create-folder /reading
   $d/bin/marksctl -socket "$s" create-bookmark -url https://example.com/ -title Example -folder /reading
   $d/bin/marksctl -socket "$s" list-bookmarks -recursive
   $d/bin/marksctl -socket "$s" search-bookmarks example
   ```

   Expected: `$d/daemon.log` says
   `frostmarksd: serving on <the socket>`, and each command exits 0. The
   folder command prints `/reading`. The list and the search each print 1
   line: the bookmark's ID, `/reading`, `https://example.com/` and
   `Example`, separated by tabs.

3. Use the stdio MCP server, with the client of L5 (the same `mcpdo`
   function) and a catalog in the run's directory:

   ```sh
   export MCP_CATALOG_PATH=$d/mcp.json
   printf '{"mcpServers":{"marks":{"command":"%s","args":["-socket","%s","mcp"]}}}\n' "$d/bin/marksctl" "$s" > "$MCP_CATALOG_PATH"
   mcpdo connect marks
   mcpdo @marks tools/list
   mcpdo @marks tools/call search_bookmarks '{"query":"example"}'
   ```

   Expected: `Tools (11)`, with no prefix, `create_bookmark` to
   `update_bookmark`, and no sign-in. The search returns the bookmark of
   step 2. This step needs Node for `mcpdo`; any other stdio MCP client
   works, and the daemon, CLI and stdio server need only Go.

4. Clean up: run `mcpdo disconnect marks` and `mcpdo daemon stop`, stop
   this run's daemon by its PID (`kill "$pid"; wait "$pid"`), and remove
   only this run's directory (`rm -r "$d"`).

## L7: an outside developer builds the example app from hearth's README

Done when: a developer outside frostyard can build a small example app on
the toolkit from its README alone (the toolkit's example app is built only
from the README's steps).

The owner does not run this line. An outside reader does, and the owner
records the result.

1. Open GitHub > frostyard/hearth > Actions > CI, and the last run on
   `main`.
   Expected: green. hearth's gate builds and tests `examples/notes-lite`
   from a clean checkout, and fails when a code block of
   [its README](https://github.com/frostyard/hearth/blob/main/examples/notes-lite/README.md)
   and its file differ. The run at the checked commit is
   [47641918974](https://github.com/frostyard/hearth/actions/runs/47641918974).
2. Check the README's prerequisites against the toolkit's release. On
   2026-12-08 the README's **What you need** named Go 1.27 or later, buf,
   `protoc-gen-go` from `go install`, and golangci-lint; its
   `go get github.com/frostyard/hearth@latest` resolved to hearth
   `v0.2.0`. The example's `make ci` runs `go vet`, golangci-lint,
   `buf lint`, `buf format`, `go test`, a generation check, the race
   detector, and a manifest diff that is skipped when `BASE` is empty.
   Expected: the reader has each named tool, and the version that
   `@latest` resolves to is written in the notes.
3. The reader's check: a person or an agent with no frostyard context
   gets only the address of hearth's
   [README](https://github.com/frostyard/hearth/blob/main/README.md). In
   an empty directory, with no checkout of hearth, the reader follows
   `examples/notes-lite/README.md` from **What you need** to its end, with
   the version from step 2.
   Expected: `make ci` of the new module passes, and the reader needed
   nothing that the README does not say. Each question or workaround goes
   in the notes of L7.
   This check needs a reader who has not built the example before; an
   agent with the repository checked out cannot stand in.

## After the run

To end the pilot's access, and remove only what the run made:

1. Open the grants page (**Agent access**), and revoke each principal
   that this run made: `pilot-agent`, `pilot-revoke` (L4 already revokes
   it) and `inspector`. A principal revoke deletes its clients, tokens
   and grants, so no item is left to remove.
2. Remove the clients' local state:
   `pi mcp logout lodge`, `pi mcp remove lodge`, and the same for
   `lodge-revoke` if it is still there. For the second client,
   `mcpdo disconnect lodge --clear-auth`, `mcpdo daemon stop`, and remove
   its catalog.
3. If a maintained events client was added for L2, delete its
   subscription (`DELETE /gateway/events/<sub>`), remove its stored
   credentials, and uninstall it. The events of the time between do not
   come back: a new subscription starts at new events.
4. Delete the bookmarks of the run and the folders `/pilot` and `/other`
   in `https://LODGE/marks`. A folder must be empty before its delete.

A new run starts again at [Before the run](#before-the-run): it removes
the grant items that this run left.

## Record

Write 1 row for each line after a run on the live system: the result, the
date, and a note for each failed step (its number and what happened). The
"Done when" text is the acceptance criterion and does not change.

| Line | Done when | Result | Notes |
| --- | --- | --- | --- |
| L1 | Access through the consent page; tools appear with no configuration change | | |
| L2 | A saved bookmark wakes the agent, and it tags the bookmark | | |
| L3 | A grant on 1 folder receives only that folder's events (automated test) | | |
| L4 | A revoke ends the tools and the events together | | |
| L5 | A second, standard MCP client signs in through the same OAuth flow | | |
| L6 | frostmarks works with no lodge | | |
| L7 | An outside developer builds the example app from hearth's README | | |

### Record of this revision, 2026-12-08

This is not a pilot run. It records what was checked while this revision
was written, at lodge `c4c703dc070d7e8330069e77f0aeef8dd7486e28` (the
branch adds only this runbook). Every row is local evidence, a link, or an
outstanding prerequisite; no row claims a live run on lodge's host.

| Line | Result | Scope | Evidence | Outstanding |
| --- | --- | --- | --- | --- |
| L1 | Client mechanics only | `mcp` | [E1](#e1) | The live run against frostmarks on lodge's host, with the owner's agent and model. |
| L2 | Blocked | `events` | [E2](#e2) | The maintained events client and the wake it must provide. |
| L3 | Automated pass | `events` | [E3](#e3) | Live corroboration, which needs L2's client. Not this line's criterion. |
| L4 | Automated pass, and a live tool revoke | `mcp`, `events` | [E4](#e4) | The live event half, which needs L2's client. |
| L5 | Local pass | `mcp` | [E5](#e5) | The live run against frostmarks on lodge's host. |
| L6 | Pass | none | [E6](#e6) | None for this line. |
| L7 | Prerequisites and hearth's gate | none | [E7](#e7) | The outside reader's run. |

#### E1

`make mcp-e2e` in the nsl machine at `c4c703d` built the development build
with its `notelite` app, then ran both clients against `/gateway/mcp`:

- `pi-mcp` signed in with scope `mcp`, called `request_access`, and after
  the approval received `notifications/tools/list_changed` on the same
  session, listed the new tools, and called one. Its line was
  `list_changed (1), the new tools listed on session JJO4TO5XZ3AWZ4D4DWZDVFD7EI`.
- `mcpdo` 2.17.0 did the same on its own session, through the tap in
  `dev/mcp-e2e/tap.mjs`: `Inspector received notifications/tools/list_changed
  on session QQUSY75YHBAUW77AAPC54WUINY`.
- The pi CLI 1.8.0 ran `pi mcp add lodge --url ...`, `pi mcp login lodge`
  and `pi mcp list --json` against the same build. The sign-in registered
  a client, the authorization request carried `scope=mcp+events`, and
  approving only `mcp` gave a connected server with 1 tool,
  `request_access`.
- The app was `notelite`, hearth's example app, not frostmarks. The live
  L1 steps and the 11 `marks_*` tools remain to be run.

#### E2

`go test ./internal/events -run 'TestOneFolderOfMany|TestNarrowing|TestRevoke' -v`
passed at `c4c703d`: 10 of 100 events across 10 folders delivered to a
grant on 1 folder, narrowing, and a revoke that closes the connection,
deletes the consumer, and refuses the old token with
`Authorization Violation`. CI at the same commit,
[47969442241](https://github.com/frostyard/lodge/actions/runs/47969442241),
was green.

The maintained clients were checked against their own source and help: pi
1.8.0's `docs/mcp.md` and code have MCP OAuth and tool-list changes, and no
`/gateway/events`, `/nats`, subscription or wake; `mcpdo` 2.17.0's
`agent-help` and `--help` cover MCP connections and auth only. Pi Pocket's
repositories are archived. No agent event or wake was claimed.

#### E3

The same `go test` as E2 passed all 3 tests. The criterion is that test,
so the line has a reproducible pass; the live corroboration is the part
that waits for E2's client.

#### E4

- `go test ./internal/events -run TestRevoke -v` passed: after a client
  revoke, the broker connection closed, the consumer was gone, and a new
  connection with the old token was refused.
- A principal revoke was run against the development build: `mcpdo` signed
  in as principal `pilot-revoke` with `scope=mcp events`, `request_access`
  granted read on `notelite`, and the grants page's principal **Revoke**
  form was posted. Then
  `mcpdo --stored-auth-only @lodge tools/list` exited 3 with
  `{"error":{"code":"auth_required","message":"Unauthorized"}}`, without a
  new sign-in. The same check applies to `pi mcp list`, which reports
  needs-sign-in and opens no consent page.
- The live event half (a subscription that ends) needs E2's client.

#### E5

Against the development build's `notelite` app, `mcpdo` 2.17.0:

- `--version` printed `2.17.0`; `connections/show @lodge` showed server
  `lodge` and `{"tools":{"listChanged":true}}`;
- after a sign-in and a read-only `request_access` approval, `tools/list`
  showed `request_access`, `notelite_get_note` and
  `notelite_list_notes`;
- a write call was refused with
  `Tool 'notelite_create_note' not found on server.` (`tool_not_found`),
  and the app had no note afterwards. A client that sends the call gets
  lodge's `insufficient_scope: principal ... holds no notelite:write for
  app notelite: call request_access to ask for it`.
- The app was `notelite`, not frostmarks. The live steps, the `marks_*`
  tools and the bookmark's unchanged tags remain to be run.
- `npx -y -p @modelcontextprotocol/inspector@2.17.0 mcpdo --version`
  printed `2.17.0` on Node 24.21.0, below the package's declared floor.

#### E6

With Go 1.27.4, `go install ...@v0.3.0` produced `frostmarksd` and
`marksctl`. On a fresh state directory and socket, the daemon printed
`frostmarksd: serving on ...`, `create-folder` and `create-bookmark`
exited 0, and `list-bookmarks -recursive` and `search-bookmarks example`
each printed the bookmark's ID, `/reading`, `https://example.com/` and
`Example`. `mcpdo` connected to `marksctl mcp` as a stdio server and listed
`Tools (11)`, with no sign-in; `search_bookmarks` returned the bookmark.
The run then stopped the daemon by its PID and removed only its directory.

#### E7

hearth `main` at `2e243951d8f6164365eb4eb2a69e9fca99369326` has a green CI
run, [47641918974](https://github.com/frostyard/hearth/actions/runs/47641918974).
The example at hearth `v0.2.0`, copied from `examples/notes-lite` (the
code blocks the README carries), passed `make ci` with Go 1.27.4,
buf 1.75.0, `protoc-gen-go` from `go install ...@latest`, and
golangci-lint 2.15.0. The outside reader's run is outstanding, and only it
can pass the criterion.

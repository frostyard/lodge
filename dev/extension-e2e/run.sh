#!/bin/sh
# Runs the browser-extension checks' P1-S1 flow (frostmarks'
# docs/plans/0002-browser-extension.md) in the Incus sandbox: an ephemeral
# Debian 13 container with Chromium and Firefox ESR, lodge's development
# build on two loopback ports, the logging forwarder as the browsers' proxy,
# and the harness extension in both browsers.
#
#   make extension-e2e
#
# The runner writes build/extension-e2e/report.{json,md}. A positive run
# requires POST /oauth/register to answer 201 and every checked stage through
# revoke; unchanged lodge refuses register with 403 "browsers may not call
# lodge's OAuth routes", which is reported as a refusal and fails the run.
# P1-S1's baseline run is kept at that step's committed revision.
#
# The sandbox rules are in /var/lib/openbot/OpenBot/Shared/incus-sandbox.md:
# an ephemeral instance, deleted at the end; never stop another one. The
# instance's name belongs to this invocation and its cleanup deletes only an
# instance carrying this run's token, so 2 runs cannot remove each other's.
# The guards run first: guards/instance-guard.sh with a fake incus, then the
# register rule's guards.test.mjs in the instance.
set -eu

repo=$(cd "$(dirname "$0")/../.." && pwd)
. "$repo/dev/extension-e2e/incus-instance.sh"
# The instance name is this invocation's alone: cleanup deletes only the
# instance it launched, and only while its run token is the one it set.
name=$(new_instance_name "${LODGE_E2E_INSTANCE:-lodge-extension-e2e}")
token=$(new_instance_token)
launched=0
port1=${LODGE_E2E_PORT1:-8600}
port2=${LODGE_E2E_PORT2:-8610}
proxy_port=${LODGE_E2E_PROXY_PORT:-8608}
image=${LODGE_E2E_IMAGE:-}
out=$repo/build/extension-e2e

for b in lodge-e2e lodgectl lodge-fakeapp lodge-hearthapp extension-e2e-forwarder; do
	[ -x "$repo/build/$b" ] || { echo "run.sh: build/$b is missing; run make e2e-build build/extension-e2e-forwarder" >&2; exit 1; }
done

# The image: the newest Debian trixie container of the sandbox's remote.
if [ -z "$image" ]; then
	image=$(incus image list minideb: --format json | python3 -c '
import json, sys
images = [i for i in json.load(sys.stdin) if i.get("type") == "container" and "Debian" in (i.get("properties", {}).get("description") or "")]
print(images[0]["fingerprint"] if images else "")')
fi
[ -n "$image" ] || { echo "run.sh: no Debian container image on the minideb remote" >&2; exit 1; }

cleanup() {
	status=$?
	trap - EXIT INT TERM
	if [ "$launched" = 1 ]; then
		instance_delete "$name" "$token"
	fi
	exit "$status"
}
trap cleanup EXIT INT TERM

# The lifecycle guard runs first, against a fake incus: a failed launch must
# delete nothing, and only this invocation's instance may be removed.
sh "$repo/dev/extension-e2e/guards/instance-guard.sh"

echo "run.sh: starting $name ($image)"
if ! instance_launch "$name" "$image" "$token"; then
	echo "run.sh: the launch failed; a partial instance is reclaimed only if it carries this run's token" >&2
	exit 1
fi
launched=1

echo "run.sh: installing Chromium, Firefox ESR and Node"
incus exec "$name" -- env DEBIAN_FRONTEND=noninteractive sh -c '
	apt-get update -q &&
	apt-get install -y -q --no-install-recommends chromium firefox-esr nodejs ca-certificates >/dev/null' >/dev/null

echo "run.sh: staging the build and the harness"
incus exec "$name" -- mkdir -p /srv/lodge/build /srv/lodge/dev /srv/out /srv/runner \
	/srv/ext/chromium /srv/ext/chromium-nogrant /srv/ext/firefox
for b in lodge-e2e lodgectl lodge-fakeapp lodge-hearthapp extension-e2e-forwarder; do
	incus file push "$repo/build/$b" "$name/srv/lodge/build/$b" >/dev/null
done
incus file push "$repo/dev/e2e.sh" "$name/srv/lodge/dev/e2e.sh" >/dev/null
for f in background.js harness.html harness.js; do
	incus file push "$repo/dev/extension-e2e/extension/$f" "$name/srv/ext/$f" >/dev/null
done
for b in chromium firefox; do
	incus file push "$repo/dev/extension-e2e/extension/manifest.$b.json" "$name/srv/ext/$b/manifest.json" >/dev/null
	for f in background.js harness.html harness.js; do
		incus file push "$repo/dev/extension-e2e/extension/$f" "$name/srv/ext/$b/$f" >/dev/null
	done
done
# The negative control: the same extension with no host permission granted.
incus file push "$repo/dev/extension-e2e/extension/manifest.chromium-nogrant.json" \
	"$name/srv/ext/chromium-nogrant/manifest.json" >/dev/null
for f in background.js harness.html harness.js; do
	incus file push "$repo/dev/extension-e2e/extension/$f" "$name/srv/ext/chromium-nogrant/$f" >/dev/null
done
incus file push -r "$repo/dev/extension-e2e/runner/." "$name/srv/runner/" >/dev/null
for f in /srv/ext/background.js /srv/ext/harness.js; do
	incus exec "$name" -- node --check "$f"
done

echo "run.sh: the register and flow guards"
incus exec "$name" -- node --test /srv/runner/guards.test.mjs /srv/runner/flow.test.mjs

base=${LODGE_BASE:-$(git -C "$repo" rev-parse origin/main)}
head=${LODGE_HEAD:-$(git -C "$repo" rev-parse HEAD)}
incus exec "$name" -- sh -c ": > /srv/out/forwarder.jsonl"

echo "run.sh: starting the forwarder and lodge on $port1 and $port2"
incus exec "$name" -- sh -c "
	/srv/lodge/build/extension-e2e-forwarder --listen 127.0.0.1:$proxy_port --log /srv/out/forwarder.jsonl >/srv/out/forwarder.log 2>&1 &
	echo \$! > /srv/out/forwarder.pid
"
# The hearth app's manifest user is a name that is not root: the container
# runs lodge as root, and lodge disables an app whose user is root. Under a
# layout root the app's socket may be lodge's own uid, so the name needs no
# account here.
for p in "$port1" "$port2"; do
	cport=$((p + 1))
	incus exec "$name" -- sh -c "
		LODGE_APP_USER=lodgeapp LODGE_PORT=$p LODGE_CONTENT_PORT=$cport /srv/lodge/dev/e2e.sh /srv/lodge/root-$p >/srv/out/lodge-$p.log 2>&1 &
		echo \$! > /srv/out/lodge-$p.pid
	"
done

# Wait for both lodges, then make the development build's fixed identity an
# admin: the consent page admits only an admin.
i=0
until incus exec "$name" -- sh -c "grep -q '^lodge (development build)' /srv/out/lodge-$port1.log && grep -q '^lodge (development build)' /srv/out/lodge-$port2.log" 2>/dev/null; do
	i=$((i + 1))
	[ "$i" -le 300 ] || { echo "run.sh: lodge did not start:" >&2; incus exec "$name" -- sh -c "cat /srv/out/lodge-*.log" >&2; exit 1; }
	sleep 0.2
done
for p in "$port1" "$port2"; do
	incus exec "$name" -- env LODGE_ROOT="/srv/lodge/root-$p" /srv/lodge/build/lodgectl allow admin e2e@example.com >/dev/null
done

echo "run.sh: running the browser checks"
mkdir -p "$out"
set +e
incus exec "$name" -- env \
	LODGE_ORIGINS="http://127.0.0.1:$port1,http://127.0.0.1:$port2" \
	FORWARDER_LOG=/srv/out/forwarder.jsonl \
	FORWARDER_ADDR="http://127.0.0.1:$proxy_port" \
	EXTENSION_CHROMIUM=/srv/ext/chromium \
	EXTENSION_CHROMIUM_NOGRANT=/srv/ext/chromium-nogrant \
	EXTENSION_FIREFOX=/srv/ext/firefox \
	REPORT_DIR=/srv/out \
	LODGE_BASE="$base" \
	LODGE_HEAD="$head" \
	node --experimental-websocket /srv/runner/main.mjs
status=$?
set -e

incus exec "$name" -- tar -C /srv/out -cf - . | tar -C "$out" -xf -
echo "run.sh: report: $out/report.md"
if [ "$status" -ne 0 ]; then
	echo "run.sh: the browser checks failed; logs:" >&2
	for f in forwarder.log "$out"/lodge-*.log; do
		[ -f "$f" ] && { echo "--- $f" >&2; tail -40 "$f" >&2; }
	done
fi
exit "$status"

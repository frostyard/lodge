#!/bin/sh
# Checks the browser-extension checks' instance lifecycle
# (incus-instance.sh) with a fake incus: a failed launch must delete
# nothing, a successful launch must be deleted with its own token, and an
# instance carrying another run's token must be left alone. It also checks
# that 2 invocations get different names.
#
#   sh dev/extension-e2e/guards/instance-guard.sh
#
# It runs in a temporary directory against the fake, never against the real
# sandbox: no instance is created, stopped or deleted by this check.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
lib=$here/../incus-instance.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/lodge-e2e-guard.XXXXXX")
trap 'rm -rf "$tmp"' EXIT INT TERM

fake=$tmp/incus
cat >"$fake" <<'FAKE'
#!/bin/sh
printf '%s\n' "$*" >>"$FAKE_LOG"
case "$1" in
launch)
	[ "${FAKE_MODE:-ok}" = fail-launch ] && exit 1
	exit 0
	;;
config)
	if [ "${2:-}" = get ]; then
		[ "${FAKE_MODE:-ok}" = foreign ] && echo "another-run" || echo "$FAKE_TOKEN"
	fi
	exit 0
	;;
delete)
	exit 0
	;;
esac
exit 0
FAKE
chmod +x "$fake"
export INCUS=$fake

checks=0
ok() {
	checks=$((checks + 1))
	echo "instance-guard: ok: $1"
}
bad() {
	echo "instance-guard: FAIL: $1" >&2
	exit 1
}

# 2 invocations get different names.
a=$(sh -c ". '$lib'; new_instance_name e2e")
b=$(sh -c ". '$lib'; new_instance_name e2e")
[ "$a" != "$b" ] || bad "2 invocations got the same instance name: $a"
ok "each invocation gets its own name ($a, $b)"

# A failed launch deletes nothing.
if (
	FAKE_LOG=$tmp/fail.log
	FAKE_MODE=fail-launch
	FAKE_TOKEN=unused
	export FAKE_LOG FAKE_MODE FAKE_TOKEN
	: >"$FAKE_LOG"
	. "$lib"
	name=$(new_instance_name e2e)
	instance_launch "$name" image "token-$name" && exit 1
	instance_delete "$name" "token-$name"
	exit 0
); then
	grep -q '^delete' "$tmp/fail.log" && bad "a failed launch called delete"
	ok "a failed launch deletes nothing"
else
	bad "a failed launch was not reported as a failure"
fi

# A successful launch is deleted once, by its own name and token.
if (
	FAKE_LOG=$tmp/ok.log
	FAKE_MODE=ok
	FAKE_TOKEN=
	export FAKE_LOG FAKE_MODE
	: >"$FAKE_LOG"
	. "$lib"
	name=$(new_instance_name e2e)
	token="token-$name"
	FAKE_TOKEN=$token
	export FAKE_TOKEN
	instance_launch "$name" image "$token" || exit 1
	instance_delete "$name" "$token"
	exit 0
); then
	launched=$(awk '/^launch /{print $NF}' "$tmp/ok.log")
	deleted=$(awk '/^delete -f /{print $3}' "$tmp/ok.log")
	[ -n "$launched" ] || bad "the fake launch logged no instance name"
	[ "$launched" = "$deleted" ] || bad "deleted $deleted instead of the launched $launched"
	[ "$(grep -c '^delete -f ' "$tmp/ok.log")" = 1 ] || bad "the owned instance was not deleted exactly once"
	grep -q "^launch --ephemeral --config user.owner=lodge --config user.run=" "$tmp/ok.log" ||
		bad "the launch carries no owner or run token"
	ok "an owned instance is deleted exactly once"
else
	bad "the launch or the delete of an owned instance failed"
fi

# Another run's instance (a different token) is left alone.
if (
	FAKE_LOG=$tmp/foreign.log
	FAKE_MODE=foreign
	FAKE_TOKEN=unused
	export FAKE_LOG FAKE_MODE FAKE_TOKEN
	: >"$FAKE_LOG"
	. "$lib"
	instance_delete "e2e-someone-else" "token-mine"
	exit 0
); then
	grep -q '^delete' "$tmp/foreign.log" && bad "another run's instance was deleted"
	ok "another run's instance is left alone"
else
	bad "the foreign-instance check did not finish"
fi

# No token or no name deletes nothing.
if (
	FAKE_LOG=$tmp/none.log
	FAKE_MODE=ok
	FAKE_TOKEN=
	export FAKE_LOG FAKE_MODE FAKE_TOKEN
	: >"$FAKE_LOG"
	. "$lib"
	instance_delete "" ""
	instance_delete "e2e-x" ""
	exit 0
); then
	grep -q '^delete' "$tmp/none.log" && bad "a delete without a name and token was attempted"
	ok "a delete without a name and token does nothing"
else
	bad "the empty-token check did not finish"
fi

echo "instance-guard: $checks checks passed"

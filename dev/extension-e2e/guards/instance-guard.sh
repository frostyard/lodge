#!/bin/sh
# Checks the browser-extension checks' instance lifecycle
# (incus-instance.sh) with a fake incus: a failed launch must delete
# nothing of another run's, a partial instance that carries this run's token
# must be reclaimed, a successful launch must be deleted with its own token,
# and an instance carrying another run's token must be left alone. It also
# checks that 2 invocations get different names and tokens.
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
	case "${FAKE_MODE:-ok}" in
	fail-launch | partial | partial-foreign) exit 1 ;;
	esac
	exit 0
	;;
config)
	if [ "${2:-}" = get ]; then
		case "${FAKE_MODE:-ok}" in
		partial) echo "$FAKE_TOKEN" ;;
		absent) exit 1 ;;
		fail-launch | foreign | partial-foreign) echo "another-run" ;;
		*) echo "$FAKE_TOKEN" ;;
		esac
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

# 2 invocations get different names, and the token is independent of them.
a=$(sh -c ". '$lib'; new_instance_name e2e")
b=$(sh -c ". '$lib'; new_instance_name e2e")
[ "$a" != "$b" ] || bad "2 invocations got the same instance name: $a"
ok "each invocation gets its own name ($a, $b)"

t1=$(sh -c ". '$lib'; new_instance_token")
t2=$(sh -c ". '$lib'; new_instance_token")
[ "$t1" != "$t2" ] || bad "2 invocations got the same token: $t1"
[ "$t1" != "$a" ] || bad "the token is the instance name, not independent of it"
case $t1 in
[0-9a-f][0-9a-f]*) ;;
*) bad "the token is not hexadecimal: $t1" ;;
esac
ok "each invocation gets an independent token ($t1)"

# A failed launch that left nothing of ours deletes nothing.
if (
	FAKE_LOG=$tmp/fail.log
	FAKE_MODE=fail-launch
	FAKE_TOKEN=unused
	export FAKE_LOG FAKE_MODE FAKE_TOKEN
	: >"$FAKE_LOG"
	. "$lib"
	name=$(new_instance_name e2e)
	instance_launch "$name" image "token-$name" && exit 1
	exit 0
); then
	grep -q '^delete' "$tmp/fail.log" && bad "a failed launch deleted another run's instance"
	ok "a failed launch deletes nothing it does not own"
else
	bad "a failed launch was not reported as a failure"
fi

# A partial instance that carries this run's token is reclaimed.
if (
	FAKE_LOG=$tmp/partial.log
	FAKE_MODE=partial
	FAKE_TOKEN=
	export FAKE_LOG FAKE_MODE FAKE_TOKEN
	: >"$FAKE_LOG"
	. "$lib"
	name=$(new_instance_name e2e)
	token=$(new_instance_token)
	FAKE_TOKEN=$token
	export FAKE_TOKEN
	instance_launch "$name" image "$token" && exit 1
	[ "$(grep -c '^delete -f ' "$FAKE_LOG")" = 1 ] || exit 1
	launched=$(awk '/^launch /{print $NF}' "$FAKE_LOG")
	deleted=$(awk '/^delete -f /{print $3}' "$FAKE_LOG")
	[ "$launched" = "$deleted" ] || exit 1
	exit 0
); then
	ok "a partial instance that carries this run's token is reclaimed"
else
	bad "a partial instance of this run was not reclaimed"
fi

# A partial instance with another run's token is left alone: the fake in
# partial-foreign mode fails the launch and reports another token.
if (
	FAKE_LOG=$tmp/partial-foreign.log
	FAKE_MODE=partial-foreign
	FAKE_TOKEN=another-run
	export FAKE_LOG FAKE_MODE FAKE_TOKEN
	: >"$FAKE_LOG"
	. "$lib"
	name=$(new_instance_name e2e)
	instance_launch "$name" image "$(new_instance_token)" && exit 1
	exit 0
); then
	grep -q '^delete' "$tmp/partial-foreign.log" && bad "a partial instance with another token was reclaimed"
	ok "a partial instance with another run's token is left alone"
else
	bad "the partial-foreign check did not finish"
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

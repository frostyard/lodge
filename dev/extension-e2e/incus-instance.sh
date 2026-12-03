# The ephemeral Incus instance of the browser-extension checks: its name, its
# launch, and the delete that removes only the instance this invocation
# launched (run.sh sources this; guards/instance-guard.sh checks it against a
# fake incus).
#
# Why 1 file: cleanup must never remove another run's instance, so the name
# is unique to the invocation and the delete proves ownership with the token
# the launch put in the instance's config.

# new_instance_name BASE prints the name for this invocation:
# BASE-<pid>-<seconds>. 2 runs, concurrent or not, never share a name.
new_instance_name() {
	printf '%s-%s-%s' "$1" "$$" "$(date +%s)"
}

# new_instance_token prints this invocation's ownership token: 16 random
# bytes. It is independent of the instance name, so an instance that merely
# has the same name is not mistaken for this run's.
new_instance_token() {
	od -An -N16 -tx1 /dev/urandom | tr -d ' \n'
}

# instance_launch NAME IMAGE TOKEN launches the ephemeral instance, with the
# invocation's token and owner in its config. If Incus fails, the launch may
# still have created the instance before failing to start it: reclaim it only
# when it carries this invocation's token, and report failure either way.
instance_launch() {
	name=$1
	image=$2
	token=$3
	if ${INCUS:-incus} launch --ephemeral \
		--config user.owner=lodge \
		--config "user.run=$token" \
		"minideb:$image" "$name" >/dev/null; then
		return 0
	fi
	instance_delete "$name" "$token"
	return 1
}

# instance_delete NAME TOKEN deletes the instance only if it is the one this
# invocation launched: its config carries TOKEN. An instance that is gone,
# or that carries another token, is left alone.
instance_delete() {
	name=$1
	token=$2
	[ -n "$name" ] && [ -n "$token" ] || return 0
	got=$(${INCUS:-incus} config get "$name" user.run 2>/dev/null || true)
	[ "$got" = "$token" ] || return 0
	${INCUS:-incus} delete -f "$name" >/dev/null 2>&1 || true
}

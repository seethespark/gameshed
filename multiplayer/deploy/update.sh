#!/bin/bash
# Keeps the multiplayer service up to date with GitHub: production with the vercel branch, preview
# with main. A timer runs it every two minutes, as root. By hand: gameshed-multiplayer-update
#
# It asks GitHub and is never told by it, so the server needs no token, no key and no open port. The
# source is fetched and built by a user that can do nothing else. Only the finished program is
# installed, and it runs as another such user. If it isn't healthy, the one before it is put back, and
# that commit isn't tried again.
#
# A change that leaves the program the same doesn't restart it, so most merges never touch a game.
set -uo pipefail

REPO=${REPO:-https://github.com/seethespark/gameshed.git}
SETTINGS=${SETTINGS:-/etc/gameshed-multiplayer}
PROGRAMS=${PROGRAMS:-/opt/gameshed-multiplayer}
BUILD=${BUILD:-/var/lib/gameshed-build}
BUILDER=${BUILDER-gameshed-build} # empty to build as whoever runs this, for the test
HEALTHY_WITHIN=${HEALTHY_WITHIN:-20}

say() { echo "$instance: $*"; }

as_builder() {
	if [ -z "$BUILDER" ]; then
		"$@"
	else
		runuser -u "$BUILDER" -- env -i HOME="$BUILD" PATH="$PATH" GIT_TERMINAL_PROMPT=0 ${HTTPS_PROXY:+HTTPS_PROXY="$HTTPS_PROXY"} "$@"
	fi
}

healthy() {
	local port=$1 n
	for ((n = 0; n < HEALTHY_WITHIN; n++)); do
		sleep 1
		[ "$(curl -fsS -m 2 "http://localhost:$port/healthz" 2>/dev/null | tr -d '[:space:]')" = ok ] && return 0
	done
	return 1
}

# point makes a release the current one, in one step.
point() {
	ln -sfn "releases/$1" "$PROGRAMS/$instance/next" && mv -T "$PROGRAMS/$instance/next" "$PROGRAMS/$instance/current"
}

update() {
	local branch port home=$PROGRAMS/$instance
	case $instance in
	production) branch=vercel ;;
	preview) branch=main ;;
	*)
		say "is neither production nor preview, so it is left alone"
		return 1
		;;
	esac
	port=$(sed -n 's/^MULTIPLAYER_ADDR=.*:\([0-9]*\)$/\1/p' "$SETTINGS/$instance.env")
	[ -n "$port" ] || {
		say "MULTIPLAYER_ADDR isn't set"
		return 1
	}
	grep -q '^MULTIPLAYER_TICKET_KEY=.' "$SETTINGS/$instance.env" || {
		say "waiting for MULTIPLAYER_TICKET_KEY"
		return 0
	}

	local want
	want=$(as_builder git ls-remote "$REPO" "refs/heads/$branch" | cut -f1)
	[[ $want =~ ^[0-9a-f]{40}$ ]] || {
		say "GitHub couldn't be asked about $branch"
		return 1
	}
	[ "$want" = "$(cat "$home/seen" 2>/dev/null)" ] && return 0

	local source=$BUILD/$instance
	as_builder rm -rf "${BUILD:?}/${instance:?}" &&
		as_builder git init -q "$source" &&
		as_builder git -C "$source" fetch -q --depth 1 "$REPO" "$want" &&
		as_builder git -C "$source" -c advice.detachedHead=false checkout -q FETCH_HEAD || {
		say "couldn't fetch ${want:0:12}"
		return 1
	}
	# The same source always makes the same program, whatever commit it came from.
	if ! as_builder env GOTOOLCHAIN=auto CGO_ENABLED=0 GOFLAGS=-mod=readonly \
		go build -C "$source/multiplayer" -trimpath -buildvcs=false -ldflags='-s -w' -o "$source/program" ./cmd/multiplayer; then
		say "${want:0:12} doesn't build, so nothing was changed"
		echo "$want" >"$home/seen"
		return 1
	fi

	local before=""
	[ -L "$home/current" ] && before=$(basename "$(readlink "$home/current")")
	if [ -n "$before" ] && cmp -s "$source/program" "$home/current/multiplayer"; then
		say "${want:0:12} leaves the service as it was"
		echo "$want" >"$home/seen"
		return 0
	fi
	mkdir -p "$home/releases/$want" &&
		install -m 755 "$source/program" "$home/releases/$want/multiplayer" &&
		point "$want" || {
		say "couldn't install ${want:0:12}"
		return 1
	}
	echo "$want" >"$home/seen"
	if systemctl restart "gameshed-multiplayer@$instance" && healthy "$port"; then
		say "now running ${want:0:12}, from $branch"
	elif [ -n "$before" ] && [ "$before" != "$want" ]; then
		say "${want:0:12} isn't healthy: going back to ${before:0:12}"
		point "$before"
		systemctl restart "gameshed-multiplayer@$instance"
		healthy "$port" || say "and ${before:0:12} isn't healthy either"
		return 1
	else
		say "${want:0:12} isn't healthy, and there is nothing to go back to"
		return 1
	fi
	# Keep this one and the two before it.
	local old
	ls -1t "$home/releases" | tail -n +4 | while read -r old; do
		rm -rf "${PROGRAMS:?}/${instance:?}/releases/${old:?}"
	done
}

mkdir -p "$PROGRAMS"
exec 9>"$PROGRAMS/.lock"
flock -n 9 || {
	echo "already running"
	exit 0
}
failed=0
for file in "$SETTINGS"/*.env; do
	[ -e "$file" ] || continue
	instance=$(basename "$file" .env)
	mkdir -p "$PROGRAMS/$instance"
	update || failed=1
done
exit $failed

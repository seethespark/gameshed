#!/bin/bash
# Tests update.sh against a pretend GitHub and a pretend systemctl. The programs it builds are real.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d)
port=18093
stop() {
	if [ -e "$T/pid" ]; then kill "$(cat "$T/pid")" 2>/dev/null || true; fi
	rm -rf "${T:?}"
}
trap stop EXIT

mkdir -p "$T/bin" "$T/settings" "$T/build" "$T/repo/multiplayer/cmd/multiplayer"
cat >"$T/bin/systemctl" <<EOF
#!/bin/bash
echo "\$*" >>"$T/restarts"
[ -e "$T/pid" ] && kill "\$(cat "$T/pid")" 2>/dev/null
sleep 0.3
setsid "$T/programs/preview/current/multiplayer" >/dev/null 2>&1 9>&- &
echo \$! >"$T/pid"
EOF
chmod +x "$T/bin/systemctl"
export PATH="$T/bin:$PATH" REPO="$T/repo" SETTINGS="$T/settings" PROGRAMS="$T/programs" BUILD="$T/build" BUILDER='' HEALTHY_WITHIN=4
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
printf 'MULTIPLAYER_ADDR=localhost:%s\nMULTIPLAYER_TICKET_KEY=\n' $port >"$T/settings/preview.env"

git init -q -b main "$T/repo"
git -C "$T/repo" config uploadpack.allowAnySHA1InWant true
printf 'module x\n\ngo 1.26\n' >"$T/repo/multiplayer/go.mod"
program() { # one that says $1 at /which, and is healthy if $2 is ok
	cat >"$T/repo/multiplayer/cmd/multiplayer/main.go" <<EOF
package main

import "net/http"

func main() {
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("$2")) })
	http.HandleFunc("/which", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("$1")) })
	http.ListenAndServe("localhost:$port", nil)
}
EOF
}
commit() { git -C "$T/repo" add -A && git -C "$T/repo" commit -qm "$1"; }
running() { curl -fsS "http://localhost:$port/which"; }
restarts() { if [ -e "$T/restarts" ]; then wc -l <"$T/restarts" | tr -d ' '; else echo 0; fi; }
is() {
	if [ "$2" = "$3" ]; then
		echo "ok   $1"
	else
		echo "FAIL $1: got '$2', want '$3'"
		exit 1
	fi
}
update() { "$here/update.sh" >"$T/said" 2>&1; }
fails() {
	if update; then
		echo "FAIL $1 was a success"
		exit 1
	fi
}

program one ok
commit one
update
is "waits for a key" "$(cat "$T/said")" "preview: waiting for MULTIPLAYER_TICKET_KEY"
sed -i 's/KEY=$/KEY=k/' "$T/settings/preview.env"
update
is "installs the first" "$(running)" one
update
is "does nothing when nothing has changed" "$(restarts)" 1
echo more >"$T/repo/README.md"
commit "a page elsewhere"
update
is "doesn't restart for a change elsewhere" "$(restarts)" 1
program two ok
commit two
update
is "installs the next" "$(running)" two
program three ill
commit three
fails "an unhealthy one"
is "goes back from an unhealthy one" "$(running)" two
n=$(restarts)
update
is "doesn't try it again" "$(restarts)" "$n"
echo nonsense >>"$T/repo/multiplayer/cmd/multiplayer/main.go"
commit four
fails "one that doesn't build"
is "leaves the one before running" "$(running)" two
for i in five six seven eight; do
	program $i ok
	commit $i
	update
done
is "carries on afterwards" "$(running)" eight
is "keeps three" "$(ls "$T/programs/preview/releases" | wc -l | tr -d ' ')" 3
cp "$T/settings/preview.env" "$T/settings/other.env"
fails "an unknown instance"
is "leaves an unknown one alone" "$(running)" eight

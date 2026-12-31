#!/usr/bin/env bash
# Tests github-secrets.sh and deploy-files.sh together, against a pretend GitHub and a pretend server: what
# leaves one machine must arrive on the other exactly, and nothing secret may be shown on the way.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d)
trap 'rm -rf "${T:?}"' EXIT
fail() {
	echo "FAIL $1"
	exit 1
}
mkdir -p "$T/bin" "$T/hub" "$T/server" "$T/mine/scripts" "$T/mine/home/.ssh" "$T/runner/scripts" "$T/runner/home/.ssh"
cp "$here"/{github-secrets,deploy-files}.sh "$T/mine/scripts"
cp "$here"/{github-secrets,deploy-files}.sh "$T/runner/scripts"

cat >"$T/bin/gh" <<EOF
#!/bin/bash
echo "gh \$*" >>"$T/commands"
case "\$1 \$2" in
"secret set") [ -p /dev/stdin ] || { echo "bad file descriptor"; exit 1; } # as gh from a snap does with a file in ~/.ssh
	v=\$(cat); [ "\$4" = --env ] && printf %s "\$v" >"$T/hub/\$5.\$3" ;; # like gh, drops the last newline
"api -X") case "\$*" in *"--input -") cat >/dev/null ;; esac; case "\$3 \$4" in "POST "*) echo "\${6#name=}" >"$T/hub/\$(echo "\$4" | cut -d/ -f5).branches" ;; esac ;;
"api repos"*) cat "$T/hub/\$(echo "\$2" | cut -d/ -f5).branches" 2>/dev/null || true ;;
esac
EOF
cat >"$T/bin/ssh" <<EOF
#!/bin/bash
echo "ssh \$*" >>"$T/commands"
[ "\${*: -1}" = true ] || HOME="$T/server" bash -c "\${*: -1}"
EOF
chmod +x "$T/bin"/*
export PATH="$T/bin:$PATH"

live=$(printf livekey | base64) trial=$(printf trialkey | base64) # made up
pass='p$a&s%2Fs"w=#1'
printf 'DATABASE_URL_OLD=no\nDATABASE_URL=postgres://owner:%s@db.invalid:5432/live?sslmode=require  \nDATABASE_URL=second\nAPP_ENV=production\nENCRYPTION_KEY=%s\n' "$pass" "$live" >"$T/mine/.env.production"
printf 'export DATABASE_URL="postgres://owner:trial-pass@db.invalid/trial"\nENCRYPTION_KEY=%s\n' "$trial" >"$T/mine/.env.preview"
printf 'SERVER=root@192.0.2.7\nSSH_KEY=~/.ssh/mine\n' >"$T/mine/.env.multiplayer"

secrets() { (cd "$T/mine" && HOME="$T/mine/home" scripts/github-secrets.sh) >"$T/said" 2>&1; }
if secrets; then fail "went on with a server this machine hasn't met"; fi
[ ! -e "$T/hub/deploy-preview.DATABASE_URL" ] || fail "sent secrets before checking"
# ssh-keygen reads the real home folder's known_hosts, whatever HOME says, so it is told where to look.
ssh-keygen -q -t ed25519 -N '' -f "$T/hostkey"
echo "192.0.2.7 $(cut -d' ' -f1,2 "$T/hostkey.pub")" >"$T/mine/home/.ssh/known_hosts"
cat >"$T/bin/ssh-keygen" <<EOF
#!/bin/bash
if [ "\$1" = -F ]; then exec "$(command -v ssh-keygen)" "\$@" -f "$T/mine/home/.ssh/known_hosts"; fi
exec "$(command -v ssh-keygen)" "\$@"
EOF
chmod +x "$T/bin/ssh-keygen"
secrets || { cat "$T/said"; fail "github-secrets"; }
secrets || fail "github-secrets a second time"
[ "$(cat "$T/hub/deploy-preview.branches" "$T/hub/deploy-production.branches" | xargs)" = "main vercel" ] || fail "the branches"
[ "$(grep -c '^restrict ssh-ed25519' "$T/server/.ssh/authorized_keys")" = 1 ] || fail "the server's keys"
echo "ok   sends the secrets, and twice changes nothing"

echo 'feat/*' >>"$T/hub/deploy-preview.branches"
rm "$T/hub/deploy-preview.DATABASE_URL"
if secrets || [ -e "$T/hub/deploy-preview.DATABASE_URL" ]; then fail "sent secrets that another branch could read"; fi
echo main >"$T/hub/deploy-preview.branches"
secrets
echo "ok   sends nothing another branch could read"

arrive() { # environment
	(
		cd "$T/runner"
		for n in DATABASE_URL ENCRYPTION_KEY SERVER SERVER_KEY SERVER_KNOWN_AS; do
			export $n="$(cat "$T/hub/deploy-$1.$n" 2>/dev/null)"
		done
		GITHUB_ACTIONS=true HOME="$T/runner/home" scripts/deploy-files.sh "$1"
	) >"$T/arrived" 2>&1
}
arrive production || { cat "$T/arrived"; fail "deploy-files"; }
[ "$(grep ^DATABASE_URL= "$T/runner/.env.production")" = "DATABASE_URL=postgres://owner:$pass@db.invalid:5432/live?sslmode=require" ] || fail "the database's address changed on the way"
grep -qx "ENCRYPTION_KEY=$live" "$T/runner/.env.production" || fail "the key changed on the way"
[ ! -e "$T/runner/.env.preview" ] || fail "wrote the other environment's file"
cmp "$T/mine/home/.ssh/gameshed-github" "$T/runner/home/.ssh/gameshed-github" || fail "the SSH key changed on the way"
cmp "$T/mine/home/.ssh/known_hosts" "$T/runner/home/.ssh/known_hosts" || fail "the server's identity changed on the way"
(cd "$T/runner" && . ./.env.multiplayer && [ "$SERVER" = root@192.0.2.7 ]) || fail "the server's address"
echo "ok   everything arrives as it left"

for h in 192.0.2.7 db.invalid "${pass/\%/%25}"; do grep -qxF "::add-mask::$h" "$T/arrived" || fail "part of a secret isn't hidden"; done
grep -v '^::add-mask::' "$T/arrived" >"$T/shown"
if grep -qE "db\.invalid|192\.0\.2\.7|$live|$trial|PRIVATE" "$T/shown" "$T/said" "$T/commands" && grep -hE "db\.invalid|$live|$trial|PRIVATE" "$T/shown" "$T/said" "$T/commands"; then fail "showed a secret"; fi
echo "ok   shows nothing secret"

rm "$T/hub/deploy-production.ENCRYPTION_KEY" "$T/runner/.env.production"
if arrive production; then fail "went on without the encryption key"; fi
[ ! -e "$T/runner/.env.production" ] || fail "wrote a file without the encryption key"
grep -q 'has no ENCRYPTION_KEY' "$T/arrived" || fail "didn't say what is missing"
echo "ok   stops without the encryption key"

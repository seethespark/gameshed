#!/usr/bin/env bash
# Writes the .env files and SSH key that `make preview`, `make production` and `make multiplayer-server`
# read, from GitHub's secrets. .github/workflows/deploy.yml runs it, and nothing else should: on your own
# machine it would write over your files.
#
# Only one environment's file is written, so make multiplayer-server leaves the other alone.
set -euo pipefail
cd "$(dirname "$0")/.."
site=${1:-}
[[ $site = preview || $site = production ]] || { echo "usage: deploy-files.sh preview|production"; exit 2; }
[ "${GITHUB_ACTIONS:-}" = true ] || { echo "This is only for GitHub Actions."; exit 1; }

missing=""
for n in DATABASE_URL ENCRYPTION_KEY SERVER SERVER_KEY SERVER_KNOWN_AS; do
	[ -n "${!n:-}" ] || missing="$missing $n"
done
# Stopping matters most for ENCRYPTION_KEY: make would make a new one, which can't read stored settings.
[ -z "$missing" ] || {
	echo "::error::GitHub's deploy-$site environment has no$missing. On the development machine, run: make github-secrets"
	exit 1
}

# This repository's logs are public. GitHub hides each secret as a whole, but an error can show a part.
python3 - <<'PY'
import os, re, socket
from urllib.parse import unquote
hide = {os.environ["SERVER"].split("@")[-1]}
url = os.environ["DATABASE_URL"].strip().strip("\"'")
hide.add(url)
m = re.match(r"[a-z]+://(?:([^:@/]*)(?::(.*))?@)?(\[[^\]]*\]|[^:/?@]*)", url)
if m:
    for part in m.group(2), m.group(3):
        hide |= {part or "", unquote(part or "")}
hide |= set(re.findall(r"(?:^|\s)(?:host|password)=(\S+)", url))
hide.add(os.environ["ENCRYPTION_KEY"].strip().strip("\"'"))
for name in list(hide):
    if re.fullmatch(r"[A-Za-z0-9.-]+\.[A-Za-z0-9.-]+", name):
        try:
            hide |= {a[4][0] for a in socket.getaddrinfo(name, None)}
        except OSError:
            pass
for h in sorted(hide):
    if len(h) > 3:
        print("::add-mask::" + h.replace("%", "%25"))
PY

umask 077
printf 'APP_ENV=%s\nDATABASE_URL=%s\nENCRYPTION_KEY=%s\n' "$site" "$DATABASE_URL" "$ENCRYPTION_KEY" >".env.$site"
mkdir -p ~/.ssh
printf '%s\n' "$SERVER_KEY" >~/.ssh/gameshed-github
printf '%s\n' "$SERVER_KNOWN_AS" >>~/.ssh/known_hosts
{
	printf 'SERVER=%q\n' "$SERVER"
	cat <<'EOF'
SSH_KEY=~/.ssh/gameshed-github
PRODUCTION_NAME=play.gameshed.fun
PRODUCTION_SITE=https://gameshed.fun
PREVIEW_NAME=play-preview.gameshed.fun
PREVIEW_SITE=https://preview.gameshed.fun
EOF
} >.env.multiplayer
echo "Ready to set up $site."

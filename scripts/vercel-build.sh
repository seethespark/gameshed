#!/usr/bin/env bash
# Builds the server from only what Vercel is sent once its Root Directory setting is website: the
# files in git under website/, less what website/.vercelignore leaves out.
set -euo pipefail
cd "$(dirname "$0")/../website"

sent="$(mktemp -d)"
trap 'rm -rf "${sent:?}"' EXIT

git ls-files -z | tar --create --null --files-from=- | tar --extract --directory="$sent"
cd "$sent"
# A throwaway repository, so that git reads .vercelignore from the top of what is sent.
git init -q
git add -f -A
git ls-files -z --cached --ignored --exclude-from=.vercelignore | xargs -0 -r rm -f --
rm -rf .git
GOFLAGS=-buildvcs=false go build -o server .
echo "ok: the server builds from what Vercel is sent"

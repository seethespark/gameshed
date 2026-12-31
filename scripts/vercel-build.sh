#!/usr/bin/env bash
# Builds the server from only the files Vercel is sent: those in git, less what .vercelignore leaves out.
set -euo pipefail
cd "$(dirname "$0")/.."

sent="$(mktemp -d)"
trap 'rm -rf "${sent:?}"' EXIT

comm -23 <(git ls-files | sort) <(git ls-files --cached --ignored --exclude-from=.vercelignore | sort) \
  | tar --create --files-from=- | tar --extract --directory="$sent"
cd "$sent"
GOFLAGS=-buildvcs=false go build -o server .
echo "ok: the server builds from what Vercel is sent"

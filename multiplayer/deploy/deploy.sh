#!/bin/bash
# Sets up the multiplayer server from this machine, for the live site and the preview. Run it with
# `make multiplayer-server`, as often as you like: it changes only what is different. After that the
# server updates itself: preview when main changes, production when vercel does.
#
# It needs .env.production and .env.preview (make production, make preview), for each site's key, and
# .env.multiplayer, which it makes for you to fill in the first time.
set -euo pipefail
cd "$(dirname "$0")/../.."

config=.env.multiplayer
if [ ! -e "$config" ]; then
	cat >"$config" <<'EOF'
# Where the multiplayer service runs. Never committed.
SERVER=root@the-server
SSH_KEY=~/.ssh/the-key
PRODUCTION_NAME=play.gameshed.fun
PRODUCTION_SITE=https://gameshed.fun
PREVIEW_NAME=play-preview.gameshed.fun
# The address of the preview of main, exactly as a browser shows it.
PREVIEW_SITE=https://the-preview-site
EOF
	echo "Fill in $config, then run this again."
	exit 1
fi
# shellcheck disable=SC1090
. "./$config"
case "${SERVER:-the-server} ${SSH_KEY:-the-key} ${PREVIEW_SITE:-the-preview-site}" in
*the-server* | *the-key* | *the-preview-site*)
	echo "Fill in SERVER, SSH_KEY and PREVIEW_SITE in $config."
	exit 1
	;;
esac

safe='^[A-Za-z0-9:/._-]+$' # these become part of a command on the server
install=""
for i in preview production; do
	[ -e ".env.$i" ] || {
		echo "There is no .env.$i, so $i is left out."
		continue
	}
	if [ $i = preview ]; then name=$PREVIEW_NAME site=$PREVIEW_SITE; else name=$PRODUCTION_NAME site=$PRODUCTION_SITE; fi
	key=$(go -C website run ./cmd/gameshed-admin "-$i" multiplayer-key)
	[[ $name =~ $safe && $site =~ $safe && $key =~ $safe ]] || {
		echo "The name, site or key for $i isn't one: see $config."
		exit 1
	}
	install="$install && bash \"\$d/install.sh\" $i $name $site $key 8>&-"
done
[ -n "$install" ] || exit 1

files=$(mktemp -d)
trap 'rm -rf "${files:?}"' EXIT
cp multiplayer/deploy/*.sh multiplayer/deploy/*.service multiplayer/deploy/*.timer "$files"
if [ -e .env.production ]; then
	# The one secret the server holds. It goes in a file, so that it is on nobody's command line.
	secret=$(go -C website run ./cmd/gameshed-admin -production tidy-secret)
	(umask 077 && echo "Authorization: Bearer $secret" >"$files/header")
	install="$install && bash \"\$d/install-daily.sh\" $PRODUCTION_SITE 8>&-"
fi

# The lock (8) is because GitHub may deploy the preview and the live site at the same time. What is run
# doesn't get it, or anything left running would keep it.
tar -C "$files" -cf - . |
	ssh -i "$SSH_KEY" "$SERVER" "exec 8>/run/gameshed-deploy.lock && flock -w 900 8 && d=\$(mktemp -d) && trap 'rm -rf \"\$d\"' EXIT && tar -C \"\$d\" -xf - $install"

if [ -e .env.preview ]; then
	# The preview is for trying things, so it is told about its service straight away.
	printf %s "$PREVIEW_SITE" | go -C website run ./cmd/gameshed-admin -preview set site_address
	printf %s "wss://$PREVIEW_NAME/v1" | go -C website run ./cmd/gameshed-admin -preview set multiplayer_address
fi

for i in preview production; do
	[ -e ".env.$i" ] || continue
	if [ $i = preview ]; then name=$PREVIEW_NAME; else name=$PRODUCTION_NAME; fi
	if curl -fsS -m 10 --retry 6 --retry-delay 5 --retry-all-errors "https://$name/healthz" >/dev/null 2>&1; then
		echo "$i: https://$name answers"
	else
		echo "$i: https://$name doesn't answer yet. Does its DNS record point at the server? Caddy keeps trying for a certificate."
	fi
done
[ ! -e .env.production ] || echo "The live site isn't told about its service: that waits for GS36. Then: go -C website run ./cmd/gameshed-admin -production set multiplayer_address, to wss://$PRODUCTION_NAME/v1"

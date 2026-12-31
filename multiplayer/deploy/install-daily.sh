#!/bin/bash
# Sets up the nightly deleting of the live site's old records. deploy.sh runs it, with the secret in a
# file called header beside it.
set -euo pipefail
site=${1:-}
[[ $site =~ ^https://[a-z0-9.-]+$ ]] || {
	echo "usage: install-daily.sh https://gameshed.fun"
	exit 2
}
cd "$(dirname "$0")"
install -d -m 700 /etc/gameshed-daily
install -m 600 header /etc/gameshed-daily/header
echo "SITE=$site" >/etc/gameshed-daily/site
install -m 755 daily.sh /usr/local/sbin/gameshed-daily
install -m 644 gameshed-daily.service gameshed-daily.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable -q --now gameshed-daily.timer
echo "daily deleting: trying it now, for three minutes at most"
if timeout 180 systemctl start gameshed-daily.service; then
	echo "daily deleting: works, and runs each night after 3"
else
	echo "daily deleting: the site hasn't done it yet. It is still trying, and will again each night. See: journalctl -u gameshed-daily -n 20"
fi

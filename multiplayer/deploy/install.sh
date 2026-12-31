#!/bin/bash
# Sets up this server to run the multiplayer service, and to keep it up to date by itself. Run it again
# to change anything: it leaves settings and games alone.
#
#   sudo ./install.sh production play.gameshed.fun https://gameshed.fun PUBLIC-KEY
#   sudo ./install.sh preview play-preview.gameshed.fun https://the-preview-site PUBLIC-KEY
#
# deploy.sh runs it for you. The site is the one whose pages may connect, exactly as a browser shows it.
# The key is what gameshed-admin -production (or -preview) multiplayer-key shows.
set -euo pipefail

usage() {
	sed -n '2,9p' "$0" | sed 's/^# \{0,1\}//'
	exit 2
}

instance=${1:-} name=${2:-} site=${3:-} key=${4:-}
case $instance in
production) port=8090 ;;
preview) port=8091 ;;
*) usage ;;
esac
[[ $name =~ ^[a-z0-9.-]+$ && $site =~ ^https://[a-z0-9.-]+$ && $key =~ ^[A-Za-z0-9_-]{43}$ ]] || usage
[ "$(id -u)" = 0 ] || {
	echo "Run it with sudo."
	exit 1
}
cd "$(dirname "$0")"

# Whatever else answers on the web's ports would stop Caddy, and may matter to somebody.
if command -v ss >/dev/null && other=$(ss -Hltnp '( sport = :80 or sport = :443 )' | grep -v '"caddy"'); then
	echo "Something else is already using port 80 or 443, so nothing was changed:"
	echo "$other"
	exit 1
fi

need=""
command -v git >/dev/null || need="$need git"
command -v curl >/dev/null || need="$need curl"
command -v go >/dev/null || need="$need golang-go"
command -v caddy >/dev/null || need="$need caddy"
if [ -n "$need" ]; then
	command -v apt-get >/dev/null || {
		echo "This needs$need. Install them, then run it again."
		exit 1
	}
	echo "Installing$need"
	apt-get update -q >/dev/null
	# shellcheck disable=SC2086 # several packages
	DEBIAN_FRONTEND=noninteractive apt-get install -y -q $need >/dev/null
fi
# Go has fetched the version a program asks for since 1.21, checked against Go's public record.
[[ $(go env GOVERSION) =~ ^go1\.(2[1-9]|[3-9][0-9]) ]] || {
	echo "Go here is $(go env GOVERSION), and 1.21 or later is needed: Ubuntu 24.04, Debian 13 or https://go.dev/dl"
	exit 1
}

user() { id "$1" >/dev/null 2>&1 || useradd --system --user-group --home-dir "$2" --shell /usr/sbin/nologin "$1"; }
user gameshed-build /var/lib/gameshed-build
user "gameshed-$instance" /nonexistent
install -d -o gameshed-build -g gameshed-build -m 700 /var/lib/gameshed-build
install -d -m 755 /etc/gameshed-multiplayer /opt/gameshed-multiplayer

settings=/etc/gameshed-multiplayer/$instance.env
if [ ! -e "$settings" ]; then
	cat >"$settings" <<EOF
# Nothing here is secret. After changing it: systemctl restart gameshed-multiplayer@$instance
MULTIPLAYER_ADDR=localhost:$port
# The sites whose pages may connect, separated by commas, exactly as a browser names them.
MULTIPLAYER_ORIGINS=$site
# The public half of the key that the web server signs tickets with.
MULTIPLAYER_TICKET_KEY=
EOF
	chmod 644 "$settings"
fi
was=$(cat "$settings")
sed -i "s|^MULTIPLAYER_TICKET_KEY=.*|MULTIPLAYER_TICKET_KEY=$key|; s|^MULTIPLAYER_ORIGINS=.*|MULTIPLAYER_ORIGINS=$site|" "$settings"
changed=""
[ "$was" = "$(cat "$settings")" ] || changed=yes

install -m 755 update.sh /usr/local/sbin/gameshed-multiplayer-update
install -m 644 gameshed-multiplayer@.service gameshed-multiplayer-update.service gameshed-multiplayer-update.timer /etc/systemd/system/
# Stops old updates queueing in the kernel for a player on a slow connection, so newer ones replace them.
echo 'net.ipv4.tcp_notsent_lowat = 16384' >/etc/sysctl.d/60-gameshed.conf
sysctl -q -p /etc/sysctl.d/60-gameshed.conf || true
systemctl daemon-reload

# Caddy gets the certificate and passes two paths on. Everything else, /stats included, isn't found. It
# goes in a file of its own, so that whatever else this server does is left alone. If Caddy won't have
# it, everything is put back.
install -d -m 755 /etc/caddy/gameshed
mine=/etc/caddy/gameshed/$instance.caddy
kept=$(mktemp -d)
cp -p /etc/caddy/Caddyfile "$kept/Caddyfile"
if [ -e "$mine" ]; then cp -p "$mine" "$kept/mine"; else : >"$kept/mine"; fi
cat >"$mine" <<EOF
$name {
	@service path /v1 /healthz
	handle @service {
		reverse_proxy localhost:$port {
			# The service limits by address. Only what Caddy saw is passed on, so nobody can name their own.
			header_up X-Forwarded-For {remote_host}
		}
	}
	handle {
		respond 404
	}
}
EOF
grep -q '^import gameshed/\*\.caddy$' /etc/caddy/Caddyfile || printf '\nimport gameshed/*.caddy\n' >>/etc/caddy/Caddyfile
if ! caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile >"$kept/log" 2>&1; then
	cp -p "$kept/Caddyfile" /etc/caddy/Caddyfile
	cp "$kept/mine" "$mine"
	echo "Caddy wouldn't accept the new site, so its files are as they were. It said:"
	tail -3 "$kept/log"
	exit 1
fi
systemctl enable -q caddy
# A reload closes every game's connection, so only when there is something new to read.
if cmp -s "$kept/Caddyfile" /etc/caddy/Caddyfile && cmp -s "$kept/mine" "$mine" && systemctl is-active -q caddy; then
	echo "$instance: Caddy has nothing new to read"
else
	systemctl reload-or-restart caddy
fi
if command -v ufw >/dev/null && ufw status | grep -q '^Status: active'; then
	ufw allow 80,443/tcp >/dev/null
fi

systemctl enable -q "gameshed-multiplayer@$instance"
systemctl enable -q --now gameshed-multiplayer-update.timer

if [ -n "$changed" ] && [ -L "/opt/gameshed-multiplayer/$instance/current" ]; then
	systemctl restart "gameshed-multiplayer@$instance"
fi
echo "$instance: building and starting. The first time takes a few minutes."
gameshed-multiplayer-update
curl -fsS --retry 10 --retry-delay 1 --retry-connrefused "http://localhost:$port/healthz" >/dev/null
echo "$instance: running on this server"

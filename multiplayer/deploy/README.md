# Running the multiplayer service

One small Linux VM, in London. Caddy faces the internet and the service listens only on this machine.

> **It must not open to anyone until GS36 (the Online Safety Act assessments) is signed.** Installing it is harmless by itself:
> nobody can get in without a ticket, and only a web server holding the private key can make one. Don't give the live web
> server the key and address before GS36.

These steps are for a fresh **Ubuntu 24.04 or Debian 12** (or newer) server, amd64 or arm64. **They have not been run on a real
server.** What was checked: the unit passes `systemd-analyze verify`; the Caddy file passes `caddy validate` with Ubuntu 24.04's
Caddy 2.6.2, and was run with it on one machine, without TLS or the real name. The certificate, the firewall, the unit's
restrictions while running and the arm64 build have not been tried.

## What you need

- A login on the VM that can use `sudo`.
- A DNS `A` record (and `AAAA` if the VM has IPv6) for `play.gameshed.fun` pointing at it.
- Ports 80 and 443 open to the world, including in the VM provider's own firewall. Nothing else but your SSH port.
- The public key from the web server: `gameshed-admin multiplayer-keys`.

## Install

On your own machine, in this repository:

```bash
multiplayer/deploy/build.sh
ssh VM uname -m          # x86_64 means amd64; aarch64 means arm64
scp multiplayer/dist/multiplayer-linux-amd64 multiplayer/dist/loadtest-linux-amd64 VM:
scp multiplayer/deploy/{gameshed-multiplayer.service,gameshed-multiplayer.env.example,Caddyfile} VM:
```

On the VM (change `amd64` if it is arm64):

```bash
sudo apt update && sudo apt upgrade -y
sudo apt install -y caddy          # the distribution's own; https://caddyserver.com/docs/install has newer ones

sudo useradd --system --no-create-home --shell /usr/sbin/nologin gameshed-multiplayer
sudo install -m 755 multiplayer-linux-amd64 /usr/local/bin/gameshed-multiplayer
sudo install -m 644 gameshed-multiplayer.env.example /etc/gameshed-multiplayer.env
sudo nano /etc/gameshed-multiplayer.env      # paste the public key, and check the sites

sudo install -m 644 gameshed-multiplayer.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now gameshed-multiplayer
curl http://localhost:8090/healthz           # ok

sudo cp /etc/caddy/Caddyfile /etc/caddy/Caddyfile.before
sudo install -m 644 Caddyfile /etc/caddy/Caddyfile
sudo caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
sudo systemctl reload caddy
```

The settings file then holds the public key and the sites whose pages may connect. The live site answers at both
`gameshed.fun` and `www.gameshed.fun` for now, so both are listed. A page from a site that isn't listed is refused:

```bash
MULTIPLAYER_TICKET_KEY=the-public-key-from-gameshed-admin
MULTIPLAYER_ORIGINS=https://gameshed.fun,https://www.gameshed.fun
```

After changing it: `sudo systemctl restart gameshed-multiplayer`.

One kernel setting helps a player on a slow connection: it stops old updates queueing inside the kernel, so that the service can
replace them with newer ones.

```bash
echo 'net.ipv4.tcp_notsent_lowat = 16384' | sudo tee /etc/sysctl.d/60-gameshed.conf
sudo sysctl --system
```

Check from your own machine:

```bash
curl https://play.gameshed.fun/healthz       # ok
curl -i https://play.gameshed.fun/stats      # 404
```

## The load test

The target (SPEC.md §12) is 100 Helium High rooms with 99% of messages passed on within 5 ms. It starts its own copy of the
service with a throwaway key, so it doesn't touch the running one, though both share the machine.

```bash
chmod +x loadtest-linux-amd64
./loadtest-linux-amd64 -rooms 100 -duration 60s
```

The line that answers the target is **the service's own delay**. The player-to-player figures include the load test's own work.

## Day to day

```bash
systemctl status gameshed-multiplayer
journalctl -u gameshed-multiplayer -f          # room ids and seats; never names, tickets or game data
curl -s http://localhost:8090/stats            # rooms, connections, messages a second, delay, last save
```

The VM keeps the system's own logs, and Caddy writes no access log unless told to. Keep it that way: an access log would hold
players' addresses.

Rooms are in `/var/lib/gameshed-multiplayer`. They hold nicknames, so don't copy them off the VM or back them up. A file that
can't be read is moved to `bad/` there and deleted after 7 days.

Turn on automatic security updates if the image hasn't: `sudo apt install unattended-upgrades`.

## Updating, with players connected

A restart is a pause of a few seconds: players are told to come back, rooms are written first, and their browsers reconnect by
themselves.

```bash
multiplayer/deploy/build.sh                    # on your machine, then scp the binary as before
# on the VM:
sudo cp /usr/local/bin/gameshed-multiplayer /usr/local/bin/gameshed-multiplayer.previous
sudo install -m 755 multiplayer-linux-amd64 /usr/local/bin/gameshed-multiplayer.new
sudo mv /usr/local/bin/gameshed-multiplayer.new /usr/local/bin/gameshed-multiplayer
sudo systemctl restart gameshed-multiplayer
curl http://localhost:8090/healthz
journalctl -u gameshed-multiplayer -n 20       # "rooms loaded" with after_crash=false
```

If the unit or the Caddy file changed, install it too, then `sudo systemctl daemon-reload` or `sudo systemctl reload caddy`.
Reloading Caddy also closes the games' connections, which come back by themselves.
Restarting the VM itself is the same as restarting the service.

## Backing out

```bash
sudo cp /usr/local/bin/gameshed-multiplayer.previous /usr/local/bin/gameshed-multiplayer
sudo systemctl restart gameshed-multiplayer
```

The older program reads the newer one's room files unless their format changed. A release that changes it must say so here. A
file the old program can't read goes to `bad/`, and that game is lost.

**To shut multiplayer altogether** (for any safety worry): `sudo systemctl disable --now gameshed-multiplayer`, and remove the
service's address and key from the web server so that games stop offering it.

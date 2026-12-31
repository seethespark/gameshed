# Running the multiplayer service

One small Linux server. Caddy faces the internet and the service listens only on this machine.

> **It must not open to anyone until GS36 (the Online Safety Act assessments) is signed.** Installing it is harmless by itself:
> nobody can get in without a ticket, and only a web server holding the private key can make one. Don't give the live web
> server the key and address before GS36.

One server runs two copies that share nothing: **preview**, from `main`, and **production**, from `vercel`. Each has its own
user, key, port and games.

## Set it up, from your own machine

You need SSH as root to a server with **Ubuntu 24.04 or Debian 13** (or newer) with nothing else on ports 80 and 443, and
`.env.production` and `.env.preview` in this repository (`make production`, `make preview`).

1. Point `play.gameshed.fun` and `play-preview.gameshed.fun` at the server with DNS `A` records.
2. `make multiplayer-server` makes `.env.multiplayer` the first time. Fill in the server, the SSH key and the preview's address.
3. `make multiplayer-server` again. It takes a few minutes, and says whether each address answers.

It installs Git, Go and Caddy if they are missing, makes the keys, starts both copies, and turns on the updates. Run it again after
changing anything in this folder, or a key. It is safe to repeat.

It tells the preview site about its service. **The live site isn't told until GS36 is signed.** Then:
`go -C website run ./cmd/gameshed-admin -production set multiplayer_address`, and give it `wss://play.gameshed.fun/v1`.

**GitHub runs it too,** on each merge: from `main` for the preview, from `vercel` for the live site (`.github/workflows/deploy.yml`, set up by
`make github-secrets`). It has an SSH key of its own.

## It updates itself

Every two minutes the server asks GitHub whether `main` or `vercel` has moved. If so it builds the service, and only if the program is
different installs it and restarts. Players see a pause of a few seconds: their browsers reconnect by themselves. If the new
one isn't healthy within 20 seconds, the one before is put back and that commit isn't tried again.

- For this GitHub is asked; it never tells the server anything.
- The updater, the systemd units and Caddy's settings run as root, and the timer never changes them. `make multiplayer-server` does, and so
  the Deploy action does. **So whoever can push to `main` or `vercel` can run anything on this server, as root.** Protect both branches.
- Both sites share the updater and the units, so a change to them on `main` reaches the live service before `vercel` is merged.

**What was checked:** the updater against a pretend GitHub (`update_test.sh`, in CI), including a broken build and an unhealthy
release; the whole of `make multiplayer-server` against a pretend server, with real builds from GitHub. **Not yet run on a real
server:** the certificate, the firewall and systemd's restrictions while running.

## The nightly deleting

`gameshed-daily.timer` asks the live site to delete its old records after 3 each night (`specs/deletion.md`). It has nothing to do with games, and
is here because this server is always on. To see how it went: `journalctl -u gameshed-daily -n 5`. To run it now: `sudo systemctl start gameshed-daily`.
The secret is in `/etc/gameshed-daily/header`, readable by root alone. To change it, `gameshed-admin -production set tidy_secret`, then `make multiplayer-server`.

## The load test

The target (SPEC.md §12) is 100 Helium High rooms with 99% of messages passed on within 5 ms. It starts its own copy of the
service with a throwaway key, so it doesn't touch the running one, though both share the machine.

```bash
chmod +x loadtest-linux-amd64    # from multiplayer/deploy/build.sh, copied over with scp
./loadtest-linux-amd64 -rooms 100 -duration 60s
```

The line that answers the target is **the service's own delay**. The player-to-player figures include the load test's own work.

## Day to day

```bash
systemctl status 'gameshed-multiplayer@*'
journalctl -u gameshed-multiplayer@production -f       # room ids and seats; never names, tickets or game data
journalctl -u gameshed-multiplayer-update -n 20        # what was installed, and why not
curl -s http://localhost:8090/stats                    # production; the preview is 8091
```

The server keeps the system's own logs, and Caddy writes no access log unless told to. Keep it that way: an access log would hold
players' addresses.

Rooms are in `/var/lib/gameshed-multiplayer-production` and `-preview`. They hold nicknames, so don't copy them off the server or
back them up. A file that can't be read is moved to `bad/` there and deleted after 7 days.

Turn on automatic security updates if the image hasn't: `sudo apt install unattended-upgrades`.

## Backing out

Undo the merge on GitHub, and the server follows within a few minutes. To do it now, on the server:

```bash
ls -t /opt/gameshed-multiplayer/production/releases                    # newest first
sudo ln -sfn releases/THE-ONE-BEFORE /opt/gameshed-multiplayer/production/current
sudo systemctl restart gameshed-multiplayer@production
```

It stays there until the branch next changes. The older program reads the newer one's room files unless their format changed. A
release that changes it must say so here. A file the old program can't read goes to `bad/`, and that game is lost.

**To shut multiplayer altogether** (for any safety worry): on the server,
`sudo systemctl disable --now gameshed-multiplayer-update.timer gameshed-multiplayer@production`. Then set `multiplayer_address` to
nothing on the live site, so that games stop offering it. Closing `feature.multiplayer` at `/admin/gates` also stops new games at once.

# gameshed

A collection of games, one per folder, live at [gameshed.fun](https://gameshed.fun).

## Nick: what needs you

Agents keep this list up to date. Nothing here stops the building, only the going live.

**Let GitHub deploy (GS51), once.** On the development machine, with `gh auth login` done:

```sh
git pull && make github-secrets
gh workflow run deploy.yml --ref main      # and then --ref vercel
```

From then on every merge sets up the database and the multiplayer server too. Until then the Deploy action fails and says so. If it can't reach
the database or the server, their firewalls need to let GitHub in: see [Deploying](#deploying). Then protect `main` and `vercel` under
GitHub's Settings, Branches, as whoever can push to either can now run commands on that server.

**Before anyone can have an account**

1. **ICO:** run its [fee self-assessment](https://ico.org.uk/for-organisations/data-protection-fee/self-assessment/), and register if it says to.
2. **Privacy (GS4):** read `docs/privacy/`, settle what is marked `[TO DECIDE]`, and fill in the sign-off block.
3. **Database (GS38):** set up and connected on 30 December. Left to do:
   - Once GitHub can deploy (below), migrations apply themselves. 0014 is the newest, and the nightly deleting needs it.
   - Back it up: encrypted, and kept 30 days at most.
4. **Postmark:** make a server for Game Shed, check that `gameshed@seethespark.com` may send, and sign the data processing agreement.
   Emails come from there until Postmark lets `gameshed.fun` send (GS50).
5. **Deleting old records (GS41):** `make multiplayer-server` sets up a nightly timer on that server, and tries it once.
6. **Online safety (GS36, GS43):** read `docs/online-safety/README.md`. An agent drafted the papers and couldn't read every page of the
   law's guidance, so check those it lists. Then decide, sign, and choose an address people can report to.
   Ofcom says to register with the National Crime Agency's reporting portal before you would ever need it.
7. **Multiplayer server (GS45):** the DNS records are there. Run `make multiplayer-server`. See
   [`multiplayer/deploy/README.md`](multiplayer/deploy/README.md). The live site isn't told about it until online safety is signed.
8. **Google, optional (GS7):** in the Google Cloud console make a project, open Google Auth Platform and fill in Branding (home page
   `https://gameshed.fun`, privacy page `https://gameshed.fun/privacy`). Choose External, and only the `openid` and `userinfo.email`
   scopes. Make a Web application client with the redirect addresses `https://gameshed.fun/google/callback` and
   `http://localhost:8080/google/callback`. Then `go -C website run ./cmd/gameshed-admin set google_client_id`, and the same for
   `google_client_secret`. The button appears once both are set.

**On your machine,** when convenient. `intent.md` and `notes.md` are only on bear, and it is behind `main`:

```sh
git stash push README.md tacticalcommand/SPEC.md   # old copies of changes already on GitHub
git add intent.md notes.md && git commit -m "Add intent and notes"
git pull --no-rebase && git push
make .env      # this machine's environment variables, with a new key. `make db` does it too
```

**To try and accept,** on your own machine with `make db`, `make migrate`, then `go -C website run ./cmd/gameshed-admin collect on`. Emails go to the
server's log:

- **GS6** joining, signing in, a forgotten password and deleting.
- **GS8** a child's login at `/family`, and what the child sees.
- **GS9** `go -C website run ./cmd/gameshed-admin make-admin`, then **Look after the site** on your account page. Needs a real passkey.
- **GS39, GS40** `go -C website run ./cmd/gameshed-admin tidy`, and handing a child's login over from `/family`.
- **GS16** the shelf with more games on it, and giving a star.
- **GS15, GS37** feedback, and "Something's wrong" as a child and as their parent. `backlog.md` says how.
- **GS12 to GS14** play a game, then look at `/admin/usage` and `/admin/errors`. The off switch is at `/privacy`.
- **GS10, GS11** closing a game, locking it to accounts, and a staff group that can still see it.

Playable on the live site now:

- **GS27** Tactical Command: carrying on a saved game, and the three levels.
- **GS28, GS29** Tactical Command: the Middle East and its canal, and Central Africa and its rivers.
- **GS34** Helium High: today's sky, the same for everyone. Compare with a friend.
- **GS33** Helium High: wind, storm clouds and kites from 600 m. Is it still fair for a nine-year-old?
- **GS32** Helium High: four flyers. Does one feel stronger than the others?

**Small things:** delete the branch `spike/gs3-throwaway`; decide on GSB1 in `bugs.md`.

## Layout

| Where | Holds |
|---|---|
| `website/` | The website, its own Go module: the server (`main.go`), the shed (`home.html`), `cmd/`, `internal/` and the browser tests in `e2e/` |
| `website/games/` | The games, one folder each. A game's address is its folder's name, such as `/heliumhigh/` |
| `multiplayer/` | The multiplayer service, another Go module, deployed to its own server |
| `docs/`, `specs/` | The designs and the legal papers. `spec.md` is the place to start |
| `scripts/` | Checks and chores that `make` runs |

Run `make` from the top. The files with this machine's variables (`.env`, `.env.preview`, `.env.production`, `.env.multiplayer`)
live there too. To run a Go command by hand, send it into the website's folder: `go -C website run ./cmd/gameshed-admin …`.

## Play

```
go -C website run .
```

Then open <http://localhost:8080>. `make multiplayer` runs the multiplayer service beside it. To play on a phone on the same network, run `go -C website run . -addr :8080` and open `http://<this machine's IP>:8080`.

## Set up the live and preview databases

On the development machine, which can reach them. `.env` is for development, `.env.preview` for the preview and `.env.production` for the
live site. None is committed.

```sh
mv .env .env.production    # only the first time, if .env holds the live DATABASE_URL
make production            # makes its encryption key, then sets up the database. Run it again after every new migration
go -C website run ./cmd/gameshed-admin -production site-login .env.vercel
make .env                  # a new one for development
```

**The preview** is the same with `preview` for `production`:

```sh
make preview               # after every new migration, before make production
go -C website run ./cmd/gameshed-admin -preview site-login .env.vercel-preview
```

Paste that file into Vercel for **Preview only**. The preview has its own database roles, so it can share a server with the live
database and still not read it. If `make preview` says the database was set up for another environment, it was made with the
live site's roles: drop it, make it again, and run `make preview`.

If it says it may not create a role, a superuser runs `ALTER ROLE gs_owner CREATEROLE;` first.

Then in Vercel, under the project's **Environment Variables**, paste the contents of `.env.vercel` for **Production only**, delete
the file, and redeploy. Vercel signs in as `gameshed_app`, which can't change tables or the log. The database must accept
encrypted connections from Vercel, whose addresses change.

Keep a copy of `ENCRYPTION_KEY` in a password manager. `collect_data` stays off, and can't be turned on yet (GS4).

## Deploying

| Merge into | Website, built by Vercel | Database and server, by GitHub (`.github/workflows/deploy.yml`) |
|---|---|---|
| `main` | The preview | `make preview`, then `make multiplayer-server` for the preview alone |
| `vercel` | gameshed.fun | `make production`, then `make multiplayer-server` for the live site alone |

GitHub's secrets come from this machine's `.env.preview`, `.env.production` and `.env.multiplayer`. **Run `make github-secrets` again after
changing any of them.** `main` can't read the live site's secrets, and a pull request can read none.

GitHub runs these on its own machines, whose addresses change, so the database must accept encrypted connections from anywhere as the
role in `DATABASE_URL`, and the server must accept SSH from anywhere. If you'd rather not, run the `make` commands by hand as before.
The website and its database change at about the same time, so a migration must leave the site before it working.

**To take GitHub's access away:** delete the line ending `gameshed-github` from `/root/.ssh/authorized_keys` on the server, and change the
databases' passwords.

## Work on it

| Command | Does |
|---|---|
| `make dev` | Runs the server |
| `make test` | Go tests and the game tests (needs Node). `make -j4 test` runs them side by side, in about two minutes |
| `make test-e2e` | Playwright, from the shed into every game. `SHARE=3/8` runs a part, as CI does. First time: `cd website/e2e && npm ci && npx playwright install chromium` |
| `make lint` | `go vet`, `gofmt`, the links in the documents and, if installed, `gitleaks` |
| `make github-secrets` | Gives GitHub what it needs to deploy |
| `make generate` | Rebuilds `website/games/duckface/index.html` |

## Database

Not needed to run the site or work on a game. For accounts and everything else that remembers people, PostgreSQL 18 runs in Docker:

| Command | Does |
|---|---|
| `make db` | Starts it and sets it up. Makes a `.env` from `.env.example` if there isn't one. `go -C website run .` then uses it |
| `make migrate` | Applies new migrations |
| `make test-db` | Runs every Go test against it |
| `make db-down` | Stops it, keeping its data |

## Collecting information

The site collects nothing about anyone. It accepts no data, sets no cookies and tells browsers to block anything a page tries to send. The `collect_data` setting in the database lifts that. If it is missing or can't be read, or there is no database, nothing is collected.

```sh
go -C website run ./cmd/gameshed-admin collect status   # or on, or off
```

To try accounts on your own machine: `make db`, `collect on`, then `go -C website run .`. Emails are written to the log until there is a Postmark token, which `go -C website run ./cmd/gameshed-admin set postmark_token` asks for.

A change takes up to a minute to reach the site. It can't be turned on in production until the privacy work (GS4) is signed off.

## Games

- [Helium High](website/games/heliumhigh/): eat balloons, stay airborne, don't fly too close to the sun. [Spec](website/games/heliumhigh/SPEC.md)
- [Tactical Command](website/games/tacticalcommand/): pick a nation, read the odds, take the capitals. [Spec](website/games/tacticalcommand/SPEC.md)
- [Moth to a Flame](website/games/mothtoaflame/): lead a moth through a dark house using only the lights. [Spec](website/games/mothtoaflame/SPEC.md)
- [Shed Golf](website/games/shedgolf/): nine holes of crazy golf, built from junk. [Spec](website/games/shedgolf/SPEC.md)
- [Duck Face](website/games/duckface/): make a duck out of scraps before the clock runs out, and convince the judge. [Spec](website/games/duckface/SPEC.md)

Duck Face is the one game whose `index.html` is generated. Edit `head.html`, `game.js`, `scraps.js` or `judge.js` in its folder, then run `./build.sh`. The judge's neural network is trained by `training/train.sh`, which needs Python and PyTorch.

## The shed

The home page is `website/home.html`, a Go template built into the server, so restart after editing it. Open the door to find the games, and watch for the five creatures on the spotter's slate.

## Add a game

Create a folder in `website/games` with an `index.html` that needs nothing from anywhere else. It appears on the shelf in the shed on the next refresh, named after its `<title>`.

To give it an object of its own instead of a plain box, add a `shed.svg` beside it: a drawing about 200 × 170, transparent, standing on its bottom edge.

Deployments include only those two files, so a game with separate images or scripts also needs adding to the `go:embed` line in `website/main.go`.

## Deploy

Work is merged to `main` by pull request. Merging `main` into the `vercel` branch puts it live. [Deploying](#deploying) says what each merge does.
Vercel builds only those two branches (`website/vercel.json`), as the free plan limits builds a day. `make test` builds what Vercel would be sent.

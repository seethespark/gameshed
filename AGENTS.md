@standards.md

# Game Shed: agent rules

The shared standards above apply. This file adds only what is particular to this repo; anything here that
departs from them is backed by a decision in `PROGRESS.md`.

## Orientation

- `intent.md`, where present, is the person's brief. Never edit it: it records what they asked for, not what we built.
- `spec.md` decides the design, with tables in `docs/data-design.md`. Each game has its own `SPEC.md` in its folder, in `website/games`.
- `PROGRESS.md` holds the plan table and the decisions log.
- `graph.md` lists the interfaces this repo shares with others.

## Commands

```bash
make dev         # run locally on http://localhost:8080
make test        # Go tests and the game tests (a few minutes)
make test-e2e    # Playwright: from the shed into every game
make lint        # go vet, gofmt, gitleaks
make generate    # rebuild website/games/duckface/index.html
make db          # PostgreSQL 18 in Docker, set up, with a .env for this machine
make test-db     # Go tests against PostgreSQL
```

`make standards` replaces `standards.md` with the latest release. Don't run it yet: the copy here is newer than
the release (see the log in `PROGRESS.md`).

## Rules for this repo

- **The website is in `website/`,** its own Go module, and the multiplayer service in `multiplayer/`. Run `make` from the
  top. Run a Go command by hand with `go -C website …`. Settings files (`.env*`) stay at the top, never in `website/`.
- **A game is a folder in `website/games` with an `index.html`,** optionally with `shed.svg`. The server finds games this
  way, so adding one stays easy. Nothing else in `website/` is ever taken for a game or served as one.
- **A game is self-contained and makes no requests to other hosts.** Children play here, and nothing about them
  should reach anyone else. `make test-e2e` checks it.
- **Collect nothing unless the `collect_data` setting is on.** Nick has no ICO registration yet, so it stays off, and
  can't be turned on in production until GS4 is signed off. Anything that stores or receives anything about a person checks
  it first, and works when it is off. `website/internal/collect` decides, and missing or unreadable means off. Agents never turn it on outside their own machine.
- **A game must run opened straight from disk.** No server or account should be needed to play or work on it.
- **Never edit `website/games/duckface/index.html` by hand.** `website/games/duckface/build.sh` generates it; edit the parts and run
  `make generate`, or the next build loses the change. CI fails if the two differ.
- **The shed is `website/home.html`,** built into the server, so restart after editing it.
- **A game that adds files besides `index.html` and `shed.svg` adds them to `go:embed` in `website/main.go`.** Otherwise
  they are missing from the deployed site.
- **Words people see are plain British English,** and those from Go are in `website/internal/messages/en-GB.json`. Many players
  are children. Every error code needs an entry there; a test checks.
- **The site must run with no database,** and keep its games up if there is one and it fails. A test checks.
- **A new table goes in `website/internal/migrations/manifest.go`** as well as its migration. That decides what each database
  role may do with it, and `make migrate` fails if they disagree. It also says when the table's rows are deleted, or why they are kept (`specs/deletion.md`). Its data design is approved by a person first.
- **Nothing says whether an address has an account,** in words, status or speed, except to whoever proves the address
  is theirs. `specs/sign-in.md` has the rules for signing in; read it before changing `website/internal/account` or
  `website/internal/members`.
- **Code copied from `plinth` is ours now.** Change it freely, and never import `plinth`: it is being discontinued.
- **This repo is public.** Never commit secrets or anything personal; history is as public as the files.
  Run `gitleaks git --staged` before committing.

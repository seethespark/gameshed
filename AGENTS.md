@standards.md

# Game Shed: agent rules

The shared standards above apply. This file adds only what is particular to this repo; anything here that
departs from them is backed by a decision in `PROGRESS.md`.

## Orientation

- `intent.md`, where present, is the person's brief. Never edit it: it records what they asked for, not what we built.
- `spec.md` decides the design, with tables in `docs/data-design.md`. Each game has its own `SPEC.md` in its folder.
- `PROGRESS.md` holds the plan table and the decisions log.
- `graph.md` lists the interfaces this repo shares with others.

## Commands

```bash
make dev         # run locally on http://localhost:8080
make test        # Go tests and the game tests (a few minutes)
make test-e2e    # Playwright: from the shed into every game
make lint        # go vet, gofmt, gitleaks
make generate    # rebuild duckface/index.html
```

`make standards` replaces `standards.md` with the latest release. Don't run it yet: the copy here is newer than
the release (see the log in `PROGRESS.md`).

## Rules for this repo

- **A game is a folder with an `index.html`,** optionally with `shed.svg`. The server finds games this way, so
  adding one stays easy.
- **A game is self-contained and makes no requests to other hosts.** Children play here, and nothing about them
  should reach anyone else. `make test-e2e` checks it.
- **Collect nothing unless the `collect_data` setting is on.** Nick has no ICO registration yet, so it stays off, and
  until the database exists there is nothing to turn on. Anything that stores or receives anything about a person checks
  it first, and works when it is off. Missing or unreadable means off. Agents never turn it on outside their own machine.
- **A game must run opened straight from disk.** No server or account should be needed to play or work on it.
- **Never edit `duckface/index.html` by hand.** `duckface/build.sh` generates it; edit the parts and run
  `make generate`, or the next build loses the change. CI fails if the two differ.
- **The shed is `home.html`,** built into the server, so restart after editing it.
- **A game that adds files besides `index.html` and `shed.svg` adds them to `go:embed` in `main.go`.** Otherwise
  they are missing from the deployed site.
- **Words people see are plain British English.** Many players are children.
- **This repo is public.** Never commit secrets or anything personal; history is as public as the files.
  Run `gitleaks git --staged` before committing.

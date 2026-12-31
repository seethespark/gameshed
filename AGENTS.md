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

## Project Magic

This repository is tracked by [Project Magic](https://www.projectmagic.work). It reads `backlog.md`
(work to do), `bugs.md` (bugs, same format), `.projectmagic.yml` (settings, all optional), branches
and pull requests to show the project's state. Keep to these conventions so it reads them correctly.
The full version is [specs/conventions.md](https://github.com/seethespark/projectmagic/blob/main/specs/conventions.md); the settings are in
[spec.md §4](https://github.com/seethespark/projectmagic/blob/main/spec.md).

- **An item is a `###` heading starting with a unique id**, such as `### GA12 Invoices as PDF`.
  Never reuse an id, even after the item ships. Bugs use the id prefix in `bug_prefix`.
- **The line under the heading is the meta line**: `**Status:** todo · **Size:** S`, with more
  `**Key:** value` pairs joined by ` · `. Status is `todo`, `in progress`, `blocked`, `in review`,
  `built` (merged, waiting on a person's check) or `done`. `**Waiting:**` says what a blocked or
  built item waits on. Keep the meta line current.
- **`**For:**` says who an item is for**: `person`, `person.<github-login>`, `agent` or
  `agent.<maker>.<family>` (Claude Opus is `agent.claude.opus`). Work only on items for you, for a
  path above you, or for no one.
- **`<repo>:<id>` points at another repository's item** in the same Project Magic tenant (the repo
  as in `/p/<repo>`): `Epic: person-service:EP1` joins that repository's epic, `Waiting: plinth:PL4`
  waits on that item (shown blocked until it is done), and `Backlog: plinth:PL4` in a PR body names
  it.
- **Project Magic edits `backlog.md` and `bugs.md` on the main branch**, as people use it, so your
  branch's copy goes stale. Before you read the backlog to pick an item, or change any item
  (status, meta line, new item), run `git fetch` and merge `origin/main` into your branch, and do
  it again before you push or open a PR. Change only the items you work on, so the merge is clean.
- **To start an item**, set `Status: in progress` and `**Branch:**` in your first commit, and push
  the branch straight away. Name branches `<type>/<id>-<slug>` (`feat`, `fix`, `spike`, `spec`,
  `chore` or `docs`), such as `feat/ga12-invoices-pdf`.
- **Every PR body includes `Backlog: <ids>`.** A PR that fixes a bug also says `Bug: production`,
  `Bug: preview` or `Bug: development`.
- **A person's comment for you is in the item**, under `#### Comments`, and the item has
  `**Comment:** <date>` (it is also posted on the item's open PR). Read the comments before you go
  on with the item, act on them, then remove `Comment:`. To reply, add a paragraph under
  `#### Comments` starting `**agent.<maker>.<family>, <date>:**`, set `**Reply:** <date>`, and
  set `**For:**` to the person whose comment you answer; the person removes `Reply:` once they
  have read it.
- **Remove an item from the backlog when it ships.** Its completion is read from git history.
- **Never use the branch name `projectmagic`.** It is reserved for Project Magic's own edits.

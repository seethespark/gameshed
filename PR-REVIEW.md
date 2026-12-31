# PR-REVIEW.md

Configuration for the automated PR review workflow powered by
[pr-reviewer](https://github.com/nickwhiteley/pr-reviewer). Each `##` section below is read by the
tool — do not rename them.

## Who owns the repo
Nick Whiteley — solo developer.

## Context and intent
Game Shed (gameshed.fun) is a shed full of browser games. Each game is a folder with a self-contained
`index.html`; a Go server serves them and draws the shed. Phase 2 adds accounts, family logins, access
control, usage statistics and multiplayer. Stack: Go (standard library), plain HTML and JavaScript,
PostgreSQL later, deployed to Vercel.

The invariants the agents should hold a diff to are in `AGENTS.md` (which includes `standards.md`). The
design is in `spec.md`, which is authoritative.

## Production status
The shed and five games are built. No accounts and no database yet.

## Connected systems
- Vercel (hosting)
- Planned: PostgreSQL 18 (host not chosen), Google sign-in, an email provider, and a multiplayer service on a VM

## Intended audience
The public, including children, who use the site.

## Audit level
Medium

## Security level
High — children use the site. It must not expose them or their data, and accounts, family logins and
sign-in are coming.

## PR Hygiene
- [x] H001 README.md is present and up to date
- [ ] H002 CODEOWNERS exists
- [ ] H003 All runtime and dependency versions are up to date
- [ ] H006 Dev container definitions exist and are appropriate

## Code Reviews

| Plugin            | Subagent           | Paths | Additional |
| ----------------- | ------------------ | ----- | ---------- |
| voltagent-qa-sec  | code-reviewer      |  | hold the change to AGENTS.md's rules: games are self-contained, run from disk and make no requests to other hosts; `website/games/duckface/index.html` matches its sources; user-facing words are plain British English |
| voltagent-qa-sec  | security-auditor   | `!*_test.go` | the repo is public, so no secrets or personal data; only game folders are served; no third-party scripts, tracking or extra cookies; nothing that lets strangers reach a child; nothing about a person is stored or received unless the `collect_data` setting is on, and a missing or unreadable setting means off |
| voltagent-qa-sec  | architect-reviewer | `spec.md`, `**/*.go` | decisions are pure functions apart from I/O; games still play with no database and open from disk |

## Excluded Paths

- `website/games/duckface/index.html` (generated)
- `website/e2e/package-lock.json`

## Running locally

Install the tool once:

```sh
go install github.com/nickwhiteley/pr-reviewer/cmd/review@latest
```

Run against the current branch (compares to `main`):

```sh
review
```

Run against a specific GitHub PR:

```sh
review --pr <number>
```

## CI workflow

Not set up yet: the review workflow needs secrets that only the owner can add.

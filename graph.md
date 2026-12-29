# Graph: shared interfaces and dependencies

## Provides

Nothing yet. Planned (`spec.md`):

- The multiplayer protocol, between the site, the multiplayer service and games.
- The Insights API (`/insights/v1`, `standards.md` §6).

## Depends on

| What | Where | For |
|---|---|---|
| Vercel | hosting | Running the Go server |
| PostgreSQL 18 (planned) | local Docker for now, host not chosen | Accounts and statistics |
| [`seethespark/standards`](https://github.com/seethespark/standards) | repo | `standards.md` and `scripts/standards.sh`, copied in |

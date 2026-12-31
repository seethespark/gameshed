# Graph: shared interfaces and dependencies

## Provides

Nothing yet. Planned (`spec.md`):

- The multiplayer protocol, between the site, the multiplayer service and games.
- The Insights API (`/insights/v1`, `standards.md` §6).

## Depends on

| What | Where | For |
|---|---|---|
| Vercel | hosting | Running the Go server |
| PostgreSQL 18 | local Docker for now, host not chosen | Settings now; accounts and statistics later |
| [`seethespark/standards`](https://github.com/seethespark/standards) | repo | `standards.md` and `scripts/standards.sh`, copied in |

- **Multiplayer tickets:** `multiplayer/testdata/tickets.json` is the contract between the web server and the multiplayer service. `website/internal/rooms/testdata/tickets.json` is a copy, and a test keeps the two the same.

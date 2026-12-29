# gameshed

A collection of games, one per folder.

## Play

```
go run .
```

Then open <http://localhost:8080>. To play on a phone on the same network, run `go run . -addr :8080` and open `http://<this machine's IP>:8080`.

## Work on it

| Command | Does |
|---|---|
| `make dev` | Runs the server |
| `make test` | Go tests and the game tests, a few minutes (needs Node) |
| `make test-e2e` | Playwright, from the shed into every game. First time: `cd e2e && npm ci && npx playwright install chromium` |
| `make lint` | `go vet`, `gofmt` and, if installed, `gitleaks` |
| `make generate` | Rebuilds `duckface/index.html` |

## Collecting information

The site collects nothing about anyone. It accepts no data, sets no cookies and tells browsers to block anything a page tries to send. Once there is a database, its `collect_data` setting can lift that; without one, or if the setting is missing or can't be read, nothing is collected. Leave it off until the privacy work (GS4) is signed off and any ICO fee is paid.

## Games

- [Helium High](heliumhigh/): eat balloons, stay airborne, don't fly too close to the sun. [Spec](heliumhigh/SPEC.md)
- [Theatre Command](theatrecommand/): pick a nation, read the odds, take every enemy capital. [Spec](theatrecommand/SPEC.md)
- [Moth to a Flame](mothtoaflame/): lead a moth through a dark house using only the lights. [Spec](mothtoaflame/SPEC.md)
- [Shed Golf](shedgolf/): nine holes of crazy golf, built from junk. [Spec](shedgolf/SPEC.md)
- [Duck Face](duckface/): make a duck out of scraps before the clock runs out, and convince the judge. [Spec](duckface/SPEC.md)

Duck Face is the one game whose `index.html` is generated. Edit `head.html`, `game.js`, `scraps.js` or `judge.js` in its folder, then run `./build.sh`. The judge's neural network is trained by `training/train.sh`, which needs Python and PyTorch.

## The shed

The home page is `home.html`, a Go template built into the server, so restart after editing it. Open the door to find the games, and watch for the five creatures on the spotter's slate.

## Add a game

Create a folder with an `index.html` that needs nothing from anywhere else. It appears on the shelf in the shed on the next refresh, named after its `<title>`.

To give it an object of its own instead of a plain box, add a `shed.svg` beside it: a drawing about 200 × 170, transparent, standing on its bottom edge.

Deployments include only those two files, so a game with separate images or scripts also needs adding to the `go:embed` line in `main.go`.

## Deploy

`vercel.json` deploys the Go server to Vercel. Run `vercel` for a preview, or `vercel --prod` to go live.

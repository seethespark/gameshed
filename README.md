# gameshed

A collection of games, one per folder.

## Play

```
go run .
```

Then open <http://localhost:8080>. To play on a phone on the same network, run `go run . -addr :8080` and open `http://<this machine's IP>:8080`.

## Games

- [Helium High](heliumhigh/): eat balloons, stay airborne, don't fly too close to the sun. [Spec](heliumhigh/SPEC.md)
- [Theatre Command](theatrecommand/): pick a nation, read the odds, take every enemy capital. [Spec](theatrecommand/SPEC.md)

## Add a game

Create a folder with an `index.html`. It appears on the landing page on the next refresh, named after its `<title>`.

Keep each game to that single file. Deployments include only `index.html`, so a game with separate images or scripts also needs adding to the `go:embed` line in `main.go`.

## Deploy

`vercel.json` deploys the Go server to Vercel. Run `vercel` for a preview, or `vercel --prod` to go live.

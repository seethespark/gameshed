# Usage and errors (GS12, GS13, GS14)

What is played, for how long, how fast it loads and what breaks. Like accounts, **none of it exists while `collect_data` is
off**: no script on any page, no route, no row. `spec.md` §2 and §7 decide the design; this says how.

## What is measured

| Figure | How |
|---|---|
| Visit | One game page opened. A reload is another visit |
| Time played | Time the page is visible and something has been pressed or moved in the last **two minutes** |
| Load time | From asking for the page to its `load` event |
| Error | A script error or unhandled rejection from our own page |

**Why two minutes.** Somebody can read a map or think about a turn for a minute or so without touching anything. A tab left
open on the table stops counting soon after. A gamepad on its own makes no events, so it doesn't count.

## The script

The server adds `<script src="/lib/shed.js" defer></script>` before `</head>` of a game's `index.html` as it serves it, only
while collecting is on. Game files never change, and work without it: blocked, failed or opened from disk.

It has no dependencies, adds no line to the page (error positions stay right), and keeps one thing on the device: the off
switch, as `shed-statistics` in `localStorage`. The visit id is 128 random bits held in the page's memory.

| Call | Gives |
|---|---|
| `Shed.player` | `null`, or `{ nickname }`. `null` until the answer arrives |
| `Shed.can("name")` | Whether the gate `feature.name` is open to this viewer. `false` until the answer arrives |
| `Shed.ready` | A promise that settles when the two above are filled in |

**Sending.** A running total: once when the game is ready, then every 30 seconds if it has changed, when the page is hidden
and when it is left. `sendBeacon`, or `fetch` with `keepalive`. Losing one costs at most 30 seconds.

**Off.** The switch on `/privacy`, or a browser sending Global Privacy Control, stops statistics and error reports. Nothing
is sent, and the server drops anything that arrives with `Sec-GPC: 1`. If the browser won't let the page read its storage,
it counts as off. The script still asks who is playing, as that is signing in and not statistics.

## Who is who

| Audience | Linked to |
|---|---|
| `player` (signed in, 13 or over) | Their account |
| `child` (signed in, has a guardian) | Nothing |
| `visitor` | Nothing |

- The server decides from the session, never from what the page says. The database refuses an account on anything but a
  player's visit.
- **Every visit row holds only the UK day.** Its `created_at` and `updated_at` are cut to the day, so a child's visit can't
  be matched by time against their session. Errors are the same.
- Playing while signed in counts as using the account: asking who is playing moves the session and cookie on and sets
  `last_used_on`. Cached pages never reach the server, so this is what keeps a player signed in.
- Deleting an account unlinks its visits at once (a database trigger). A download of what we hold includes the visits still
  linked.
- No IP address is stored. A keyed hash of it counts requests, as for signing in, until the window ends.

## Routes

All public. Under `collect_data` off they don't exist.

| Route | Takes | Answers |
|---|---|---|
| `GET /lib/shed.js` | | The script |
| `GET /api/player` | Cookie | `{"player":…,"features":[…]}`, `private, no-store`. Never an id |
| `POST /api/visit` | `{v,g,s,r,e}`: visit id, game, seconds, ready ms, had error | 204, always |
| `POST /api/error` | `{g,m,f,l,c}`: game, message, file, line, column | 204, always |
| `GET /privacy` | | On a test copy, the testing words and the off switch |

Posts must come from this site and be under 2 KiB.

**Bounds.** Seconds 0 to 12 hours, only rising, and by at most 10 minutes a message. Load time 1 ms to 10 minutes, the first
one kept. An unknown game is dropped. Per address each hour: 6,000 visit messages, 600 new visits, 60 errors and 6,000 asks
who is playing.

## Caching

The page with the script has an `ETag` of what is sent and no date, so a browser holding one version is never told the
other is unchanged. It has the game's usual cache rules: public only for a game open to visitors, for a minute at the CDN.
After collecting is turned off the server forgets the setting within a minute, the CDN within another, and the routes
answer nothing from the moment the server knows.

## What a page may talk to

While collecting is on, the site tells the browser this, on every page without a stricter rule of its own (GS49):

```
default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:;
object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'self'; connect-src 'self' <multiplayer>
```

So a mistake in a game can't fetch from, post to, load from or frame another host, nor be framed by one. A game is one file,
so inline script and style are allowed. `<multiplayer>` is the scheme, host and port of `multiplayer_address`, and nothing
else of it. It is left out if the setting is empty or isn't a plain `wss://` address (`ws://localhost` or `127.0.0.1` in
development only). The members', feedback, friends and admin pages keep their own rules.

While collecting is off the rule is the older, tighter one: no connections and no forms at all.

The setting is read as others are, within a minute, and the CDN keeps a page for up to another. A page's `ETag` covers its
rule, so a browser is sent the new one. A page already open keeps the old rule until it is loaded again.

**What this doesn't stop.** The rule governs what a page loads and sends, not where it goes. A game could still move the
whole tab, or open a new one, at another address with words in it. WebRTC isn't covered either. Reviewing each game is
still what stops those.

## Errors

Kept: message, file, line and column, game, build and browser family. A fingerprint of game, message, file and position
makes one fault one row with a count. There are at most 500 rows.

The message is cut to 200 characters, with quoted text, numbers, web and email addresses and IP addresses taken out. The
file is `index.html` or `lib/shed.js` or nothing. The script never sends the value of something thrown that isn't an
`Error`.

**Server errors** go in the same table with the browser `server` and no game: the words of each `slog.Error`, which are
ours, and where in our code it was. None of its details. A panic is recorded too, its value cleaned as above.

**Build** is the first 12 characters of a hash of the game's page. For the server's own errors it is the commit, if the
binary knows it.

## Totals

By UK day, week (from Monday) and month, for each game, for each audience and for all. `usage.Service.Tidy` works them out
from the visits, keeps them, then deletes visits more than 90 days old and errors not seen for 90 days. It can be run any
number of times. It runs when an administrator opens a usage or errors page, on the first new visit each day that a server
sees, and as a step of the daily deleting job (`specs/deletion.md`), whether or not collecting is on.

A period is only worked out again while every visit in it is held. Once some of the period before has gone, its total
stands unless it is behind (there are visits it hasn't counted). So old totals are never shrunk. If nothing at all ran
for 89 days, "came back" for such a period would be counted from what was left of the one before, and be low.

**Small numbers** (`MinimumGroup`, 5):

- With fewer than 5 visits in all, only the number of visits is kept: no time, load or error figures.
- The split by audience is kept only if every audience present has at least 5.
- A count of players, or of players who came back, from 1 to 4 is kept as "fewer than 5".

"Came back" is the players in a period who also played that game in the period before.

## Pages

| Address | Permission | Shows |
|---|---|---|
| `/admin/usage` | `usage.read` | One row per game for a chosen day, week or month |
| `/admin/usage?game=…` | `usage.read` | One game: a chart of visits, and a table of the last 30 days or 12 weeks or months |
| `/admin/errors` | `errors.read` | Faults, newest first |

The chart is SVG drawn by the server, with no script. The table beside it says everything it does.

Rooms started and finished stay at nought until multiplayer (GS19 on), and aren't shown.

## Threats (STRIDE)

| Threat | Answer |
|---|---|
| **Spoofing:** pretending to be a player | The account comes from the session cookie alone |
| **Tampering:** spoiling the numbers | Anybody can post made-up visits: nothing can tell them from real ones. Limits per address, bounds, a 12-hour ceiling and medians limit the harm. Somebody with many addresses could still add thousands. **Usage is a guide, not evidence** |
| Changing somebody else's visit | Needs their 128 random bits, which never leave their page but to us |
| **Repudiation** | Visits aren't evidence of anything, and aren't logged |
| **Information disclosure:** a child's play traced to them | No account, no address, no time of day, no id on the device |
| A small group picked out of kept totals | Suppression under 5. Somebody comparing days with weeks could still learn a count, never a name |
| Personal words in an error | Cleaned as above. Words a game puts in a message without quotes would stay: games must not put typed text in errors |
| Script in an error message | Every page is escaped, and the admin pages run only our passkey script |
| **Denial of service:** filling the database | Limits, small bodies, 500 fault rows, 90-day deletion |
| **Elevation** | Admin pages need their permission and a passkey; public routes read nothing but the viewer's own nickname |

**Not seen.** The script is deferred, so an error thrown while the page is first being read, before the script runs, isn't
caught.

## Success signal

Every game played shows visits on `/admin/usage` each day (`play_visit` rows), and the median load time with the script is
within 50 ms of without it.

# The shelf, and stars (GS16)

`spec.md` §9 decides this. Table: `docs/data-design.md`, `game_vote`.

## Layout

Inside the door there are two games to a shelf, and the "Spotted" slate. The server picks the arrangement from how many
games this visitor is shown (`Layout` in `website/internal/site`), and `website/home.html` draws it.

| Games shown | Arrangement |
|---|---|
| 1 or 2 | One shelf, with the slate and playthings on the floor |
| 3 or 4 | Two shelves, with the slate on the floor |
| 5 | Three shelves, with the slate in the sixth place |
| 6 or more | Shelves that go on down and scroll. The third peeps up. Below them a floor with the slate and dartboard |

With star buttons, 3 or more games scroll, as each shelf is taller.

- **The slate is on screen** however far the shelves are scrolled. As before GS16, it is not shown with 4 games or fewer
  when script is off, when motion is reduced, or on a phone on its side with 3 or 4.
- **Order on screen is order in the page:** along a shelf, then down. The keyboard brings each game into view.
- **A long name** takes up to 2 lines on a tag and 3 on a box, then stops. A screen reader gets all of it.
- **A drawing shrinks** to leave room for its name. Nothing scrolls sideways at 320 wide or more.

## Stars

- **Who:** anybody signed in, children included, on a game they can open. One each, and it can be taken back.
- **The gate `feature.votes`** starts shut. Open to staff alone, only they see buttons and the new order.
- **The button** is a tag hanging under the shelf, apart from the game. It is a plain form, so it works with no script.
  It goes to `/#star-<game>`, where the script opens the door at once and puts the focus back on that button.
- **While `collect_data` is off** there are no buttons, the order is the default one and `/star` takes nothing.
- **Counts** are shown only to administrators, at `/admin/feedback`. Never on the shelf.

## Order

1. Games released in the last 14 days (`game.released_at`).
2. Then the most starred.
3. Then the newest.
4. Then the default order, by folder name, which is also the order with no stars.

The same order for everybody the gate isn't shut to, visitors included. The server reads the standings at most once a
minute, so a new star moves a game within about a minute. If they can't be read, the shelf is in its default order and
is tried again a minute later. A game never yet released has no date, and counts as oldest.

A signed-in player's own stars are one more query on each of their visits, so that a button shows what they just did. If
it fails they get no buttons.

## Routes

| Route | Who |
|---|---|
| `POST /star` (`game`, `star` = `yes` or `no`) | Signed in, with `feature.votes` open to them; to give one, the game too |
| `GET /admin/feedback` | `feedback.read` |

120 presses an hour for each account. A download of somebody's data, their own or a child's, lists the games they have
starred.

## Threats (STRIDE)

| Threat | Answer |
|---|---|
| **Spoofing:** starring as somebody else | The account comes from the session cookie. Other sites can't post the form (cross-origin protection) |
| **Tampering:** pushing a game up | One star for each account and game, held by the database. Somebody with many accounts could still add many: accounts need a confirmed address, and joining is rate limited |
| **Repudiation** | The shadow log keeps each change, with who made it and when |
| **Information disclosure** | No page says who starred what, or how many. The order hints at the counts: with few players, somebody could guess that a star was given. A locked or hidden game can't be starred, and the refusal is the same as for no such game |
| **Denial of service:** pressing over and over, or visiting | 120 an hour. The order is one query a minute for each copy of the server |
| **Elevation:** a game pressing the button for the player | A game is our own code on our own origin, so it could. Games are reviewed |

## Success signal

Stars on `/admin/feedback`: at least one star on each released game within a month of opening the gate. There is no
Insights API yet (GS17), so there is no event to send.

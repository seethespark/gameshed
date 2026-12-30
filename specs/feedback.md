# Feedback, and "Something's wrong" (GS15, GS37)

`spec.md` §8 decides these. Tables: `docs/data-design.md`. Both exist only while `collect_data` is on, and both need
somebody signed in.

## Feedback

- **Five faces and, for 13 and over, a comment** of up to 4,000 characters. A face or a comment is needed.
- **A child has faces alone.** The server drops a comment from a child, and the database refuses to hold one.
- **Ten an hour** for each account.
- **The gate `feature.feedback` must be open.** It starts shut: an administrator opens it at `/admin/gates`.
- **Where:** a link on the shed (`/feedback`), and a small button in each game. The shared script adds the button.
- **The button** goes in the corner a game names in `game.json` (`button`: `top-left`, `top-right`, `bottom-left` or
  `bottom-right`). It is never put over another control or words: another corner is tried, then, on a page that scrolls,
  under everything, and otherwise it is hidden until there is room. It can't tell what is drawn on a canvas.
- **In a game** the form is `/feedback?game=<folder>` in a frame in a dialog, so keys typed there never reach the game.
- **Comments are removed after two years** by the daily job, and at once when the account is deleted. The face stays.

## Something's wrong

- **Everybody signed in,** children included. No gate, so it works while `feature.multiplayer` is stopped.
- **Fixed choices, no typing:** a bad name, someone I don't know, something else. Ten an hour.
- **Where:** the shed, the family and account pages, and in a room. The multiplayer lobby calls
  `window.Shed.concern({ room: '<code>' })`. The shared script is only there while collecting.
- **A room** is copied onto the concern only if whoever says so is in it, or asked to join it, ended or not: its game,
  when it was made, and everybody who asked to join, with their names as they were.
- **It is kept first, then people are emailed:** everybody holding `concerns.manage`, and a child's parents. No email
  holds a name. An email that fails is logged and not tried again; the admin page says who was not emailed.
- **A child is told** that their parent will see it, and to tell a grown-up they trust. The parent's family page shows
  what was said, when, and whether it has been dealt with, but nothing about other players.
- **`/admin/concerns`** (permission `concerns.manage`) lists them, waiting ones first, with links to the accounts page to
  reset a name or stop somebody. Marking one resolved needs a note of what was done.
- **Kept** until two years after it is resolved. One nobody has resolved is kept.

## Routes

| Route | Who |
|---|---|
| `GET`, `POST /feedback` | Signed in, with the gate open |
| `GET`, `POST /concern` | Signed in |
| `GET /admin/feedback` | `feedback.read`: newest 200, by game, six months of averages. A child's name is never shown |
| `GET /admin/concerns`, `POST /admin/concerns/resolve` | `concerns.manage`: newest 100 |

A download of somebody's data, their own or a child's, holds what they said, and no other person's name.

## Threats (STRIDE)

| Threat | Answer |
|---|---|
| **Spoofing:** saying it as somebody else | The account comes from the session cookie. Other sites can't post the form (cross-origin protection), and can't frame it (`frame-ancestors 'self'`) |
| **Tampering:** naming a room one was never in, to read or blame | The room is copied only for somebody who was in it or asked to join. Otherwise it is left out, and nothing says which |
| **Repudiation:** "nobody was told" | The concern records when an email to a parent and to an administrator got away, and who resolved it and how |
| **Information disclosure** | Emails hold no names. A parent sees only their own child's choice. A child's name isn't on the feedback page. Admin pages need the permission and a passkey |
| A comment with personal details | Under-13s can't type one. Removed after two years. The form asks people to leave names out |
| Script in a comment or note | Every page is escaped, and the forms run no script |
| **Denial of service:** flooding with concerns and emails | Ten an hour for each account. Somebody with many accounts could still send many |
| **Elevation:** a game reading or sending the form | A game is our own code on our own origin, so it could. Games are reviewed, and make no outside requests |

**What is left.** Somebody who is not signed in can't report: the online safety papers call that a gap. A failed email is
not sent again, so the admin page must be looked at. `concern` and `concern_player` are not logged, and keep names after an
account is deleted, until the concern's two years are up.

## Success signal

Every concern shows that an administrator was emailed, and is resolved within a day. For feedback: faces arriving on
`/admin/feedback` for each released game in a month.

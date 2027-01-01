# Game Shed: illegal content risk assessment

> **Draft by an AI agent, 30 December 2026. Not legal advice. Not approved or signed.** It describes the design. Rooms
> are recorded but nobody can play together yet, and the "Something's wrong" button is not built. Sources:
> [`sources.md`](sources.md). The method is Ofcom's four steps [O4].

| | |
|---|---|
| Service | Game Shed, gameshed.fun |
| Provider and accountable person | Nick Whiteley, who runs it alone |
| Assessment of | Accounts, family logins and playing with friends, as designed in `spec.md` and `multiplayer/SPEC.md` |
| Evidence | The design and code. **No users yet**, so no complaints, reports or incidents |
| Version | 0.1 draft |

## Step 1: what is being assessed

Ofcom lists 18 kinds of priority illegal content, plus other illegal content [O3, O4]. Each is rated below. The risk is
both that a player meets such content, and that the service is used to commit or help an offence [L6].

### Risk factors from Ofcom's profile [O4]

| Factor | Us? | Why |
|---|---|---|
| Gaming service | **Yes** | |
| Child users | **Yes** | See the access assessment |
| User profiles | **Yes** | A nickname is a small profile |
| Anonymous profiles | **Yes** | Nobody's name is checked. Visitors without accounts cannot meet other players |
| User connections (following, friends) | Yes, once `feature.friends` is opened | A list of friends, made by both saying yes to a link or by being let into a game. No search, suggestions or messages |
| User groups | Arguably | A family, and a room of up to 8. Neither can be found or browsed |
| Direct messaging, encrypted messaging | No | |
| Livestreaming, comments, posting pictures or video | No | |
| Location, reposting, selling, search, links, recommending users' content | No | |

Ofcom links gaming services to terrorism, grooming, hate and harassment, and links profiles and anonymity to several
more [O4].

### Other things that bear on risk

- **User base:** expected to include many children. Size unknown, expected to be very small. `[TO DECIDE]` any figure.
- **Business:** free, no adverts, no payments, no recommending of people or their content. Nothing rewards attention.
- **One person** moderates. There is no cover when they are away.

## Step 2: the risk of each kind

Levels are Ofcom's: negligible (essentially impossible or extremely unlikely), low, medium, high [O4].

**How a harm could happen here.** (a) A nickname. (b) Something done with game moves. (c) Meeting somebody in a room and
moving to another service, for instance through a nickname that holds a phone number or account name. (d) An altered
game sending hidden bytes to people already in the room.

| # | Kind | Level | Reason |
|---|---|---|---|
| 1 | Terrorism | **Low** | A nickname could name or praise a group. Seen by at most a room. The filter does not look for this |
| 2a | Grooming | **Low, with a condition** | See below. The most serious harm |
| 2b | Child abuse images | **Negligible** | No way to upload or send pictures. Route (d) would need two people who had each altered the game |
| 2c | Links to child abuse images | **Low** | A nickname is text and may contain dots, though not `/` or `:`, and is never a link. Ofcom's "negligible" for this assumes no text can be shared [O4] |
| 3 | Hate | **Low** | An English word list only. Slurs in other languages, joined words and coded terms get through |
| 4 | Harassment, stalking, threats and abuse | **Low** | A short abusive or threatening nickname, or spoiling a game on purpose. The maker cannot remove somebody once in |
| 5 | Controlling or coercive behaviour | Negligible | No messages, location or watching of others' play |
| 6 | Intimate image abuse | Negligible | No pictures |
| 7 | Extreme pornography | Negligible | No pictures |
| 8 | Sexual exploitation of adults | Negligible | A 24-character name to people already invited is not a useful advert |
| 9 | Human trafficking | Negligible | As above |
| 10 | Unlawful immigration | Negligible | As above |
| 11 | Fraud and financial offences | Negligible | No money, items or trading. No links |
| 12 | Proceeds of crime | Negligible | Nothing of value to move |
| 13 | Drugs | Negligible | A name could advertise, to almost nobody |
| 14 | Firearms, knives and weapons | Negligible | As above |
| 15 | Encouraging suicide or serious self-harm | **Low** | A nickname could tell somebody to hurt themselves, and the list does not look for such phrases |
| 16 | Foreign interference | Negligible | No public audience |
| 17 | Animal cruelty | Negligible | No pictures |
| 18 | Cyberflashing | Negligible | No pictures |
| + | Other illegal content | **Low** | Offensive or threatening names |

### Grooming, set out in full

**What is against it.** No chat or messages of any kind. No list of players or rooms. A stranger needs the link and then
to be let in. An under-13 plays only with family until every adult looking after them agrees. Their login has no email
address and they cannot change their nickname.

**What is left.**

- A 13 to 17-year-old can let in anybody who has their link, including an adult.
- So can an under-13 whose parents have agreed, or one who said they were 13 or over.
- A nickname can hold a phone number or an account name elsewhere. This was checked: the filter accepts both.
- An adult can change their nickname at any time, with no limit found in the code. The lobby shows the current one and
  is designed to ask again every 2 seconds, so **it can be used as a slow, 24-character message channel**, including by somebody only
  waiting to be let in.
- Nicknames need not be unique, so somebody can copy a friend's.
- **Invitations to play are a new way for a friend to reach a child** (built, GS53, closed with `feature.friends`). Somebody on the list can
  ask a child who has Game Shed open, by nickname and game, with no words of their own. Three "Not now", the hourly limit and a switch for
  the child and the parent limit it. Levels here have not been reviewed for it.
- **A friends list raises the risk of contact** (built, GS52, and closed until `feature.friends` is opened). A link or one game can make a
  lasting connection. An under-13 whose parents have allowed friends can add somebody the parents don't know, and the parents find out only
  by looking at the list. The levels below were set without this and **need reviewing before it is opened**.

**Level: low, on condition that nickname changes are stopped from reaching a room (change 4 in
[`measures.md`](measures.md)). Without that change, record it as medium.**

Ofcom's grooming table [O4], for a service children can access, gives:

- **Medium** where grooming has happened, or users can communicate one-to-one with children **and** there are several
  risk factors.
- **Low** where comprehensive systems make grooming very unlikely, or there is no evidence of it and few or no risk
  factors.
- **Negligible** only where children cannot access the service.

We have no messaging and no evidence. But a nickname changed again and again, between a maker and one person asking to
join, is a thin form of one-to-one communication. Freeze the name and it is gone. Gaming is one of our risk factors;
child users and profiles also point to grooming in Ofcom's general table. Whether that is "few" or "several" is a
judgement. A level of medium would make this a service with one specific risk, and more measures would then apply
(for example complaint timeframes, ICU D4) [O3, O5].

### Impact and who is affected

Reach is small: a family or a room of at most 8. Harm from grooming would be severe for the child concerned, however
rare. Harm from a rude name is usually slight and short.

## Step 3: measures

**Result: low or negligible for every kind, so a "low-risk service"** [O3], if the grooming condition is met. The Codes' measures for all services still apply.
They are tabled in [`measures.md`](measures.md).

**Already designed**

| Measure | State |
|---|---|
| No chat, free-text messages, public profiles or friend search | Design rule |
| Blocked-word list for nicknames; administrators can reset one and stop an account | Built (GS6, GS9) |
| Rooms never listed; the maker lets each person in; refused people cannot ask again | Built (GS20), unused until GS22 |
| Under-13 family-only rule, checked on making, asking, letting in and at every ticket | Built (GS8, GS20) |
| Limits on making, asking and joining rooms | Built (GS20) |
| A parent's change of mind or a stopped account reaches a game in progress within 15 minutes, not at once | Designed; needs GS22 |
| The whole multiplayer feature can be closed | Built (GS10) |
| "Something's wrong" button | **Planned, not built** (GS37) |

**What remains:** the points under grooming; no way to report without signing in; no way to remove somebody from a room;
a narrow filter; no stored record of what a nickname was when it was complained about; one moderator.

## Step 4: report, review and update

- Nick is the whole governance body. Signing below is the report to it.
- Review **at least every 12 months**, and **before any significant change** [L6, O4, O6]. These are significant: each
  game played together (GS23 to GS26), any way to type to another player, showing one player's creations to another,
  public lists or leaderboards, matching strangers, a friends list, or payments.
- **Duck Face together (GS26) needs its own look.** Scraps can be turned and overlapped freely. A player could build a
  rude shape or a hate symbol, or spell something. If others see the table or the picture, "posting images" becomes a
  risk factor and several levels above must be reassessed. Passing the judge does not rule this out, as not every scrap
  need be used. Moth to a Flame, Shed Golf, Helium High and Tactical Command offer little to draw with.
- Watch: reports, names reset, accounts stopped, and whether anybody outside a family asks to join a child's room.

## Sign-off

| | |
|---|---|
| Reviewed by | |
| Date | |
| Decision (approve, change, stop) | |
| Risk levels accepted | |
| Conditions | |
| Signature | |
| Next review due | |

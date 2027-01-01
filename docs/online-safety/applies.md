# Does the Online Safety Act apply to Game Shed?

> **Drafted by an AI agent on 30 December 2026. It is not legal advice and the writer is not a lawyer.** Nothing here
> is decided or signed. Sources are listed, with their limits, in [`sources.md`](sources.md). `[TO DECIDE]` marks a gap.

## Answer

1. **Today: no.** Collecting is off, so nothing one player makes can reach another.
2. **Once accounts open: probably yes.** Nicknames are already shown between accounts inside a family.
3. **Once friends can play together: yes, on any sensible reading.**
4. **No exemption appears to fit.**
5. **While unsure, act as though it applies from the day `collect_data` is turned on.**

Point 2 is not in the spec. `spec.md` §10 and GS36 tie these papers to multiplayer only. A parent sees their child's
nickname, a second adult sees the others', and whoever opens a family invitation sees who sent it (`specs/families.md`).
That happens as soon as accounts open.

## What players can do to each other

| Can | Detail |
|---|---|
| See a chosen nickname | Up to 24 characters, checked against a blocked-word list |
| Send game moves | The multiplayer service passes on the game's own bytes without understanding them |
| Ask to join a room with its link | Whoever has the link. The maker sees the asker's nickname, and the asker sees the maker's |
| Let in or turn away | The maker only, and only somebody still waiting |

There is no chat, no sending of pictures or files, no list of rooms or people, no matching with strangers and no friends
list. Stars and feedback are seen only by administrators, though stars change the order of the games. Duck Face's "Save
picture" puts a file on the player's own device, and Helium High's "Copy result" puts a line on their clipboard. Neither
goes through Game Shed to anybody.

**Since that paragraph:** a friends list (GS52) and invitations to play (GS53) are built, and closed until `feature.friends` is opened.
An invitation is a new way for a friend to reach a child: a nickname and a game, with no words of the sender's (`specs/friends.md`).

**Two limits on "no free text".** A nickname is free text. And somebody who altered the game in their own browser could
send any bytes to the others already in their room. The unaltered games do not show such bytes as words or pictures
(`multiplayer/SPEC.md` §9 requires games to check them).

## Is it a user-to-user service?

The test is an internet service on which content generated, uploaded or shared by a user may be encountered by another
user. How much of the service that is makes no difference, and it is enough that the service allows it [L1, L4].

**For**

- "Content" covers anything communicated by means of an internet service, publicly or privately [L5].
- A nickname is chosen by a user and seen by others. A game move is made by a user and seen by others.
- A user name is one of the Act's own examples of "identifying content" [L5]. Identifying content is left out of the
  regulated kind only when it goes with email, text messages, one-to-one live voice or comments on the provider's
  content [L4]. Ours goes with none of those, so it counts.
- Ofcom's page for games counts users creating or changing profiles, avatars, objects or environments that others may
  meet, as well as chat [O1].

**Against**

- A move is a choice among things the game allows. One could say it is the provider's content, steered by a player.
- A nickname is tiny, filtered and shown only to family or to people one has let into a room.
- Ofcom's page for games gives no example as small as ours [O1].

**Weighing it.** The "against" points go to how risky the service is, not to whether it is in scope. The Act sets no
lower limit on size or on how much content is shared. The answer is very probably yes.

## Links with the UK

A service has them if it has a significant number of UK users, or the UK is a target market, or it can be used here and
there are reasonable grounds to see a material risk of significant harm [L2]. Game Shed is run from the UK, written in
British English for a UK audience and gives a UK address. **The UK is a target market.** The `.fun` address makes no
difference to that. Being small does not take it out.

## Exemptions

| Exemption [L3] | Fits? |
|---|---|
| Email only, text messages only, one-to-one live voice only | No |
| **Limited functionality:** users can only comment on or review the provider's content, share those, react to them or to the content with likes, emoji, votes or ratings, and show identifying content with these | **No** |
| Any mix of the above | No, for the same reason |

**The case for limited functionality:** players only react within content we made, and what they type is just a name.
**The case against, which is stronger:** a game move is neither a comment, a review nor a reaction. The nickname is
identifying content, but not linked to any of those. Stars and face ratings alone would fit; rooms do not.

The other exemptions in Schedule 1 are for internal business tools, public bodies and education or childcare [O2]. None
applies.

## What is uncertain

- Whether game moves alone are "content generated by a user". Nothing read decides it. It only matters if nicknames
  were removed.
- Whether family-only nicknames are enough before multiplayer. The text suggests so.
- Ofcom's checker [O2] is a guide, not a ruling. **Nick: run it, and keep a copy of the answer here.** `[TO DECIDE]`

## If it applies, what follows

| Duty | When | Paper |
|---|---|---|
| Illegal content risk assessment | Within three months of coming into scope [L21] | [`illegal-content-risk-assessment.md`](illegal-content-risk-assessment.md) |
| Children's access assessment | Within three months [L21] | [`childrens-access-assessment.md`](childrens-access-assessment.md) |
| Children's risk assessment | Within three months of being likely to be accessed by children [L21] | [`childrens-risk-assessment.md`](childrens-risk-assessment.md) |
| Safety, reporting, complaints, terms, records | No grace period was found for these, so have them on day one | [`measures.md`](measures.md) |
| Report child abuse content to the National Crime Agency | In force since 7 April 2026, whatever the size [L18, O16] | [`measures.md`](measures.md) |

## The under-16 restrictions are a different thing

Draft regulations laid on 8 December 2026 would stop under-16s holding accounts on some user-to-user services [O18, L24].
They are **not yet law**. The draft exempts a service whose **primary function is to let users play video games** [L24].
That describes Game Shed, so as drafted they would not apply. Check again when they are made, and before adding anything
such as a feed of players' creations.

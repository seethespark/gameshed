# Game Shed: data protection impact assessment

> **Draft for review. This is not legal advice.** Nothing here is approved or signed off. Written 29 December 2026
> from [`spec.md`](../../spec.md) and [`docs/data-design.md`](../data-design.md). No accounts are built yet, so most
> of this describes what the site **will** do. `[TO DECIDE]` marks a gap. `[CHECK]` marks a point not confirmed from
> a primary source.

## 1. What we do and why

Game Shed (gameshed.fun) is a UK website of free browser games, run by one person. Children will use it.
Today it has games and no accounts. Game files already keep a few things on the player's own device (section 2).

Phase 2 will add accounts, logins for under-13s made by a parent, family and staff groups, stars, feedback, play
statistics, error reports and games with friends. The aim is that people come back, play together and tell us which
games are good. Visitors will still play free games without an account.

The controller is Nick Whiteley. The address is on the privacy page.

**Nothing is collected yet.** The `collect_data` setting will be off, and stays off until this assessment is signed (GS35).

**Why we do this assessment.** The ICO's Children's code applies to online services likely to be accessed by
children. Its [standard 2](https://ico.org.uk/for-organisations/uk-gdpr-guidance-and-resources/childrens-information/childrens-code-guidance-and-resources/age-appropriate-design-a-code-of-practice-for-online-services/code-standards/)
expects an assessment of the risks to children. Game Shed expects children, so it needs one before any account opens.
[CHECK] The wording of the legal duty itself (UK GDPR Article 35) was not opened.

## 2. The data

**The lawful bases below are proposals.** [CHECK] UK GDPR Article 6 and the ICO's lawful basis guidance were not read for
this draft. The options usually weighed are consent, contract, legal obligation and legitimate interests.
Contract with a child also depends on whether the child can make one. Nick decides (section 9).

| Data (tables) | Purpose | Proposed lawful basis | Kept |
|---|---|---|---|
| Account: nickname, tier, active flag, last day used (`account`) | Run the account; show a name to friends | Contract (13+); parent's consent (under 13) | Until deleted, then scrubbed within 30 days, logs included. Unused accounts: one year, with a warning first |
| Email, password hash, Google identifier (`sign_in_method`) | Sign in, verify, reset. 13+ only for email and Google | Contract | As the account |
| Child's username and passphrase hash (`sign_in_method`) | Sign in without an email address | Parent's consent | As the account |
| Sessions (`session`) | Stay signed in | Contract | 90 days after last use, then deleted |
| Verify and reset links (`sign_in_token`) | Prove an email address; reset a password | Contract | Link works 48 hours or 1 hour; the row goes 7 days after |
| Passkeys and recovery codes, administrators (`passkey`, `recovery_code`) | Protect the admin area | Legitimate interests (security) | As the account |
| Sign-ins, failures, resets (`sign_in_event`). No IP or browser details | Spot attacks | Legitimate interests | 90 days |
| Keyed hash of an IP address or account (`attempt_count`) | Limit guessing and flooding | Legitimate interests | Until the time window ends |
| Roles (`account_role`) | Decide who may administer | Legitimate interests | As the account |
| Record of email sent: template, provider reference, time (`email_sent`) | Show that mail was sent | Legitimate interests | 90 days |
| Which adult looks after which child, when they confirmed it, friends setting (`guardianship`) | Parental control | Parent's consent; legal obligation [CHECK] | As the account |
| Groups, memberships, invitations (`player_group` and linked tables) | Families and staff | Contract | Invitations 7 days. Others as the account |
| Allow or block for one account (`gate_account_exception`) | Control access to a game | Legitimate interests | As the account |
| Stars (`game_vote`) | Order the games on the shelf | Contract | As the account |
| Feedback: face, comment, page, build (`game_feedback`). Under-13s send a face only | Improve games | Legitimate interests | Two years, then comment scrubbed and score kept. If the account is deleted first, the comment is scrubbed then |
| Visit records: game, time played, load time, error flag (`play_visit`). Only the day is kept. Linked to an account for players 13+ only | See what is played and what breaks | Legitimate interests | 90 days, then deleted |
| Daily totals (`game_usage`) | Trends | Not personal data if nobody can be picked out [CHECK] | Kept |
| "Something's wrong": the choice made, the room, who was in it and their nicknames then (`concern`, `concern_player`) | Keep children safe | Legitimate interests | Two years after it is dealt with, even if an account is deleted |
| Error reports: message, place in file, browser family (`client_error`). Quoted text, numbers and addresses are removed | Fix faults | Legitimate interests | 90 days after last seen |
| Room and seat records: who made it, who asked to join, who was let in (`multiplayer_room`, `multiplayer_room_seat`) | Let friends play | Contract (13+); parent's consent (under 13) | 30 days after the room ends |
| Invitations to play: which room, who was asked, when and the answer (`room_invitation`); the switches that stop them | Ask a friend to play, and stop being asked | Contract (13+); parent's consent (under 13) | 30 days after the room ends |
| Friends: pairs, links to add one, and "don't ask again" (`friendship`, `friend_link`, `friend_refusal`) | Play together again; stop being asked | Contract (13+); parent's consent (under 13) | Until removed or the account is deleted, then 30 days. Links about 7 days after they end |
| Room files on the multiplayer server: nicknames, game state, seats | Survive a restart ([multiplayer spec](../../multiplayer/SPEC.md)) | As above | Deleted when all leave, or after the empty-room time (7 days at most) |
| IP addresses at the web and multiplayer servers | Deliver pages and messages; rate limits | Legitimate interests | [TO DECIDE: hosting and server log periods] |
| Change history (`<table>_log` shadow logs). Password hashes are left out | Show who changed what | Legitimate interests | Two years; personal fields scrubbed with the record |
| Evidence copy for a serious report: the concern, and two weeks of what is held about the people in it, encrypted (`evidence_hold`) | Report child abuse; answer the police | Legal obligation [CHECK] | One year, longer for a stated reason |
| Keyed hashes of banned addresses and Google identifiers (`kept_out_identity`) | Keep banned people out | Legitimate interests; legal obligation [CHECK] | [TO DECIDE: proposed until lifted, reviewed yearly] |
| Complaints and data requests | Answer them | Legal obligation | [TO DECIDE] |
| On the device only: sign-in cookie; creatures spotted in the shed; a note that you visited; mute, speed, best scores and progress in games | Keep you signed in; remember your choices and progress | See "Device storage" below | Cookie: 90 days from the last visit. Others: until cleared |

No birthday, location, real name (unless someone types one), photo or payment detail is asked for. Google sends a
name; we will not store it. A nickname or a comment could still contain a real name.

### Device storage and statistics (PECR)

The Data (Use and Access) Act 2025 changed the rules on storing or reading information on a device. The ICO's
[page on exceptions](https://ico.org.uk/for-organisations/direct-marketing-and-privacy-and-electronic-communications/guidance-on-the-use-of-storage-and-access-technologies/what-are-the-exceptions/)
says no consent is needed where one applies. Those that matter here:

- **Strictly necessary** for a service the person asks for. Signing a person in is an example. This should cover the
  sign-in cookie, and probably saved progress. [CHECK] best scores, the spotter's slate and the visit note.
- **Appearance:** remembering how someone likes the service to look or work. This may cover mute and speed. It needs
  clear information and a simple, free way to object.
- **Statistical purposes:** totals used to improve the service. It also needs clear information and a simple, free way
  to object. A company helping with this must act only for us, and we must say so. Tracking or profiling people is
  outside it.

**Play statistics store nothing on the device, but that doesn't take them outside the rules.** They use what the running
page knows (time visible, recent input, load time, errors, browser family) and send it to us. Since 5 February 2026
[regulation 6](https://www.legislation.gov.uk/uksi/2003/2426/regulation/6) has also covered collecting information a device
gives out by itself. **So plan as if the rules apply:** explain
the statistics, and give everyone a free way to turn them off (section 9, proposal A).

## 3. Who sees it, and which companies process it

| Who | What they get | State |
|---|---|---|
| Other players in a room | Your nickname and your game moves | GS19 to GS22 |
| A parent | Their own child's account and the data held about it | GS8. [TO DECIDE: whether a download shows others who shared a room] |
| Administrators | Accounts, groups, usage, votes, feedback, errors, audit | GS9 onwards. Passkey required |
| Triage software agents | Counts, error groups and redacted comments through the Insights API | GS17. [TO DECIDE: which AI company runs them, and its terms] |
| Vercel | Hosts the web server (London region). Handles every request, including IP addresses | [TO DECIDE: contract, log period, where data goes] |
| GitHub (Microsoft) | The nightly backup, in a private repository: the whole database, encrypted before it is stored with a key GitHub doesn't hold, for 30 days. The machine that makes it, GitHub's too, handles it unencrypted for about a minute | [TO DECIDE: contract, where data goes] |
| Database host | Holds everything in section 2 | [TO DECIDE: host, contract, region] (GS38) |
| Postmark (ActiveCampaign, LLC) | Email address and message, for players of 13 and over. Never a child's | Data is held in the US ([marketplace listing](https://slack.com/marketplace/A8LSJN934-postmark-bot)). [Messages kept 45 days](https://postmarkapp.com/euprivacy); bounced addresses indefinitely. ActiveCampaign [offers the UK Addendum](https://www.activecampaign.com/legal/gdpr-updates/privacy-shield) with its data processing agreement, which **Nick must sign**. [CHECK] that the agreement in force covers Postmark |
| Virtual machine host | Runs multiplayer: nicknames, moves, IP addresses | [TO DECIDE: host and country] |
| Google | Only if someone chooses Google sign-in. They learn that the person signed in to Game Shed | GS7 |
| Have I Been Pwned (range API) | Only the first five characters of a password hash. No email, name or full hash. Its server sees our server's address | GS6 |

No advertising. No third-party scripts. Data is not sold.

**International transfers.** Some of these companies may hold or reach data outside the UK. [CHECK] where each one
does. The ICO's [transfers guidance](https://ico.org.uk/for-organisations/uk-gdpr-guidance-and-resources/international-transfers/)
lists these routes: adequacy regulations (including a UK extension for the US), safeguards such as the IDTA or
Addendum with a data protection test, and limited exceptions. Only that index page was read. Pick a route for each
provider before accounts open.

## 4. Necessity

- **Account, nickname, sign-in:** needed for friends, stars and families. Playing needs none of them.
- **Email:** needed to reset a password. Children have none.
- **Guardianship:** needed to give a parent control.
- **Play statistics:** useful, not essential. Visitors and children are not linked to anything. Players of 13 and over
  are linked to their account so they can be counted once. That includes 13 to 17-year-olds. Nick has decided to keep the link (section 9).
- **Feedback comments:** useful, not essential. Under-13s cannot type one.
- **Room records:** needed to control who joins. They do show, for 30 days, who played with whom.
- **Friends list:** useful, not essential. It saves sending a link each time.
- **Left out on purpose:** chat, public profiles, friend search, leaderboards, location, advertising, birthdays.

## 5. Risks

Likelihood and harm are a judgement: low, medium or high.

| Risk | Likelihood | Harm | What reduces it | What remains |
|---|---|---|---|---|
| A child says they are 13 or over and signs up alone | High | Medium | Same safe settings for everyone; no chat | **Medium.** Their email is held without a parent knowing. Under-13 room rule will not apply to them |
| Someone claims to be a child's parent | Low to medium | Medium | Verified email; says they are 18+ and responsible | **Medium.** Self-declared. An adult can make a "child" login for anyone |
| A stranger gets into a child's room | Low | High | No room list; maker lets each person in by nickname; parent's agreement for under-13s; no chat | Low to medium. Nicknames can be copied. A child decides who to admit |
| Somebody a child's parent doesn't know becomes the child's friend, and stays in reach | Medium | High | A parent must allow friends; both sides say yes; no search or messages; the parent can see the list and remove anybody for good | **Medium.** The parent isn't asked about each friend and finds out only by looking. A child who said they were 13 or over has no parent here. Nick's decision, 1 January 2027 |
| A nickname or username holds a real name or something nasty | Medium | Medium | Advice not to use full names; shown only inside a room | Low. A word list, no room for a phone number, names that stay the same in a room, and "Something's wrong" (GS37, GS42) |
| A friend uses invitations to reach or pester a child | Medium | Medium | Friends only, with no words of the sender's; 2 minutes; 20 an hour; three "Not now" stops them for the day; either a child or a parent can turn invitations off | Low to medium. It is a new way for a friend to reach a child while the child is on the site |
| Contact or bullying through game moves or nicknames | Low | Medium | Friends only; no free text in games | Low. A modified browser could send odd game data |
| Personal details typed into feedback | Medium | Medium | Under-13s send faces only; comments redacted for agents; scrubbed after two years | Medium for 13 to 17-year-olds |
| Someone guesses a password or a child's passphrase | Low to medium | Medium | Long passwords; breached-password check; generated passphrase; slow hashing; limits; same answer for all failures | Low. A passphrase can be shared or overheard |
| Database or backup is leaked | Low | High | Hashed passwords; no child email; few fields; limited database rights; encrypted settings | Low to medium. 13+ email addresses could be exposed |
| A parent or other adult misuses control of an account | Low | Medium | Child is told what the parent can do; two guardians must both allow friends | Medium in family disputes. [TO DECIDE: how to handle them] |
| Data kept too long | Medium | Low to medium | Set periods for visits, rooms, sign-ins, feedback | Low, once the deletions are built and tested |
| A provider moves data abroad without proper safeguards | Medium | Medium | Contracts and a transfer route for each | Open until checked |
| A child cannot report a worry or use their rights | Medium | Medium | Child's page says to tell a grown-up | **Medium.** No online tool is designed |
| One person runs everything and misses a request or breach | Medium | Medium | Keep data small; diary dates for complaints | Medium. [TO DECIDE: cover and breach plan] |

## 6. The Children's code: 15 standards

Titles follow the ICO's [list of standards](https://ico.org.uk/for-organisations/uk-gdpr-guidance-and-resources/childrens-information/childrens-code-guidance-and-resources/age-appropriate-design-a-code-of-practice-for-online-services/code-standards/).
[CHECK] whether the ICO has revised the code since the 2025 Act.

| # | Standard | State | Why |
|---|---|---|---|
| 1 | Best interests of the child | Open | "Safe for a nine-year-old by default" is the rule. No children or parents have been asked yet |
| 2 | Data protection impact assessments | Open (GS4) | This draft is not reviewed or signed |
| 3 | Age appropriate application | Met once built (GS6, GS8) | One safe set of rules for all. Age is self-declared |
| 4 | Transparency | Open (GS4; point-of-use notes have no item) | Two pages drafted. The spec has no short notes where data is collected |
| 5 | Detrimental use of data | Met once built (GS12, GS16, GS34) | No streaks, countdowns, adverts or pull-back messages |
| 6 | Policies and community standards | Open | No terms or behaviour rules are written, and no way to enforce nickname rules |
| 7 | Default settings | Met once built (GS8, GS10, GS20) | Under-13 friends setting starts off. For 13+, rooms are allowed from the start |
| 8 | Data minimisation | Met once built (GS5, GS12, GS15) | Few fields. Visits are linked for 13+; see section 9 |
| 9 | Data sharing | Open | Providers are not all chosen or under contract |
| 10 | Geolocation | Met | No location feature. Keep it that way |
| 11 | Parental controls | Met once built (GS8) | Child is told what the parent can do. A parent cannot watch play; if that changes, show a clear sign |
| 12 | Profiling | Met once built (GS16) | No profiling. The shelf order is the same for everyone |
| 13 | Nudge techniques | Met once built (GS10, GS16) | No nudges designed. Recheck padlocks if a Family tier is sold |
| 14 | Connected toys and devices | Met (does not apply) | No connected product |
| 15 | Online tools | Open (no item) | Parents get download and delete. Others can delete. There is no access request or "report a worry" tool |

## 7. Other duties

### Complaints

The ICO [says these duties are now in force](https://ico.org.uk/about-the-ico/media-centre/news-and-blogs/2026/06/new-data-protection-complaints-law-now-in-force/)
under the 2025 Act (page dated 23 June 2026). We must give people a clear way to complain, acknowledge within 30
days, look into it properly and tell them the outcome. This applies as soon as we hold personal data. It needs a
contact address and a simple written process. [CHECK] the Act's own text,
[section 103](https://www.legislation.gov.uk/ukpga/2025/18/section/103), was not opened.

### ICO data protection fee

- The [2025 fee regulations](https://www.legislation.gov.uk/uksi/2025/63/made) set tier 1, for micro organisations, at
  **£52** a year from 17 February 2025. Paying by direct debit costs less.
- The [exemptions](https://www.legislation.gov.uk/uksi/2018/480/schedule) include personal or household use, staff
  administration, your own marketing, accounts and records, and some not-for-profit work.
- Running a public website with player accounts does not appear to fit any of them. **So a fee is probably due**
  once Game Shed processes personal data as planned. It may be due already, for example because of server logs.
- [CHECK] Confirm with the ICO's fee self-assessment, linked from its
  [fee guide](https://ico.org.uk/for-organisations/data-protection-fee/data-protection-fee/). The copy of that guide
  we could read still showed the old amounts. It gives tier 1 as turnover of £632,000 or less, or 10 or fewer staff.

### Under-13s and consent

[UK GDPR Article 8](https://www.legislation.gov.uk/eur/2016/679/article/8) sets the age at **13**. Below that, someone with
parental responsibility must give or authorise consent, and we must make **reasonable efforts to check** that they did,
given the technology available. The government can now raise the age by regulations, to 16 at most, so the age should be a
setting and not fixed in code.

**Nick's decision, 29 December 2026:** a verified email address and a declaration are enough. Little is held, and there is
no chat or contact with strangers.

### Online Safety Act 2023

**It probably applies once friends can play together. Plan for it.**

- [Section 3](https://www.legislation.gov.uk/ukpga/2023/50/section/3) covers any internet service where something one user
  generates or shares may be met by another. It doesn't matter how small a part of the service that is, or whether anyone
  has yet done it.
- [Ofcom's page for games](https://www.ofcom.org.uk/online-safety/the-online-safety-act-and-gaming-know-the-risks-know-the-rules-know-how-to-comply)
  counts players interacting through profiles, avatars, objects and the game world, and lobbies that connect people, as well
  as chat. It doesn't directly cover our case: nicknames and moves among invited friends, with no chat. Ofcom has a tool for
  checking.
- The rules cover individuals and very small services too.
- [Schedule 1, Part 1](https://www.legislation.gov.uk/ukpga/2023/50/schedule/1) exempts some services. The limited
  functionality exemption (paragraph 4) covers comments, reviews and reactions to the provider's own content. It does not
  mention games, moves or nicknames shown in a game. The others read do not fit.
- Ofcom's page lists an illegal content risk assessment, a children's access assessment, a children's risk assessment if that
  one calls for it, protections to match, and records kept under review. Do these before multiplayer opens.
- Today's site, with single-player games only, has nothing one user makes that another meets.

## 8. Conclusions

The design holds little data and avoids the biggest dangers: no chat, no strangers, no adverts, no tracking.
It is **not ready for public accounts**. Still to do:

1. Choose providers, sign their terms and settle transfers.
2. Confirm lawful bases, and that the check on parents is enough.
3. Set every missing retention period.
4. Provide a contact address, a complaints process, and a way for children to report a worry.
5. Give people a way to turn statistics off, and settle the fee.
6. Do the Online Safety Act assessments before multiplayer opens.

No remaining risk has been judged high. Several are medium, and Nick must decide whether to accept them. [CHECK] If
a high risk remains that cannot be reduced, the ICO may need to be consulted first.

### Conflicts with the spec

Found while drafting, and answered in section 9.

1. **Device storage.** §3 says only one cookie and no storage for statistics. The games and shed page already use
   browser storage. Some may need information and a way to object. There is no control for that. Remembering an
   objection would itself be stored on the device.
2. **Statistics.** §3 and §7 have no way to turn them off. The careful reading of the PECR exception needs one.
3. **Google sign-in.** GS7 uses state, nonce and PKCE. These usually need a short-lived cookie as well. §3 allows
   one cookie only.
4. **Children and complaints.** §8 lets under-13s send faces only, and no other route is designed. A clear way to
   complain and to report a worry is needed.
5. **Short notes at the point of use** (code standard 4) are not in the spec.
6. **Retention.** Several tables had no period. "Daily totals are kept" is fine only if nobody can be picked out.

## 9. Proposals and decisions

### Changes to the spec

Proposed by the lead agent. **D was turned down on 29 December 2026:** Nick needs to see ongoing use, so visits by players of
13 and over stay linked to their account for 90 days. That is a judgement he is making as controller, and 13 to
17-year-olds are included because we don't know who they are. The switch in A is what lets anyone opt out. The rest are now
in `spec.md` and `docs/data-design.md`, and are approved when PR 4 is merged.

| | Proposal | Answers |
|---|---|---|
| A | **An off switch for statistics** on the privacy page, for everyone, signed in or not. The choice is remembered on the device and for nothing else | Conflicts 1 and 2 |
| B | **A "Something's wrong" button** in every room and on the shed. Fixed choices and no typing: a bad name, someone I don't know, something else. It goes to the administrator, and to the parent if the player is under 13 | Conflict 4; standard 15; Online Safety Act |
| C | **Nickname rules:** a blocked-word list, and administrators can reset a name | Standard 6 |
| D | *Turned down.* **Stop linking visits to accounts.** Use a code made from the account that changes every day, so we can count people in a day but not follow anyone from one day to the next. We don't know who is under 18, so this covers everyone | Section 4; decision 5 |
| E | **Allow one short-lived cookie** during Google sign-in, deleted as soon as it finishes | Conflict 3 |
| F | **One-line notes** where we ask for something, saying why | Conflict 5 |
| G | **Fill the retention gaps:** unused accounts, one year, with a warning by email; used links, 7 days; email records, 90 days; errors, 90 days after last seen; change history, two years; backups, 30 days at most | Conflict 6 |

### Decisions only Nick can make

1. An email address to publish beside the postal one. The ICO expects complaints to be easy to make.
2. Virtual machine host, database host, regions, and AI triage provider.
3. Lawful basis for each row in section 2, after checking.
4. *Decided:* how to check a parent, and that visits stay linked for players of 13 and over.
5. *Approved with PR 4:* the statistics switch, how long things are kept, reporting a worry, and nickname rules.
6. Whether to name a children's helpline.
7. Whether to pay the ICO fee (after the self-assessment).
8. Whether the Online Safety Act applies, or take advice, before GS19.
9. Whether to ask some parents and children about the design.
10. Whether to accept the remaining risks.

## 10. Sign-off

| | |
|---|---|
| Reviewed by | |
| Date | |
| Decision (approve, change, stop) | |
| Risks accepted | |
| Conditions | |
| Signature | |
| Next review due | |

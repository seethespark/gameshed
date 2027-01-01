# Families and children's logins (GS8)

People of 18 and over can make logins for their children, and share looking after them with one other adult. Like the rest
of accounts, none of it exists while `collect_data` is off.

## Pages

| Address | For |
|---|---|
| `/family` | The children, adding one, and the other adult. Not for children |
| `/family/join?link=` | Opened by the other adult |
| `/account`, for a child | Their nickname, signing out, and what their parent can see and do |
| `/handover?link=` | Opened by a young person taking their login over |

## Rules

- **A child signs in** with a username and four secret words, at the same page as everyone else. Capitals, spaces and hyphens
  in the words don't matter.
- **The words come from our own list** of 560 things a child can picture and spell. Public lists have words no parent would
  want. Four of them make nearly a hundred billion combinations.
- **They are shown once,** in the answer to the form. A parent can get new ones, which signs the child out everywhere.
- **A parent's password** is needed to add a child, allow friends, delete a login, or invite or remove an adult, because a child
  may be sitting at a parent's computer. Somebody who signs in with Google adds a password first (`specs/google-sign-in.md`). Stopping friends, renaming and signing out don't need it.
- **A child's login has no powers.** It can't change its nickname or words, delete itself, or open the family page.
- **A family** has one or two adults and up to 10 children. Nobody belongs to two families.
- **The other adult** joins with a link the first one passes on, so we never ask for somebody else's address. It works once, for
  7 days, and a new link ends an older one. They must say they are 18 or over with parental responsibility.
- **Both adults look after every child,** and can do the same things. Only the one who made the family can remove the other.
- **Friends** are allowed only when every adult looking after the child agrees. So when a second adult joins, it goes back to
  family only until they agree too.
- **Deleting an adult's account** deletes the children only they look after, and says so first. Otherwise the family passes
  to the other adult.
- **Everyone can download** what we hold about them, and a parent about their child.
- **A child's friends** (`specs/friends.md`) are listed for a parent at `/family`, by nickname and when added. Removing one also stops that
  person asking again. A parent doesn't approve each friend: they see additions only by looking. Stopping friends hides the list both ways.
- **Being asked to play:** a friend on the list can ask a child who has Game Shed open. A parent can stop this at `/family` without
  removing anybody. Either adult's switch is enough, and the child is told their grown-up has done it.

## Threats

| Threat | Answer |
|---|---|
| **A child gives themselves permission** on a parent's signed-in computer | The parent's password is asked for |
| **Somebody reaches another family's child** | Every change checks the adult looks after that child. Anyone else's child is "not found", the same as one who doesn't exist. Tested for every form |
| **Guessing a child's words** | The same limits, slow hashing and answer as passwords |
| **Finding children by username** | Signing in never says whether a username exists. Adding a child does, so it is limited to 60 changes an hour, and needs a confirmed account |
| **An invitation reaches the wrong person** | It works once, expires, and shows only the nickname of who sent it. The adult who made the family can remove whoever used it |
| **A child is left with nobody** | The database refuses it when the transaction ends, whatever the code does |
| **Two changes at the same moment** | The database locks the account before checking who looks after it, and which family it is in |
| **"I never agreed to that"** | The change log records which adult's row changed and when |

Anybody can still claim to be a parent. That risk is accepted in the privacy assessment.

## Handing a login over at 13 (GS40)

1. A parent gives the young person's email address, types their own password and says they are 13 or over. Somebody who
   signs in with Google adds a password first.
2. The address waits in `login_handover`, which is **never a way of signing in**: otherwise anybody joining with that
   address could take the login over. A new request replaces the old one. The parent can cancel. It lasts 7 days, and the
   row is really deleted.
3. The address is emailed a link. If it already has an account, its owner is told that instead. The parent sees the same
   page either way.
4. The young person opens the link, types the username they use now, and chooses a password.
5. The account keeps its identity and nickname. The username and secret words stop working, nobody looks after it any
   more, its sessions end, and they are signed in. The adults who looked after them are emailed.

**Afterwards** they stay in the family as **grown**: not a child, and not one of the adults. They see only whose family it
is, and can leave. They can't add, invite or manage anybody, or own a family, and don't count towards the limit of two
adults or keep a family going. The one who made the family can remove them, with a password. Their role in
`player_group_membership` is `grown`.

| Threat (STRIDE) | Answer |
|---|---|
| **Spoofing:** somebody else opens the link | It needs the username too. It works once, for 7 days, and only while whoever asked still looks after the child |
| **Spoofing:** somebody joins with the address first | The waiting address signs nobody in. An unconfirmed account there is erased; a confirmed one stops the handover |
| **Tampering:** a child at a parent's computer sends it to themselves | The parent's password is asked for |
| **Repudiation** | `handover_asked` and `handed_over` in `sign_in_event`, and the adults are emailed |
| **Information disclosure:** a parent tests whether an address has an account | Same answer and page either way. Only the address's owner is told |
| **Denial of service:** filling somebody's inbox | 4 emails an hour to an address, and the family change limit |
| **Elevation:** the grown one acts as an adult | Every family change refuses them. Tested |

**What is left.** We can't check anybody's age. A parent could give their own second address and take the login for
themselves, which gains nothing they didn't have. Sending takes as long as the mail does, and both cases send one email.

## Not in this item

Enforcing the friends rule in rooms (GS20). Deleting unused accounts is in `specs/deletion.md`.

## Success signal

Child logins made per parent, and used in the week after: `child_added` and `signed_in` in `sign_in_event`. Handovers
finished: `handed_over` against `handover_asked`.

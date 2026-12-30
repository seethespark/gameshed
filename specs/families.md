# Families and children's logins (GS8)

People of 18 and over can make logins for their children, and share looking after them with one other adult. Like the rest
of accounts, none of it exists while `collect_data` is off.

## Pages

| Address | For |
|---|---|
| `/family` | The children, adding one, and the other adult. Not for children |
| `/family/join?link=` | Opened by the other adult |
| `/account`, for a child | Their nickname, signing out, and what their parent can see and do |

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

## Not in this item

Handing a login over at 13 (GS40), the family's part in deleting unused accounts (GS39), and enforcing the friends rule
in rooms (GS20).

## Success signal

Child logins made per parent, and used in the week after: `child_added` and `signed_in` in `sign_in_event`.

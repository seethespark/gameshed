# Joining and signing in (GS6)

**Status:** for Nick's decision with its pull request. Folds into `spec.md` §3 when accepted.

People of 13 and over can make an account with an email address and password, sign in, recover, change and delete it.
None of it exists while `collect_data` is off: the addresses are "not found" and nothing can be posted.

## Pages

| Address | For |
|---|---|
| `/join` | Age question, nickname, email, password |
| `/confirm?link=` | Opened from an email. Asks for the password, then signs in |
| `/sign-in`, `/sign-out` | |
| `/forgot`, `/reset?link=` | A new password |
| `/account` | Nickname, password, sign out here or everywhere, delete |

Plain forms with no script. Private, never cached, and they work with a password manager.

## Rules

- **Under 13** gets a page saying to ask a parent. Nothing typed is kept.
- **Passwords** have at least 8 characters, and needn't mix kinds. Refused if known from a leak, among the NCSC's most common, a short piece
  repeated, or the person's own address or nickname. If the leak check can't be reached, the rest still applies.
- **Confirming takes the link and the password.** Otherwise a stranger could join with your address and their password, and
  be let in when you clicked the link.
- **An unconfirmed account belongs to whoever joined last.** Nobody has shown the address is theirs, so earlier attempts and
  their links stop working.
- **Sessions** last 90 days from the last visit. Changing or resetting a password ends them all but the one in use.
- **Links** work once: 48 hours to confirm, an hour to reset.
- **Deleting** needs the password. The nickname, address and password go at once, from the logs as well.

## Limits

| What | Allowed |
|---|---|
| Wrong passwords for one account from one place | 10 in 15 minutes |
| Tries at one account from everywhere | 100 in 15 minutes |
| Tries from one place | 50 in 15 minutes |
| Emails to one address | 4 an hour |
| Joining and asking for new passwords from one place | 20 an hour |

The first is what somebody guessing meets. It is tied to where they are, so they can't lock the owner out with it. A place is
an IP address, or a /64 for IPv6, kept only as a keyed hash until its time is up.

## Threats

| Threat | Answer |
|---|---|
| **Guessing passwords** | Argon2id, the limits above, and refusing passwords already on attackers' lists |
| **Finding out who has an account** | The same words, status and work for every failure. Joining and forgotten passwords take at least 1.5 seconds whatever happens. The owner is told by email instead |
| **Finding out who is banned** | A banned address gets the same words, status and time as any other, and is told by email (`specs/evidence.md`) |
| **Planting a password on somebody's address** | Confirming takes the password, and a newer attempt ends an older one |
| **Forms posted from other sites** | Refused unless the browser says they came from this address. Cookies are `SameSite=Lax` |
| **Stealing a session** | Cookies are out of reach of scripts, HTTPS only and tied to this address by `__Host-`. Only a hash is stored |
| **Links in emails pointing elsewhere** | They are built from a setting, never from the request |
| **Links leaking** | `no-referrer`, single use, short lived. Vercel's own logs do show them, which is another reason confirming needs the password. **A reset link in those logs would work for up to an hour** for anyone who can read them, which is only Nick |
| **Filling the disk or the bill** | Limits come before any hashing or email. Forms over 16 KB are refused |
| **"I didn't do that"** | `sign_in_event` records what happened to which account, never the address that was tried |

## Not in this item

Changing an email address, children's logins (GS8), Google (GS7), passkeys (GS9) and deleting old records on time (GS39).

## Success signal

Of the people who start joining, the share who confirm: `joined` and `confirmed` in `sign_in_event`.

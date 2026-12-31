# Roles, passkeys and the admin area (GS9)

Where the site is looked after. Like accounts, none of it exists while `collect_data` is off.

## Pages

| Address | Permission | For |
|---|---|---|
| `/admin` | Any role | The menu |
| `/admin/passkey`, `/admin/passkey/add` | Any role | Using a passkey, or adding one. The only pages open before a passkey is used |
| `/admin/passkeys` | Any role | Your own passkeys and recovery codes |
| `/admin/accounts` | `accounts.manage` | Find somebody, stop or allow them, stop and keep them out, lift a ban, reset their nickname, or allow them another |
| `/admin/evidence`, `/admin/concerns/keep` | `evidence.manage` | Keep and look after evidence for a serious report (`specs/evidence.md`) |
| `/admin/roles` | `roles.assign` | Who holds each role, giving and taking away. Making and deleting takes `roles.manage` |
| `/admin/settings` | `settings.manage` | Every setting. `collect_data` can be turned off here, never on |
| `/admin/insights` | `insights.read` | Make and revoke the tokens agents read production with (`specs/insights.md`) |
| `/admin/audit` | `audit.read` | Who changed what, and when. Never the values |

Gates, Groups, Usage, Votes, Feedback and Errors arrive with their own items.

## Rules

- **Anything somebody may not see is "not found",** in the same words as an address that doesn't exist. That covers visitors,
  players and children too.
- **Every route names its permission** in one table, `routes` in `website/internal/admin`. A test tries each as a visitor, a player,
  a child, somebody with every other permission, and somebody with only that one.
- **A passkey** must have been used in this browser in the last 12 hours. The administrator stays signed in for playing.
- **Adding a passkey** takes a passkey used lately, or a recovery code. A stolen password isn't enough.
- **The first administrator** joins like anyone else, then `gameshed-admin make-admin` gives them the role and one code. It is
  also the way back in for somebody who has lost everything.
- **Giving somebody a role on the page** shows a code to pass on, if they have no passkey.
- **Eight recovery codes** come with the first passkey. Each works once, and they are shown once.
- **Nobody can give out a permission they don't have,** and somebody must always be able to give out roles. The database
  enforces the second, even when two administrators remove each other at the same moment.
- **The built-in role** always has every permission, new ones included. It can't be renamed or deleted.
- **Searches are posted,** so names and addresses don't end up in the host's logs. Email addresses are never shown.

## Threats

| Threat | Answer |
|---|---|
| **A stolen password or session** | No admin page opens without the passkey, and a new one can't be added without a code |
| **A look-alike site** | A passkey only answers to the address it was made for, and the server checks which site it was |
| **Replaying an answer** | Each question is random, kept with the session, used once and good for 5 minutes |
| **A copied key** | A use count going backwards is refused |
| **An administrator giving themselves more** | Only permissions they hold can be given out |
| **Locking everyone out** | The last holder can't be removed, stopped or deleted. `make-admin` is the way back |
| **"It wasn't me"** | The log records who made each change. The site can read it but not alter it |
| **Secrets leaking from the settings page** | Shown only as set or not, with the last 4 characters of long ones |
| **Script in a nickname** | Every page is escaped, and only our own one script may run |

## Success signal

`passkey_used` in `sign_in_event`, and no `passkey_refused` that isn't followed by one.

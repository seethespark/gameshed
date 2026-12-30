# Signing in with Google (GS7)

**Status:** for Nick's decision with its pull request. Folds into `spec.md` §3 when accepted.

People of 13 and over can use a Google account instead of a password, or as well as one. Children's logins never can.
None of it exists while `collect_data` is off, or until both `google_client_id` and `google_client_secret` are set: the
button isn't shown and the addresses are "not found".

## Pages

| Address | For |
|---|---|
| `/google` | Sends the browser to Google. `?for=connect` adds Google to the account; `?for=confirm` checks it is still you |
| `/google/callback` | Where Google sends the browser back. It only checks, then moves on |
| `/google/finish` | Asks for what is still needed: a password to join the two, or age and a nickname for somebody new |
| `POST /google/link`, `POST /google/join` | Those two forms |
| `POST /account/google/disconnect` | Stops Google working for the account |
| `POST /account/password/add` | A first password, for an account that only has Google |

The way in is a link, never a form. The pages say `form-action 'self'`, which would stop a form being redirected to
Google, so the policy stays as it is.

## Rules

- **The flow** is OpenID Connect's authorisation code, with PKCE (S256), `state` and `nonce`. We ask for `openid` and
  `email` only, and Google is asked to show its account chooser every time.
- **The ID token is checked** before anything it says is used: signed with RS256 by one of Google's published keys, made by
  Google, for our client, not expired, carrying this sign-in's nonce, with a verified address.
- **Google's keys** are kept for an hour. A key we don't know means they are fetched again, at most once a minute.
- **One cookie** holds what the flow needs, encrypted and signed. It lasts 10 minutes and goes when the flow ends, however
  it ends. It can't be read or changed by script or by hand. Nothing about the flow is kept in the database.
- **The address Google returns to** is `site_address` + `/google/callback`. It is never taken from the request.
- **Accounts are matched on Google's own identifier** (`sub`), never on the email address.
- **The name and picture** Google holds are not asked for, stored or logged.

### The first time with a Google account

| What we find for the verified address | What happens |
|---|---|
| A confirmed password account | It asks for that account's password, once, and then joins the two. Nothing is joined silently |
| An account nobody has confirmed | It doesn't count. Nobody showed the address was theirs, and Google has. It is deleted when the new account is made |
| Nothing | It asks "13 or over?" and for a nickname. Only then is anything stored |

Under 13 gets the same "ask a parent" page as joining by email, and nothing is kept.

Joining by email with an address that a Google account already uses answers like any other, and sends the "you already have
an account" email. Asking for a new password for it sends an email saying to use Google.

### One account, one or two ways in

- An account has a password, Google, or both. It has at most one Google account.
- **Connecting** takes the account's password, because a child at a parent's computer could otherwise connect their own
  Google account and have the parent's login for good.
- **Disconnecting** takes the password, so it is only offered when there is one. It signs other browsers out.
- **Adding a password** takes a fresh Google check. It signs other browsers out.
- Nobody can remove their only way in. A password can't be removed at all.
- **A reset by email disconnects a Google account with a different address.** Somebody taking an account back shouldn't leave
  an intruder's Google attached.

### Where a password used to be asked for

Deleting the account, changing the password, and everything in a family that needs a parent's password:

- **An account with a password** types it, as before, whether or not Google is connected. Google is not another way past it.
- **An account with no password** needs a session made by signing in with Google in the last 5 minutes. A link, "Check it's
  you with Google", does that. It must be the same Google account, and it replaces the session the browser had.

No new record is needed: an account with no password can only get a session from Google, so the session's age is the age of
the Google check.

## Limits

| What | Allowed |
|---|---|
| Returns from Google from one place | 30 in 15 minutes |
| Wrong passwords when joining the two | The same counts as signing in; when connecting from the account page, the same as deleting |
| New accounts from one place | The same count as joining by email |

## Threats

| Threat | Answer |
|---|---|
| **Spoofing:** a made-up or borrowed token | Signature, issuer, audience, expiry and nonce are all checked |
| **Spoofing:** someone else's code fed to your browser | `state` must match your cookie, and the code is useless without its PKCE verifier and nonce |
| **Spoofing:** an account planted on your address before you arrive | Unconfirmed accounts are deleted, not joined. A confirmed one needs its password |
| **Spoofing:** an address Google vouched for long ago and somebody else now has | Matching is on `sub`. An address alone never opens an account |
| **Tampering** with the cookie or the forms | AES-256-GCM with a key made from `ENCRYPTION_KEY`, with its own end time inside. Forms from other sites are refused |
| **Repudiation** | `sign_in_event` records joining, signing in, connecting and disconnecting |
| **Information disclosure** | No tokens, addresses or names in the log. The cookie is encrypted. Whether an address has an account is only said to somebody Google says owns it |
| **Denial of service:** making us fetch from Google | Returns are limited, a bad `state` fetches nothing, and unknown keys refetch once a minute at most. Ten second timeout |
| **Elevation:** a child at a parent's computer | A parent with a password types it. See below for a parent without one |

**Accepted risk, for Nick to judge.** For a parent with no password, "a fresh Google check" shows that the browser is signed
in to their Google account, not that the parent is the one at it. Google doesn't promise to ask for its password again, so a
child at an unlocked computer could click through and add a login, allow friends or delete. The family page says to add a
password if children use the computer. The stricter choice would be to require a password before anyone can have a family.

An address Google has verified counts as verified here, which is what lets a parent who joined with Google make children's
logins.

## Not in this item

Changing which address an account uses, Google's one-tap button, emailing the owner when Google is connected, and signing
Google users out when their Google account is closed (their sessions end as anyone's do).

## Success signal

Of the Google sign-ins that reach us, the share that end signed in: `joined_google`, `signed_in_google` and
`google_connected` in `sign_in_event`, against `google_failed`.

# Keeping evidence, and keeping somebody out (GS44)

**Status:** for Nick's decision with its pull request. Like the admin area, the pages don't exist while `collect_data` is
off. The daily job still deletes a copy when its year ends.

## Keeping evidence

For child abuse, or when the police ask. Not for ordinary complaints. SI 2026/268 regulation 8 is the reason.

An administrator with `evidence.manage` presses **Keep the evidence** on a concern. It takes a separate copy at that
moment. It is a copy and not a block: an account in it is deleted as usual, by its owner or the job, and nothing shows
anybody that the copy exists.

**In the copy:** the concern and who was there. Then, for each person ticked (all of them unless unticked): account id,
nickname then and now, sign-in addresses or username, when they joined, and from the 14 days before the concern their
sign-in events, rooms and who else was in them, visits (game, day, time played) and emails sent (template and time).

**Never:** passwords, hashes, tokens, passkeys, Google subjects, or anything about anybody else beyond their account id
and the name they had in a shared room.

**How it is kept.** JSON, encrypted with the settings cipher and bound to its row. Outside it are only the concern's id,
who took it, when, when it ends, a reference number and what was done last. The log has who took, opened, numbered,
extended and ended it, never the copy or the number.

**What can be done with it**, all on `/admin/evidence`, each needing a passkey used in the last 12 hours:

- **Download** it as a file. Each download is recorded before the file is sent.
- Add an outside body's **reference number**: letters, digits and dashes, 40 at most.
- **Extend** it by a year, for a reason from a fixed list.
- **Delete it early.** It asks twice.

The daily job deletes it for good when it ends, whatever the settings say.

## Where this differs from the law's wording

- The law counts its year from the day a **report is sent**. Ours counts from the day the copy is taken. Extend it if the
  report goes later.
- The law's two weeks are before the content was **shared**. Ours are before the concern. Records already deleted by then
  can't be had: sign-ins, visits and emails last 90 days, rooms 30 days after they end.
- A report's reference number must be kept **five years**. Ours goes with the copy, so write it down privately too.
- We hold no IP address or location with these records, so there is none in the copy. Family links are not copied. A
  child's games are not kept against their account, so there are no visits for a child.

The lead agent or Nick should check these against the regulation's own text.

## Keeping somebody out

**Stop and keep out** stops an account and keeps an HMAC-SHA-256 of each sign-in address and of the Google subject, under
a key made from the encryption key for this alone. Nothing says whose: no account id, no nickname, and the day only. It
outlasts the account.

- **Lifting:** *Allow signing in* on the account while it exists, or the address form on the accounts page. The form says
  the same whether or not the address was kept out.
- **Checked at:** joining, joining or connecting with Google, adding a password, confirming, resetting a password, handing
  a child's login over and taking it over.
- **A stranger learns nothing.** Where an address is only typed, the page, status and time are as for any other, and the
  address is emailed that it can't be used here and how to disagree. Google proves the address, so the page says it.
- **A child** has no address. Stopping is how a child is kept out. Their parent's address is not banned with them.
- **Never** keep out a child who was groomed into sharing a picture. The page says so beside the button.
- **Another address gets round this.** Addresses are matched exactly as joining reads them: trimmed and in small letters.
  We don't try to see through aliases.
- **If the encryption key changes,** bans stop matching and copies can't be read.
- Nobody can list who is kept out. A yearly review needs Nick's own private record.

## Threats (STRIDE)

| Threat | Answer |
|---|---|
| **Spoofing:** somebody poses as an administrator | The permission, and a passkey used lately. Anybody else gets "not found" |
| **Tampering:** a copy is moved to another row or changed | It is encrypted to its row. A moved or changed one won't open |
| **Repudiation:** "I never opened it" | The log records who took, opened, numbered, extended and ended it. The site can't alter the log |
| **Information disclosure:** a database copy leaks | The copy and the hashes need the encryption key. Nothing personal is in a plain column, the log, the server's log, the audit page or the Insights API |
| **Information disclosure:** a stranger tests whether an address is banned | Same words, status and time. Only its owner gets the email |
| **Denial of service:** filling an address with "you can't use this" emails | The limits on emails to one address apply |
| **Elevation:** an administrator copies details for no good reason | A permission of its own, the warning on the page, and a record of every step. With one administrator, this is trust |

**What is left.** Anybody holding both the database and the key can read every copy, and can test a guessed address
against the hashes. A downloaded file is in the clear: keep it somewhere safe and delete it when done.

## Success signal

`kept_out_refused` in the Insights events shows somebody kept out being turned away (nothing says who). For evidence,
no number is wanted: each copy shows on `/admin/evidence` until its date, and is gone after it.

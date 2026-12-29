# GS3: password hashing on Vercel

**Password hashing: answered. The Neon half was dropped,** as Nick is unlikely to use it (D19). Measured 29 December 2026 on a preview deployment in
London (`lhr1`). The code has been thrown away.

## Password hashing

It works, with room to spare. Argon2id, 64 MiB and 3 passes, as `features.md` asks. One request per row except where shown,
all on one instance, so treat these as a guide rather than a benchmark.

| Hashes at once | Threads each | Slowest hash |
|---|---|---|
| 1 | 1 | 287–293 ms (three requests) |
| 1 | 2 | 158 ms |
| 4 | 1 | 975 ms |
| 4 | 2 | 1,283 ms |
| 8 | 1 | 1,246 ms |

The instance reports 2 processors and about 2.2 GB. After the runs with 4 hashes of 2 threads, and with 8 hashes, the
program held 524 MiB; it peaked at 588 MiB over the whole test.

**For GS6**

- **Use one thread, always.** `plinth` picks the number from the machine, so hashes made in different places differ. Two
  threads help a lone sign-in but slow four together.
- **Keep the limit of four at once.** The fifth person waits; nobody is refused.
- **Check rate limits before hashing.** Each attempt costs about 0.3 s of processor time, which Vercel charges for.

## Building

Vercel builds Go 1.26 (it chose 1.26.12 from `go.mod`) and downloads outside modules without any set-up. The build took 32
seconds.

## For whichever database host is chosen (GS38)

Not tested:

- how long the first request takes when the function has been asleep, and the database too if it can sleep
- whether connections survive an instance being paused and resumed; start with a pool of 1 or 2 per instance
- **settings:** re-read on the next request once a copy is over a minute old, with no background timer, as a function may be
  paused between requests
- **migrations:** a separate command with the owner's credentials, never the web server as it starts

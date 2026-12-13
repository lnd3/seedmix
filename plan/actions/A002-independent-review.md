---
id: A002
title: An independent review of seedmix before the first product ships with it
status: DONE
priority: HIGH
priority_drivers:
  - improves_active
design: D001
project: P001
created: 2026-12-03
updated: 2026-12-07
depends: [A001]
external_dependencies: []
enables: []
---

## Tasks

- [x] A review that isn't anchored on the author's reading: the code
      and D001, not a summary of them (2026-12-03, a separate agent, at
      7750d61; findings below)
- [ ] Questions to settle:
  - the minimums;
  - whether any path can still reach OS-only randomness;
  - side channels in the collectors;
  - that nothing raw outlives its use.
- [x] Findings 1-4 fixed (2026-12-04, at the user's request: "fix
      seedmix findings 1-4"); see "Fixes" below. 6 and part of 5 and 7
      came along, being a few lines each
- [x] A second independent review of the fixes (2026-12-07, a fresh
      agent, at 6e8e65b; below). It closes 1, 2, 4, 6 and 7, and 3 in
      substance; it found A-H
- [x] A and B fixed (2026-12-07, with `cmd/seedmix-sshkey`, which needed
      both)
- [ ] A person tries the collectors with a real mouse, a finger and a
      terminal (the thresholds come from simulations)
- [x] C-H fixed (2026-12-07, at the user's request: "fix the remaining
      review items C-H"); 8 with G; 5 as far as Go allows (said in D001)
- [x] A person makes a real key (`seedmix-sshkey`; typing by default, and once with `-mouse` to try the page) (2026-12-07)
- [x] The user tags v0.1.0 (2026-12-08)

## Findings (2026-12-03)

The construction is sound and matches D001's intent. But three ways
around the user's rules exist, and they combine:

1. **Important:** a zero or wiped device seed or pool sum is accepted.
   Wiping before use, or a zero seed from storage, gives OS-only keys.
   Fix: opaque pool sums, a validity flag on `DeviceSeed`, refuse
   all-zero input.
2. **Important:** any package in the process can replace the "OS"
   source by setting `crypto/rand.Reader`, and `crypto/rand.Read` then
   reads from it (confirmed in Go 1.26's source). The claim in
   `osrand.go` and CLAUDE.md was wrong. Fix: refuse unless `rand.Reader`
   is the default, or read `getrandom` directly; add a test.
3. **Important:** the minimums are cheap to meet with synthetic input:
   - a zigzag, alternating deltas, one 5000 px jump, a circle;
   - a held arrow key (escape sequences), "ababab".

   Events posted in one batch all get backend stamps microseconds
   apart, and a web page could post them cross-site if a product's
   endpoint accepts `text/plain`. Smooth, fast real strokes may also
   trip the repeat check. Fix:
   - cap each step's path;
   - require variety (distinct deltas, direction changes);
   - require 2 s on the backend's own clock across several posts;
   - treat escape sequences as one key, with a minimum of distinct
     keys;
   - document the endpoint rules (Origin, JSON only, a session token).
4. **Important:** `Pool` and `DeviceSeed` aren't safe for concurrent use
   (`-race` confirms it). Concurrent derivations could repeat a counter.
   Fix: mutexes.
5. **Minor:** remnants outlive `Sum`: the SHA-512 block buffer and the
   Pool's last-event fields. A cancelled `term.Collect` doesn't wipe.
   Go and JavaScript can't guarantee erasure; say so in D001.
6. **Minor:** `GOFLAGS=-tags=seedmix_brokenrand` would put a zero source
   into a production build. Fix: the broken source panics unless
   `testing.Testing()`.
7. **Minor:** `AddBrowserEvents`:
   - parses the whole body before checking the cap, and has no total
     cap;
   - silently does nothing on the wrong pool kind;
   - accepts short tuples.
8. **Minor:** D001's text doesn't pin the exact byte layout the code
   uses. The known-answer test checks the code, not D001. Headless
   servers need a stated path, since `Derive` refuses OS-only.
9. **Nits:**
   - `collector.js` has no cancel;
   - there's no `io.Reader` helper for SSKR callbacks;
   - P-256's retry label.

Checked and correct:
- every key constructor;
- the secp256k1 range;
- bech32, confirmed with real age;
- the ratchet's forward secrecy;
- no logging, storage or network in the collectors.

Reviewer's verdict: fix 1-4 before any product adopts the package; 5-8
can follow.

## Fixes (2026-12-04)

1. **Blank input.** The user's input is now an opaque `Input` that only
   `Pool.Sum` makes; `Input.Wipe` replaces wiping the bytes. A wiped or
   all-zero `Input`, a zero, wiped or all-zero `DeviceSeed`, and a stored
   all-zero seed are refused (`ErrNoInput`, `ErrNoSeed`). The
   construction and its labels are unchanged: the known-answer test
   still passes.
2. **Replaced reader.** `osRandom` takes `crypto/rand.Reader` once,
   refuses it unless its type is Go's own `crypto/internal/rand.reader`
   (only the standard library can make one), and reads from that value,
   so it can't be swapped between the check and the read
   (`ErrReplacedRandom`). Tested with three replacements; a refused call
   doesn't advance the seed.
3. **Synthetic input.**
   - Each event adds at most 150 px of path.
   - The two seconds are counted on the backend's clock as well; the
     collector now posts every 250 ms while the user moves.
   - The shape is judged in steps of at least 8 px: 32 different steps,
     at most 50 % repeating, and 4 switches of turning direction over
     48 px chords.
   - Escape sequences are one key; 10 different keys and 20 different
     pairs.
   - `CheckBrowserRequest`: POST, `application/json`, same origin; the
     product adds a session token.

   The first version of these checks (shape judged event by event)
   refused simulated hands at most speeds, which is what the reviewer
   suspected; judging 8 px steps fixed it. Simulated hands at 250-3750
   px/s all pass; lines, zigzags, circles, noisy circles, spirals,
   jumps, held keys and short cycles don't. A figure eight and any noisy
   random-walk script still pass: said plainly in D001.
4. **Concurrency.** Mutexes in `Pool`, `Input` and `DeviceSeed`; `Derive`
   holds the seed for the whole derivation. `go test -race` with 16
   concurrent derivations: counters 1-16, all keys distinct.

Also: the broken source panics outside a test binary (6, checked with a
real build); `Pool.Discard` and `term.Collect` clear the Pool on cancel
(part of 5); `AddBrowserEvents` checks the size before parsing, refuses
short tuples and the wrong pool kind, and `MaxPoolEvents` caps a Pool
(7); the collector can be cancelled with an `AbortSignal` (9).

## Second review (2026-12-07, at 6e8e65b)

Closed: 1, 2 (it tried linkname pulls of the internal test readers and
`sysrand.Read`; the linker refused them all), 4 (8 goroutines across
every call under `-race`, no deadlock path), 6, 7. 3 in substance. 5
partly; 8 open.

- **A. Important, fixed:** people drawing loops were refused for ever.
  A loop never switches between turning left and right, so 158 of 180
  simulated loop-drawers failed. Bends (a switch, or a 12° change in
  turning) were tried and still refused steady round loops. The shape
  check went: by the user's threat model scripts are out of scope, and
  a hand's loops can't be told from a script's circle.
  `TestLoopsAndScribblesAreAccepted` keeps the reviewer's hands.
- **B. Important, fixed:** `CheckBrowserRequest` passed DNS rebinding
  (a site's own name pointing at 127.0.0.1). It now checks the Host
  (this machine unless the product names others) and takes the token
  as a parameter; `NewBrowserToken`, `TokenHeader`.
- **C. Minor, open:** `UnmarshalBinary` accepts any non-zero 64 bytes,
  so a product could store a seed it made from OS randomness and get
  OS-only keys for ever. Say it's forbidden, and give headless setups a
  stated path (ties to finding 8).
- **D. Minor, open:** cancelling `collect` doesn't stop queued sends,
  and a rejected send doesn't wipe its batch.
- **E. Minor, open:** slow, smooth movers wait long (the 2000 px path;
  about 55 s at 30 px/s). The backend's 2 s span has about 0.35 s to
  spare after batching.
- **F. Nit, open:** an unterminated ESC [ hashes without end and
  without counting; a paste counts as typing; å is two keys.
- **G. Nit, open:** D001's mixer text doesn't match the byte layout
  (finding 8); the known-answer test doesn't cover NewDeviceSeed, the
  no-input branch or Refresh; `Sum` hashes the key count, which changed
  meaning without a label bump (harmless: pools are never reproduced).
- **H. Nit, open:** a copied `Input` (`cp := *in`) outlives `Wipe`.

## C-H fixed (2026-12-07)

- **C:** `UnmarshalBinary`'s doc, D001 and CLAUDE.md make it a rule: a
  device seed only comes from `NewDeviceSeed`. The headless path is
  `cmd/seedmix-seed`, which pipes a seed made from the user's movement
  straight to the server. The local-page collection is now `page.Collect`,
  shared by both tools.
- **D:** a cancelled `collect` sends nothing more; every batch is wiped
  whether it was sent, refused, cancelled or queued behind a failure
  (checked in node).
- **E:** the collector waits for 3 s (was 2.5), so the backend's 2 s has
  about a second to spare; the cost for slow movers is said in D001.
- **F:** a key is at most 16 bytes, so an unterminated ESC [ ends; a
  UTF-8 character is one key; a key within 1 ms of the previous one (a
  paste) is hashed but not counted. `term.Collect` drops what was typed
  after the bar filled (an end-to-end run had sent it into ssh-keygen's
  passphrase prompt).
- **G and finding 8:** D001's mixer block now gives the exact bytes. New
  known-answer tests cover NewDeviceSeed, Derive without input, its
  ratchet, and Refresh. The Pool's hash is said not to be a stable format.
- **H:** an Input's bytes sit behind a pointer, so a copy is wiped with
  it.

2026-12-07 - The user asked to "check ssh-keygen by actually creating the
ed25519 key, from the entropy ourselves, then comparing". ssh-keygen
can't take outside entropy, so `TestSameEntropySameKeyAsSSHKeygen` runs
it both ways: 20 keys made by ssh-keygen, rebuilt from their seeds by
seedmix-sshkey's code, match byte for byte (key, .pub, file); ssh-keygen's
rewrite of our files matches ours. The only difference it found was the
base64 line length (64 vs ssh-keygen's 70); now 70.

2026-12-07 - seedmix-sshkey no longer runs ssh-keygen (the user: "take
the passphrase step off ssh-keygen too. Ideally we wouldn't need
ssh-keygen at all"). The salt and check value now come from seedmix too;
the tool asks for the passphrase and encrypts with our own bcrypt_pbkdf
(`internal/bcryptpbkdf`, stdlib only, pi computed) and AES-256-CTR. Tests
keep ssh-keygen as the judge: our files are byte-identical to its files
for the same seed, salt and check value, with and without a passphrase.
Not yet reviewed independently: the new KDF code wants a look before
v0.1.0.

2026-12-07 - Third review (internal/bcryptpbkdf and seedmix-sshkey at
c2e52bd): nothing important. Verified bcrypt_pbkdf against OpenBSD line by
line and differentially against x/crypto (keyLen 1..1024, 60 s fuzz); all
1042 pi words against mpmath at +4096 bits; reader fuzzed 1.3M times, no
panic; byte-identical with ssh-keygen for odd comments, non-ASCII
passphrases and 1000 rounds. Fixed:
- 1: the self-check now requires the expected cipher, salt and rounds, and
  a bcrypt_pbkdf known answer runs before encrypting;
- 2: the reader refuses trailing bytes and a mismatched outer public key,
  as OpenSSH does;
- 3: Ctrl-C works again after collection (passphrase prompt, KDF);
- 4: an empty comment gives ssh-keygen's .pub and "no comment"
  fingerprint (tested against ssh-keygen);
- 5: passphrase rule is seedmix's own (at least 5 characters, counted as
  characters), NUL refused;
- 6: salt capped at 1 MiB as OpenBSD; 7: `~user/` paths refused;
- 8: a failed sync removes the partial file.
Left: 9 (bytes.Buffer growth copies), out of scope under the threat model.

2026-12-07 - The user made real keys with seedmix-sshkey ("all keys
done"): bh2, bh3, github and rbserver1, all written aes256-ctr/bcrypt.
Only the v0.1.0 tag (the user's) remains.

2026-12-08 - The user tagged v0.1.0. Done.

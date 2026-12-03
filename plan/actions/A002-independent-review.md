---
id: A002
title: An independent review of seedmix before the first product ships with it
status: IN_PROGRESS
priority: HIGH
priority_drivers:
  - improves_active
design: D001
project: P001
created: 2026-12-03
updated: 2026-12-03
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
- [ ] Findings fixed or answered; then the user tags v0.1.0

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

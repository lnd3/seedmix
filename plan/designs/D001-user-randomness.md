---
id: D001
title: User randomness - every key mixes OS randomness with the user's own movement; a device seed for ephemeral keys, a fresh ask for long-lived ones
status: IN_PROGRESS
project: P001
created: 2026-12-03
updated: 2026-12-03
doc_link: ""
---

Seeded 2026-12-03 from superplan's D019 (project P025). The user chose
the home and the name the same day: "seedmix is fine, see ../seedmix".
The text below is D019's as it was then. Superplan keeps the reasons
and the threat model ([[P001]] links back); this copy is what the code
implements.


## Why

The user, 2026-12-03:
- "We specifically want to avoid actors that would like to introduce
  entropy manipulation, in order to destroy decryption at a later time."
- "Since we can ever know if randomness is true, we should always ask
  for user randomness, specifically random mouse movement."
- The scope below was confirmed the same day: "yes, confirmed."

A crippled random source (Debian OpenSSL 2008, Randstorm, Trust Wallet,
Milk Sad) produces keys that look perfect. No test on the output finds
it, and hybrid cryptography doesn't help, because both halves draw from
the same source. The user's own input is the one source no outside
party controls. See superplan P025's entropy section for the rest of the
rules this sits in.

## The rules

1. **Mixed in, never instead.** Key material is a hash over the OS bytes
   (`crypto/rand`) and the user's input. Either source alone is never
   used.
   - A crippled OS source is rescued by the user's input.
   - A poor or observed input is rescued by the OS.
2. **No entropy estimates.** Collection stops at fixed minimums (below),
   not when a guess at "bits collected" says enough. All raw events are
   hashed.
3. **Never stored raw, never logged.** Events are hashed as they
   arrive, and the buffers are wiped.
4. **Every key is built from mixed bytes.** Go 1.26+ ignores a random
   reader passed to `GenerateKey`, so keys are constructed from seeds:

   | Key | Constructor |
   |---|---|
   | Ed25519 | `ed25519.NewKeyFromSeed(32)` |
   | X25519 | `ecdh.X25519().NewPrivateKey(32)` |
   | P-256 | `ecdsa.ParseRawPrivateKey(elliptic.P256(), 32)`, retried on the rare out-of-range value |
   | ML-KEM-768 | `mlkem.NewDecapsulationKey768(64)` |
   | ML-DSA-65 | `mldsa.NewPrivateKey(mldsa.MLDSA65(), 32)` |
   | secp256k1 (persona) | 40 bytes reduced mod n−1, plus 1 (as go-nostr does), then `btcec.PrivKeyFromBytes` |
   | age X25519 / hybrid identities | bech32-encode the 32-byte secret with age's prefix, then `age.ParseX25519Identity` / `age.ParseHybridIdentity` (age has no public from-bytes constructor) |
   | SSKR share randomness | the callback reads from the mixer, not `crypto/rand` directly |
   | Symmetric keys, secrets, salts | straight from the mixer |

5. **What can't be covered, said plainly:**
   - ephemeral keys made inside Go's `crypto/tls` and pion's DTLS;
   - ML-KEM's internal encapsulation randomness.

   These use OS randomness only. They're short-lived, and in TLS the key
   exchange is already hybrid. Where we design the protocol ourselves
   (cinder's friend secret), the result is also bound to device-seeded
   keys (rule 4 in P025).
   - **Erasure.** Go and JavaScript can't promise that no copy of a
     secret survives in memory (the garbage collector, the SHA-512
     block buffer, JSON parsing). seedmix clears what it holds; it can't
     clear what the runtime copied.
   - **A script on the user's own machine.** The collector checks catch
     accidents (no movement, lines, zigzags, one long jump, a held key,
     "ababab", events replayed in one batch). Any script that draws
     curves passes, and that's out of scope by design. Circles pass
     too: a hand's steady loops can't be told from them, and a person
     must never be refused. The user,
     2026-12-07: "if a script can fake input, its equally true, it can
     just replace the final seed anyway and control the entropy 100%.
     Assuming we are not completely owned/hacked, this will work." The
     threat seedmix answers is a crippled or manipulated random source,
     not a compromised machine.
6. **The OS source is Go's own, or nothing** (review finding 2,
   2026-12-04). Any package in a program can replace
   `crypto/rand.Reader`, and `crypto/rand.Read` then reads from the
   replacement. seedmix takes the Reader once, refuses it unless it is
   Go's default (`crypto/internal/rand.reader`, a type only the standard
   library can make), and reads from that same value.
7. **Blank input is refused** (review finding 1). The user's input is an
   opaque `Input`, made only by a finished Pool. A wiped or blank Input,
   a wiped `DeviceSeed`, or a stored seed of all zeros fails, so nothing
   falls back to OS randomness alone.

## The mixer

Versioned by its labels. The exact bytes (pinned on 2026-12-07 after the
second review; the known-answer tests in `broken_test.go` recompute each
line by hand):

```
os          = 64 bytes from Go's own crypto/rand.Reader (rule 6)
pool        = a finished Pool's SHA-512 (64 bytes)
seed        = the device seed (64 bytes)
u16, u64    = big-endian integers; || joins bytes

NewDeviceSeed(pool):
  seed      = HKDF-SHA-512(ikm  = os || pool,
                           salt = "seedmix-v1 device seed", info = "", 64)
  counter   = 0

Derive(purpose, n, pool?, seed?):          at least one of pool, seed
  ikm       = os
              || (0x01 || pool   if given, else 0x00 || 64 zero bytes)
              || (0x01 || seed   if given, else 0x00 || 64 zero bytes)
  info      = "seedmix-v1 key" || 0x00
              || u16(len(purpose)) || purpose
              || u64(counter)                 // 0 without a seed
              || u64(time_ns)                 // the wall clock
  key       = HKDF-SHA-512(ikm, salt = "seedmix-v1", info, n)
  then, with a seed: the ratchet below, with pool if given

Ratchet (after every Derive with a seed; Refresh(pool) is the same with pool):
  seed      = HKDF-SHA-512(ikm  = seed || fresh os || pool-if-given,
                           salt = "seedmix-v1 ratchet", info = "", 64)
  counter   = counter + 1
```

The Pool's own hash ("seedmix-v1 events", the kind, then each event's
values as u64s) isn't a stable format: no pool is ever reproduced, so it
may change without a label bump. Everything above may not.

- `purpose` names the key: `"persona/identity"`, `"notevault/device"`,
  `"hearth/root"`, …
- `counter` is a per-device counter persisted with the device seed, and
  `time_ns` is the wall clock. Even with a completely broken OS source
  and a stolen device seed, no two derivations repeat.
- The device seed is made by its own HKDF (above), not by Derive.

## The device seed (ephemeral and automatic keys)

- **Created once per device, at first setup,** from the user's movement
  (minimums below) through the mixer. It's 64 bytes.
- **Stored like that product's other secrets,** encrypted:
  - notevault's keystore;
  - persona's key file;
  - cinder's device store;
  - the agent's config directory.
- **Every key the product makes afterwards without asking,** ephemeral
  or rotated, goes through the mixer with it. Examples: ACME certificate
  keys, per-transfer keys, friend-code ephemerals.
- **Refreshed whenever the user is asked again** (rule below): the new
  pool is mixed into it.
- **Ratcheted after every use:** `device_seed = HKDF(device_seed,
  "seedmix-v1 ratchet")`. A seed stolen later then can't recompute past
  keys.
- **If an attacker has the seed and controls the OS source,** keys are
  predictable. That's a stolen device, which no randomness fixes.

## Long-lived keys ask again at creation

The user is asked for fresh movement whenever one of these is created:
- hearth's paper root (both seeds, D007) and the minisign key;
- persona identities, including the utility identities to come;
- notevault vault keys, device keys and node keys created by hand;
- cinder device identities;
- `ephemnet-agent`'s ACME account key.

The new pool also refreshes the device seed.

## Collectors

The command-line tools (`seedmix sshkey`, `seedmix seed`; also
`seedmix-sshkey`, `seedmix-seed` under their own names) ask for typing
by default and offer the mouse page with `-mouse` (the user, 2026-12-07:
"Keys should be the default"): typing works over SSH and without a
browser, and a terminal's nanosecond timing is a richer source than a
browser's coarse clock. Products with their own web UI use the browser
collector.

All three hand raw events to the mixer. None of them decides anything.

| Where | Input | Minimum |
|---|---|---|
| Browser (the products' local web UIs, bridge on the phone) | `pointermove` and `touchmove`: x, y, and `performance.now()` | 256 events over at least 2 s, on the events' clock **and** the backend's; 2000 px of path, each event adding at most 150 px; then the shape, in steps of at least 8 px: at least 32 different steps, no more than 50 % repeating the previous one, with no check on the curve's shape (loops and circles are what many people draw) |
| Terminal (`hearth`, `persona`, `notevault` CLIs, `ephemnet-agent` setup) | raw-mode keystrokes: the byte plus the `time.Now()` nanoseconds of each | 64 keystrokes over at least 3 s; an arrow or function key (ESC [ …) is one keystroke; at least 10 different keys and 20 different pairs, and no more than 25 % repeating the previous key |
| Phone | the browser collector, with touch | as for the browser |

- **The browser's clock is coarse** (5-100 µs, because of Spectre
  mitigations), so the browser leans on positions and path. The local
  backend stamps each event on arrival with its own nanosecond clock as
  well.
- **The collector posts while the user moves,** every 250 ms. The two
  seconds are measured on the backend's clock too, so one post of
  everything doesn't count.
- **The shape is judged in steps of 8 px, not event by event.** A mouse
  reports every few milliseconds, so a slow hand makes 1-2 px steps that
  repeat and look alike. Simulated hands pass: wandering at 250-3750
  px/s within 20 s, and loops and side-to-side scribbles at 125 and
  1000 Hz within 30 s (`TestHandLikeMovementIsAccepted`,
  `TestLoopsAndScribblesAreAccepted`). Lines, zigzags, back-and-forth
  and jumps are refused (`TestPointerRefusesSyntheticInput`). A first
  version also wanted the path to switch between turning left and
  right; the second review showed it refused nearly everyone who draws
  loops, so it went (2026-12-07). Real mice and fingers still to try
  (`cmd/seedmix-sshkey` is the first real use).
- **Slow movers wait** (second review, E). The 2000 px path is what
  sets the pace: a few seconds of ordinary movement, but about a minute
  at 30 px/s. The page keeps its progress bar moving and says "keep
  moving". The collector itself waits for 3 s of movement, leaving the
  backend's 2 s a margin after batching.
- **Terminal keys** (second review, F): an escape sequence or a UTF-8
  character is one key, capped at 16 bytes; a key that starts within
  1 ms of the previous one (a paste) is hashed but not counted. After the
  bar fills, the user presses Enter, and what they typed meanwhile is
  dropped, so it can't reach the next prompt.
- **The page shows** a progress bar and "Move your mouse (or finger)
  randomly over this box". It never shows the pool.
- **Events travel only to the local backend** on the same origin, as a
  JSON array of integers. Nothing leaves the machine.
- **The endpoint takes only what the page sent** (review finding 3):
  `CheckBrowserRequest(r, token, hosts...)` wants:
  - a POST of `application/json` (another site's page can't send that
    without the browser asking first), from the same origin;
  - a Host of this machine (`localhost`, `127.0.0.1`, `::1`) or one the
    product names, so a site that points its own name at 127.0.0.1 (DNS
    rebinding) can't read the page and post events it knows;
  - the session token (`NewBrowserToken`) in `X-Seedmix-Token`.

## Headless machines

hearth-serve, ephemnetd and cinder's relay have no user to ask.
- **Their long-lived keys** are created on the user's machine, with
  movement, and installed on the server.
- **Their automatic keys** (TLS, ACME renewals) run on the server's OS
  randomness, mixed with a device seed made on the user's machine and
  installed once:

  ```
  seedmix seed | ssh SERVER 'umask 077; cat > /path/the/product/reads'
  ```

  `seedmix seed` (or `seedmix-seed`) collects typing (or movement with `-mouse`) and
  writes the seed to standard output, so it never touches the user's
  disk. The product loads it with `UnmarshalBinary` and stores it again,
  encrypted, after every derivation.
- **A seed may only come from `NewDeviceSeed`** (second review, C). A
  product that makes the 64 bytes another way (from `crypto/rand`, say)
  gets OS-only keys, and nothing can tell once the bytes look random. So
  it's a rule for every product, checked in review.
- Where no seed is installed, the server says in its log that it runs on
  OS randomness alone.

## Where the code lives

This repo, `github.com/lnd3/seedmix` (the user, 2026-12-03):
- one Go package, standard library only;
- `term/` for the terminal collector, which adds `golang.org/x/term`,
  already used by hearth, persona and notevault;
- `collector.js`, embedded as `seedmix.CollectorJS`.

Reviewed once and imported by every product. No product owns
another's key path.

## Tests every implementation keeps

- **Known-answer tests** for the mixer: fixed OS bytes, events, seed,
  counter and time, giving fixed outputs.
- **A broken OS source still gives different keys:** with `crypto/rand`
  replaced by zeros (in a test build only), two derivations differ, and
  differ from a run with other events.
- **Collectors refuse too few events,** scripted shapes and patterns,
  and accept simulated hands at every speed.
- **Refusals:** a wiped or blank Input or seed, and a replaced
  `crypto/rand.Reader`.
- **Concurrent use** under the race detector.
- **The device seed ratchets:** after use, the old seed can't be found in
  the store.

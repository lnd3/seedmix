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

## The mixer

One function, versioned by its labels:

```
pool    = SHA-512("seedmix-v1 events" || event_1 || event_2 || ...)   // the user's input, hashed as it arrives
os      = 64 bytes from crypto/rand
key     = HKDF-SHA-512(ikm = os || pool || device_seed,
                       salt = "seedmix-v1",
                       info = purpose || counter || time_ns,
                       length = what the constructor needs)
```

- `purpose` names the key: `"persona/identity"`, `"notevault/device"`,
  `"hearth/root"`, …
- `counter` is a per-device counter persisted with the device seed, and
  `time_ns` is the wall clock. Even with a completely broken OS source
  and a stolen device seed, no two derivations repeat.
- `device_seed` is empty when creating the device seed itself.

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

All three hand raw events to the mixer. None of them decides anything.

| Where | Input | Minimum |
|---|---|---|
| Browser (the products' local web UIs, bridge on the phone) | `pointermove` and `touchmove`: x, y, and `performance.now()` | 256 events over at least 2 s and 2000 px of path, with no more than 25 % identical consecutive deltas (rejects scripted lines) |
| Terminal (`hearth`, `persona`, `notevault` CLIs, `ephemnet-agent` setup) | raw-mode keystrokes: the byte plus the `time.Now()` nanoseconds of each | 64 keystrokes over at least 3 s |
| Phone | the browser collector, with touch | as for the browser |

- **The browser's clock is coarse** (5-100 µs, because of Spectre
  mitigations), so the browser leans on positions and path. The local
  backend stamps each batch on arrival with its own nanosecond clock as
  well.
- **The page shows** a progress bar and "Move your mouse (or finger)
  randomly over this box". It never shows the pool.
- **Events travel only to the local backend** on the same origin, as a
  JSON array of integers. Nothing leaves the machine.

## Headless machines

hearth-serve, ephemnetd and cinder's relay have no user to ask.
- **Their long-lived keys** are created on the user's machine, with
  movement, and installed on the server.
- **Their automatic keys** (TLS, ACME renewals) run on the server's OS
  randomness, mixed with a device seed made on the user's machine and
  installed once. Where no seed is installed, the server says in its
  log that it runs on OS randomness alone.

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
- **Collectors refuse too few events,** and a straight scripted line.
- **The device seed ratchets:** after use, the old seed can't be found in
  the store.

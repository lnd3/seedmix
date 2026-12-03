---
id: A001
title: The package - Pool, Derive, DeviceSeed, seed-based key constructors, browser and terminal collectors
status: DONE
priority: HIGH
priority_drivers:
  - improves_active
design: D001
project: P001
created: 2026-12-03
updated: 2026-12-03
depends: []
external_dependencies: []
enables: [A002]
---

## Tasks

- [x] `Pool` (`seedmix.go`):
  - a running SHA-512 over raw events, never kept raw;
  - pointer and keystroke pools;
  - fixed minimums, with the repeat check applied only once they're met;
  - `Progress`, `Ready`, `Sum`.
- [x] `Derive` and `DeviceSeed` (`derive.go`):
  - HKDF-SHA-512 over OS bytes, pool, seed, a counter and the clock;
  - the seed ratchets and counts on every use;
  - it refuses to run without either the user's input or a device seed;
  - `MarshalBinary` / `UnmarshalBinary` for the product's encrypted store.
- [x] Key constructors (`keys.go`, `keys_mldsa.go`):
  - Ed25519, X25519, P-256 (redraw if out of range), ML-KEM-768;
  - ML-DSA-65 on Go 1.27;
  - a secp256k1 scalar;
  - age X25519 and hybrid identity strings, through a BIP 173 bech32
    encoder.
- [x] The OS source can't be swapped at run time: only the
      `seedmix_brokenrand` build tag (tests) replaces it.
- [x] `collector.js` (embedded as `CollectorJS`) and
      `Pool.AddBrowserEvents`, with a cap per post.
- [x] `term.Collect`: raw-mode typing with a progress bar; Ctrl-C
      cancels.
- [x] Tests:
  - minimums, scripted lines and held keys refused;
  - browser events;
  - no OS-only derivation;
  - seed ratchet and round trip;
  - every key type works;
  - BIP 173 vectors.
- [x] With `-tags seedmix_brokenrand` (a zero OS source):
  - the user's movement alone decides the key;
  - the counter keeps a frozen clock from repeating;
  - a known-answer test recomputes D001's construction by hand.
- [x] `agetest/` (a separate module, so seedmix needn't depend on age):
      real age parses both identity types and decrypts with them.
- [x] `collector.js` driven with simulated pointer events in node:
      resolves at the minimums, removes its listener, wipes.

## Not checked

- `term.Collect` in a real terminal by a person.
- `collector.js` in real browsers and on a phone.

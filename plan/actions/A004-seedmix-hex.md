---
id: A004
title: seedmix hex - random hex strings of a chosen length, from the user's typing mixed with the OS's randomness
status: IN_PROGRESS
priority: MEDIUM
priority_drivers:
  - improves_active
design: D001
project: P001
created: 2026-12-12
updated: 2026-12-12
depends: [A003]
external_dependencies: []
enables: []
---

## Context

The user (2026-12-12): "Can we use seedmix to generate random hexstrings
of various lengths?", then "build seedmix hex as A004". The library
could already (Derive, then hex); the command line couldn't.

Decisions:
- The length is in bytes, as `openssl rand -hex`: no odd lengths.
- The user is asked every time: these are passwords and tokens, which
  live long, and D001 says long-lived secrets come from a fresh ask, not
  a stored device seed. `-n COUNT` (up to 1000) makes one ask serve a
  batch; each string is its own Derive with fresh OS randomness.
- Purpose label `seedmix/hex`. A new purpose, not a construction
  change: no product's keys change, the `seedmix-v1` labels stay.
- Output on standard output, one string per line; prompts on standard
  error. Hex is text, so a terminal is fine (unlike `seedmix seed`).

## Tasks

- [x] `internal/cli/hexcmd`: `seedmix hex [-n COUNT] [-mouse] BYTES`,
      BYTES from 1 to MaxDerive (16320)
- [x] Tests: lengths, lowercase hex, distinct strings, the same input
      twice gives different strings, a wiped input is refused, argument
      limits
- [x] `seedmix help` lists it; README section
- [ ] A person runs `seedmix hex 32` in a real terminal
- [x] v0.3.0 tagged and pushed (2026-12-12, at 8f531ff; a release
      build from it prints `seedmix v0.3.0` and lists hex)
- [x] `./release.sh publish seedmix v0.3.0` in hearth-cinderapps (the
      user, 2026-12-12); `hearth verify-build` reproduced all 9 archives

## Log

2026-12-12 - Created and built at the user's request.

2026-12-12 - v0.3.0 tagged and pushed (the user: "push and tag v0.3.0").

2026-12-12 - v0.3.0 published by the user and reproduced by verify-build.
The catalog summary didn't mention hex; build/build.sh says so from the
next release.

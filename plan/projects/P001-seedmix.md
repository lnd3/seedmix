---
id: P001
title: seedmix - one reviewed package that mixes the user's own randomness into every key the group's products make
status: IN_PROGRESS
priority: HIGH
priority_drivers:
  - improves_active
  - enables_multiple
created: 2026-12-03
updated: 2026-12-03
depends: []
external_dependencies:
  - the user pushes and tags v0.1.0, so the products can import it
enables: []
description: The mixer, the device seed, the browser and terminal collectors and seed-based key constructors from superplan D019, used by persona, notevault, cinder, hearth and EphemNet
---

## Goal

The user, 2026-12-03, on entropy manipulation: "We specifically want to
avoid actors that would like to introduce entropy manipulation, in order
to destroy decryption at a later time." And: "we should always ask for
user randomness, specifically random mouse movement."

Seeded from superplan P025/D019; the design here is [[D001]]. Superplan
sent steering to the five products the same day, telling them to wait
for this package rather than write their own.

## Tasks

- [x] [[A001]] The package: Pool, Derive, DeviceSeed, key constructors,
      the collectors, tests (2026-12-03)
- [ ] The user reviews it, pushes, tags v0.1.0
- [ ] [[A002]] An independent review of the code (the design asks for
      "reviewed once"), before the first product ships with it
- [x] [[A003]] seedmix as a hearth app: one `seedmix` command,
      `build/build.sh`, published by hearth-cinderapps (v0.2.1, 2026-12-11)
- [ ] [[A004]] `seedmix hex`: random hex strings of a chosen length
- [ ] The products adopt it (their own work, through superplan's
      steering): persona, notevault, cinder, hearth, EphemNet

## Log

2026-12-03 - Created at the user's request ("seedmix is fine, see
../seedmix"); A001 built from superplan's session.

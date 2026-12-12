# seedmix Plan Index

*Last updated: 2026-12-12 17:20:24 UTC*

Status: `IDEA` · `PLANNING` · `IN_PROGRESS` · `BLOCKED` · `DONE` · `DEFERRED` · `CANCELLED`

---

## Projects

| ID | Title | Status | Priority | Key Open Work |
| --- | --- | --- | --- | --- |
| [P001](projects/P001-seedmix.md) | seedmix - one reviewed package that mixes the user's own randomness into every key the group's products make | IN_PROGRESS | HIGH | TBD |

---

## Designs

| ID | Title | Status | Project | Doc |
| --- | --- | --- | --- | --- |
| [D001](designs/D001-user-randomness.md) | User randomness - every key mixes OS randomness with the user's own movement; a device seed for ephemeral keys, a fresh ask for long-lived ones | IN_PROGRESS | P001 | (link if applicable) |

---

## Actions

| ID | Title | Status | Design | Open Tasks |
| --- | --- | --- | --- | --- |
| [A001](actions/A001-the-package.md) | The package - Pool, Derive, DeviceSeed, seed-based key constructors, browser and terminal collectors | DONE | D001 | TBD |
| [A002](actions/A002-independent-review.md) | An independent review of seedmix before the first product ships with it | DONE | D001 | TBD |
| [A003](actions/A003-hearth-app.md) | seedmix as a hearth app - one `seedmix` command, a reproducible build, published by hearth-cinderapps | DONE | D001 | TBD |
| [A004](actions/A004-seedmix-hex.md) | seedmix hex - random hex strings of a chosen length, from the user's typing mixed with the OS's randomness | IN_PROGRESS | D001 | TBD |
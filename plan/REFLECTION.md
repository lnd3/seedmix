# Reflection

Append-only log of learnings, gotchas, and patterns discovered during development.
Not session notes — these are stable insights worth carrying forward indefinitely.

Format: `YYYY-MM-DD | CATEGORY | insight`
Categories: GOTCHA · PATTERN · LEARNING · WARNING · DECISION · CONSTRAINT · FINDING

*If an entry needs more than one line, put the summary here and the detail in
`REFLECTION_extension.md` with a matching anchor. This file stays one-liners only.*

---

2026-12-11 | CONSTRAINT | hearth links one command per product (release.json has a single `bin`): several tools ship as one program with subcommands
2026-12-11 | GOTCHA | A flag default computed at start-up (user@host) is printed by -h; compute it after parsing when the flag wasn't given (flag.Visit)
2026-12-11 | GOTCHA | persona says "no keystore yet" when only the main key is missing; build keys live under keys/<label>/ and need --as
2026-12-12 | GOTCHA | A Pool needs real elapsed time on its own clock (MinPointerSpan, 2 s); tests outside the package must sleep, so run them in parallel
2026-12-12 | PATTERN | A new command is a new Derive purpose (seedmix/hex), not a construction change: no product's keys move

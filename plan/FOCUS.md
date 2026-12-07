# Focus

*Rewritten each session. Not append-only — reflects current state only.*
*Overflow background and context → `FOCUS_context.md`. Scratch → `FOCUS_tmp.md`.*

---

## Active

[[A001]] is built and tested (2026-12-03): the mixer, the device seed,
the key constructors and both collectors. [[A002]]'s findings 1-4 are
fixed (2026-12-04); a second review closed them (2026-12-07) and found
A-H; A and B fixed. `cmd/seedmix-sshkey` makes SSH keys (2026-12-07).

---

## Blocked

No product should import it until the fixes are reviewed again and v0.1.0 is tagged.

---

## Next

1. An independent look at `internal/bcryptpbkdf` (new, 2026-12-07) and a
   real key by a person (`seedmix-sshkey`, typing; once with `-mouse`),
   then the user tags
   v0.1.0. [[A002]]'s findings are all fixed (2026-12-07)
2. A person tries `term.Collect` and `collector.js` (a real terminal, a
   browser, a phone)

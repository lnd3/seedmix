# seedmix

One small package that mixes the user's own randomness (mouse, touch,
keystroke timings) with the OS's into every key the group's products
make. Planned with lplan (`deps/lplan`, a git submodule). Seeded
2026-12-03 from superplan's P025/D019, which became P001/D001 here.

## Validate before committing

```bash
./deps/lplan/bin/plan validate ./plan
./deps/lplan/bin/plan generate-index ./plan
go test -race ./... && go test -tags seedmix_brokenrand . && (cd agetest && go test ./...)
```

`plan/INDEX.md` is generated; don't hand-edit it.

## Core discipline

The user's rules (superplan P025):
- **Never OS randomness alone, never user input alone.** `Derive` must
  keep refusing to run without a pool or a device seed.
- **Only Go's own OS source.** Any package can replace
  `crypto/rand.Reader`; `osRandom` refuses anything but Go's default and
  reads from the value it checked. Only the `seedmix_brokenrand` build
  tag replaces it, and that panics outside a test binary.
- **Never fall back to OS-only.** A wiped or blank `Input` or
  `DeviceSeed` is refused, never treated as "no input".
- **The collector checks mustn't refuse a person.** When changing a
  minimum, keep `TestHandLikeMovementIsAccepted` passing, not just the
  refusal tests.
- **Standard library only in the core.** No third-party crypto, ever.
  `internal/bcryptpbkdf` (Blowfish and bcrypt_pbkdf, for SSH key files)
  is our own code on the standard library; it keeps passing OpenBSD's and
  Eric Young's vectors, and its pi tables are computed, never pasted.
  `term/` may use `golang.org/x/term`; age is only in the separate
  `agetest` module.
- **No parameters, entropy or attributes from outside parties.** The
  only inputs are the OS, the user and the device seed.
- **Raw events are never kept or logged.** Hash them as they arrive,
  and wipe what was used.
- **Changing the construction changes every product's keys.** The
  construction is D001's "The mixer" block: NewDeviceSeed, Derive and
  the ratchet. Bump the `seedmix-v1` labels, keep the known-answer tests
  in step with D001, and say so in the plan. The Pool's internal hash
  isn't part of it (pools are never reproduced).
- **A device seed only comes from `NewDeviceSeed`,** in a product or via
  `cmd/seedmix-seed` for a server. Never 64 bytes from anywhere else.

## Releases

Before tagging a release, add its section to `RELEASES.md` and read it
for anything that mustn't be published (README, "Releases").

## Parked (plan/FOCUS.md)

`plan/FOCUS.md` is rewritten each session, but its `## Parked` section
is carried over as it stands. On "park it", add the thread there (next
step, open question, blocker); remove an entry only when it is picked
up or the user drops it. bridge's Parked list reads this section.

## Plan upkeep, during the work

Update `plan/` as things happen, not at the end of the session: a Log
line in the action right after a decision, a finished task, a blocker,
or a turn into unplanned work. When something finishes, check one level
up (action, design, project) for what that changes. A line written at
the time says what happened and why; one written later says what is
remembered. The full rule: lplan's `WORKFLOW.md`, "Bubbling Up"
(`~/repos/superplan/deps/lplan/WORKFLOW.md`).

## Steering, at session start

superplan steers this repo with plain files. At the start of a session,
list `~/repos/superplan/steering/outbox/<repo>-*.md` (this repo's name,
any case) and read those with `status: PENDING`. Bring them to the
user: they are planning input, so start no work from them until the
user says so. Answer through superplan's inbox, naming the note's full
file name, so the reply is found under it. superplan never edits a
published note; a correction comes as a new note with `supersedes:`.

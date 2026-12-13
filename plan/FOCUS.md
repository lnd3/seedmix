# Focus

*Rewritten each session. Not append-only — reflects current state only.*
*Overflow background and context → `FOCUS_context.md`. Scratch → `FOCUS_tmp.md`.*

---

## Active

seedmix is a hearth app: `hearth install seedmix` gives one command,
`seedmix` with `sshkey`, `seed` and `hex`. v0.3.0 is the latest,
published and reproduced by `hearth verify-build` (2026-12-12).

- [[A004]] `seedmix hex BYTES`: built, released in v0.3.0. Left: a run
  in a real terminal (`hearth update seedmix`, then `seedmix hex 32`).
- [[A003]] done (2026-12-11): `cmd/seedmix`, `build/build.sh`, first
  published as v0.2.0/v0.2.1.
- superplan handed seedmix over on 2026-12-11; it's worked on directly
  here, and superplan only sends steering files.

`docs/SSH.md` is the SSH how-to (it uses v0.1.0's command names and says
how they map to `seedmix sshkey` / `seedmix seed`).

---

## Blocked

Nothing. Products may import any tag from v0.1.0; the library's API
hasn't changed since (v0.2-v0.3 only added commands).

---

## Waiting on others

- superplan's outbox holds `persona-recommendation-20261211T221914Z.md`
  (derive key roles, one-parent grant tree, attestations off the tree),
  written from this repo at the user's request and not committed there.
- The handover file `seedmix-todo-20261211T220000Z.md` is consumed;
  moving it to superplan's archive is superplan's call.
- A public attestation of v0.2.1/v0.3.0 needs the user's main persona
  identity (on the Windows side; WSL holds only the build keys).

---

## Next

1. `seedmix hex 32` in a real terminal (closes A004)
2. A person tries `term.Collect` and `collector.js` (a real terminal, a
   browser, a phone)
3. The next release carries the catalog summary that mentions hex

# Plan Changelog

Append-only record of all status and priority changes.

Format: `YYYY-MM-DD | ID | old_status → new_status | note`

---

2026-12-03 | P001, D001, A001, A002 | → IN_PROGRESS / DONE / PLANNING | Seeded from superplan P025/D019; the package built and tested
2026-12-04 | A002 | IN_PROGRESS | Findings 1-4 fixed (blank input, replaced reader, synthetic input, concurrency), plus 6, most of 7, part of 5 and 9
2026-12-07 | A002 | IN_PROGRESS | Second review: 1-4 closed; A (loops refused) and B (DNS rebinding) fixed; C-H open. cmd/seedmix-sshkey added
2026-12-07 | A002 | IN_PROGRESS | C-H fixed; cmd/seedmix-seed and page.Collect added; D001 pins the byte layout
2026-12-07 | D001 | IN_PROGRESS | The tools default to typing; -mouse for the local page (the user)
2026-12-07 | A002 | IN_PROGRESS | seedmix-sshkey needs no ssh-keygen: own bcrypt_pbkdf + AES-256-CTR; byte-identical to ssh-keygen in tests
2026-12-07 | A002 | IN_PROGRESS | third review: nothing important; minors 1-3 and nits 4-8 fixed
2026-12-07 | A002 | IN_PROGRESS | real keys made by the user; only the v0.1.0 tag remains
2026-12-08 | A002 | DONE | the user tagged v0.1.0; docs/SSH.md how-to written
2026-12-11 | A003 | → IN_PROGRESS | superplan handover; seedmix as a hearth app: cmd/seedmix (one command) and build/build.sh done; the user's release steps remain
2026-12-11 | A003 | IN_PROGRESS | v0.2.0 tagged and pushed; builder key, products.conf and publish remain
2026-12-11 | A003 | IN_PROGRESS | sshkey help no longer shows a server name or this machine's user@host (the user); v0.2.1 to publish instead of v0.2.0
2026-12-11 | A003 | IN_PROGRESS | v0.2.1 tagged and pushed; builder key, products.conf and publish remain
2026-12-11 | A003 | IN_PROGRESS | v0.2.0 published by the user; v0.2.1 to publish
2026-12-11 | A003 | IN_PROGRESS | v0.2.1 published by the user; an install through hearth remains
2026-12-11 | A003 | IN_PROGRESS → DONE | installed through hearth; verify-build reproduced all 9 archives
2026-12-12 | A004 | → IN_PROGRESS | seedmix hex built and tested (the user); a real-terminal run and v0.3.0 remain
2026-12-12 | A004 | IN_PROGRESS | v0.3.0 tagged and pushed; publish and a real-terminal run remain
2026-12-12 | A004 | IN_PROGRESS | v0.3.0 published and reproduced; a real-terminal run remains

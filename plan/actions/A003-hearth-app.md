---
id: A003
title: seedmix as a hearth app - one `seedmix` command, a reproducible build, published by hearth-cinderapps
status: DONE
priority: HIGH
priority_drivers:
  - improves_active
design: D001
project: P001
created: 2026-12-11
updated: 2026-12-11
depends: [A002]
external_dependencies: [hearth-cinderapps (builder key, products.conf, publish)]
enables: []
---

## Context

superplan's handover (`seedmix-todo-20261211T220000Z`, the user: "Is
seedmix a ready made hearth app? Hand it over so a claude agent can run
in it directly."). From now on seedmix is worked on here, directly. The
user wants its tools installed and updated through hearth, like
cinderapps' other products, with `go install` kept for developers.

hearth links one command per product (`release.json` has one `bin`), so
an archive with two programs would put only one on `PATH`. The user
chose one `seedmix` command with subcommands (2026-12-11), over two
hearth products or asking hearth for several bins.

## Tasks

### In this repo
- [x] `cmd/seedmix`: `seedmix sshkey`, `seedmix seed`, `seedmix version`.
      The tools' code moved to `internal/cli/sshkey` and
      `internal/cli/seed` (git mv, history kept), each as
      `Main(name, args) int`. `cmd/seedmix-sshkey` and `cmd/seedmix-seed`
      stay as one-line wrappers, so `go install` and the v0.1.0 names
      still work
- [x] `build/build.sh`, modelled on persona's: one `.tar.gz` per hearth
      platform (nine) holding `seedmix`, plus `release.json` (product,
      version, commit, bin, files, summary; no desktop block, no icon;
      `source` and `creator` are added by hearth-cinderapps). CGO off,
      `-trimpath`, `-buildid=`, SOURCE_DATE_EPOCH from the commit, tar
      and gzip with fixed order, owners and mtimes. It refuses a dirty
      tree or an untagged HEAD; `--snapshot` builds v0.0.0-snapshot
- [x] Checked: two snapshot builds are byte-identical; `release.json`
      meets hearth's `Release.Validate` rules; a dirty tree is refused
- [x] README: hearth first, `go install` for developers, a Releases
      section; docs/SSH.md says how the hearth names map to v0.1.0's

### The user's steps
- [x] A builder key for seedmix, granted by cinderapps in persona
- [x] A `seedmix` line in hearth-cinderapps' `products.conf` (public
      source, https://github.com/lnd3/seedmix)
- [x] Tag (v0.2.0: a new command) and push the tag (2026-12-11, at
      4479993; a release build from it prints `seedmix v0.2.0`)
- [x] v0.2.0 published by the user (2026-12-11; hearth-cinderapps
      `state/seedmix-v0.2.0.published`)
- [x] v0.2.1 tagged and pushed (3b5c872: the sshkey help fix)
- [x] `./release.sh publish seedmix v0.2.1` in hearth-cinderapps (the
      user, 2026-12-11; `hearth list` shows v0.2.1)
- [x] `hearth install seedmix` on a machine, then `seedmix sshkey -h`
      (2026-12-11: installed by the user; the launcher runs v0.2.1, help
      is clean; `hearth verify-build seedmix` reproduced all 9 archives)

## Log

2026-12-11 - Created from superplan's handover. `cmd/seedmix` and
`build/build.sh` built and checked (snapshot builds reproducible).

2026-12-11 - v0.2.0 tagged and pushed (the user: "push it and tag v0.2.0").

2026-12-11 - The user: "remove all the user details in the help section".
`seedmix sshkey -h` named a server in the -f example and printed this
machine's user@host as the -C default. Now `~/.ssh/id_ed25519_HOST` and
"(default: user@hostname)"; the comment is still user@host when -C isn't
given.
2026-12-11 - v0.2.1 tagged and pushed (at 3b5c872); a release build from it
prints `seedmix v0.2.1` and the clean help.

2026-12-11 - v0.2.0 was already published by the user before the help
fix; v0.2.1 follows it as an ordinary update.

2026-12-11 - v0.2.1 published by the user. Left: install it with hearth
and run it.

2026-12-11 - Installed through hearth by the user; `seedmix version`,
`seedmix sshkey -h` and `seedmix help` checked, and `hearth verify-build
seedmix` rebuilt all 9 archives byte for byte. Done.

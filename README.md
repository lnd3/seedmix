# seedmix

Key material from the operating system's randomness **mixed with the
user's own**: mouse or touch movement, or keystroke timings. Either
source alone is never used. If the OS source is crippled, the user's
input still makes the keys unpredictable, and the other way round.

Design: `plan/designs/D001-user-randomness.md` (from superplan D019).

```go
// A long-lived key: ask the user.
pool := seedmix.NewPointerPool()           // or NewKeyPool(), or term.Collect(...)
// ... for each post: CheckBrowserRequest(r, token), then
//     pool.AddBrowserEvents(body), until pool.Ready() == nil
in, _ := pool.Sum()
defer in.Wipe()                            // after the last use: a wiped Input is refused

seed, _ := seedmix.NewDeviceSeed(in)       // once per device; store it encrypted
key, _ := seedmix.Ed25519("persona/identity", in, seed)
// save seed again (it ratcheted) before using key

// Later, a key made without asking: the device seed carries the user's randomness.
eph, _ := seedmix.X25519("cinder/friend-code", nil, seed)
```

| Piece | What |
|---|---|
| `Pool` | A running SHA-512 over raw events. It refuses too few events and accidents: lines, zigzags, jumps, one batch of everything, a held key, a short cycle of keys. `Sum` gives an `Input`; `Discard` ends it on cancel. |
| `Input` | The user's input, hashed and opaque. A wiped or blank one is refused. |
| `Derive` | HKDF-SHA-512 over fresh OS bytes, the input, the device seed, a counter and the clock. It refuses to run without the user's input or a device seed, and refuses a replaced `crypto/rand.Reader`. |
| `DeviceSeed` | 64 bytes, made from movement once per device. It ratchets on every use; store it encrypted. A wiped or all-zero seed is refused. |
| `CheckBrowserRequest`, `NewBrowserToken` | Refuse posts of events that anything but your own page could have made: another site, a rebound hostname, a missing token. |
| `page.Collect` | Movement on a page served on 127.0.0.1, for command-line tools. |
| `cmd/seedmix` | The tools in one program, the one hearth installs: `seedmix sshkey`, `seedmix seed`, `seedmix hex`. |
| `cmd/seedmix-sshkey` | `seedmix sshkey` under its own name: an Ed25519 SSH key from seedmix, with no ssh-keygen. |
| `cmd/seedmix-seed` | `seedmix seed` under its own name: a device seed for a server nobody can ask, piped straight to it. |
| `Ed25519`, `X25519`, `P256`, `MLKEM768`, `MLDSA65` (Go 1.27), `Secp256k1`, `AgeX25519`, `AgeHybrid` | Keys built from derived bytes. Go 1.26+ ignores random readers passed to `GenerateKey`. |
| `CollectorJS` / `collector.js` | The browser collector: `await seedmix.collect(box, {send})` posts batches to your backend every 250 ms while the user moves. |
| `term.Collect` | Random typing in a terminal, with a progress bar. |

Every type is safe for concurrent use. Dependencies: the standard library;
`term/` adds `golang.org/x/term`.

```sh
go test -race ./...                        # everything
go test -tags seedmix_brokenrand .         # with a zero OS source: the user's input alone decides
(cd agetest && go test ./...)              # real age parses and uses the identities
```

## SSH keys

`seedmix sshkey` makes an OpenSSH Ed25519 key without ssh-keygen. ssh-keygen
can't take outside randomness: it draws the key's 32-byte seed from its own
generator, fed only by the OS. Here every random byte in the file comes
from seedmix: the seed, the passphrase salt and the file's check value.

**Step by step, from install to a daily ssh-agent: [docs/SSH.md](docs/SSH.md).**

Install with hearth, like cinderapps'
other products. It puts one command, `seedmix`, on your `PATH` and
keeps it up to date:

```sh
hearth install seedmix
hearth update seedmix      # later
```

Developers can build from their own checkout instead, with no module
proxy or checksum service involved. That gives the same tools under
their own names, `seedmix-sshkey` and `seedmix-seed`, as well as
`seedmix` itself:

```sh
cd ~/repos/seedmix && git pull
GOPROXY=off go install ./cmd/seedmix ./cmd/seedmix-sshkey ./cmd/seedmix-seed   # into ~/go/bin
```

`GOPROXY=off` makes Go use only the module cache; the dependencies
(`golang.org/x/term`, `x/sys`) are checked against this repo's `go.sum`.
On a machine whose cache lacks them, `GOPROXY=direct GOSUMDB=off` fetches
them from their own repositories instead, still checked against
`go.sum`.

```sh
seedmix sshkey -f ~/.ssh/id2_ed25519_HOST -C HOST          # type randomly until the bar fills, then Enter
seedmix sshkey -mouse -f ~/.ssh/id2_ed25519_HOST -C HOST   # or move the mouse on a local page
```

1. Your typing (which keys, and when, to the nanosecond), or with
   `-mouse` your movement on a page on 127.0.0.1, mixed with the OS's
   randomness. Typing is the default: it works over SSH and anywhere
   without a browser, and a terminal times keys far more finely than a
   browser times the mouse.
2. 52 mixed bytes: the Ed25519 seed, the check value and the salt.
3. Your passphrase, asked twice: at least 5 characters, no NUL byte
   (`-no-passphrase` for none). Ctrl-C quits.
4. The file in OpenSSH's own format, encrypted the way ssh-keygen does it:
   bcrypt_pbkdf (`-a 100` rounds) and AES-256-CTR. bcrypt_pbkdf and its
   Blowfish are written here on the standard library
   (`internal/bcryptpbkdf`); Blowfish's tables are pi's digits, computed
   at start-up rather than copied.
5. The tool decrypts its own file with the passphrase and must get the
   same key back; only then are the file and `.pub` written. Nothing
   unencrypted touches the disk, and existing files are never replaced.

Checked against ssh-keygen, which the tests use as an independent judge
(`TestSameEntropySameFileAsSSHKeygen`): from keys ssh-keygen made, with
and without a passphrase, this tool writes the very same file from the
same seed, salt and check value, byte for byte; ssh-keygen's re-encryption
of this tool's files matches too; ssh-keygen opens them and prints the
same fingerprint. bcrypt_pbkdf passes OpenBSD's test vectors, Blowfish
Eric Young's.

## A device seed for a server

```sh
seedmix seed | ssh SERVER 'umask 077; cat > /path/the/product/reads'
```

The seed never touches this machine's disk. A device seed must only come
from seedmix (`NewDeviceSeed`, or this tool): 64 bytes from anywhere else
give keys from OS randomness alone.

## Random hex strings

```sh
seedmix hex 32          # one string of 32 bytes: 64 hex characters
seedmix hex -n 5 16     # five strings of 16 bytes, from one round of typing
seedmix hex -mouse 32   # mouse movement on a local page instead of typing
```

For passwords, tokens and test keys. The length is in bytes, as with
`openssl rand -hex`. It asks for typing every time, because long-lived
secrets come from a fresh ask, never from a stored device seed. Each
string is its own `Derive`, with fresh OS randomness, so strings from one
round of typing are still independent. They go to standard output, one
per line; the prompts go to standard error, so `seedmix hex 32 > file`
and `TOKEN=$(seedmix hex 32)` work.

## Releases

`build/build.sh` builds a release the way hearth takes it: one
reproducible `.tar.gz` per platform, each holding `seedmix` and
`RELEASES.md` (the release notes), plus
`release.json`. It refuses anything but a clean tree at a `vX.Y.Z` tag;
`build/build.sh --snapshot` builds whatever is checked out as
`v0.0.0-snapshot`. It only builds. hearth-cinderapps signs and publishes
the release (`./release.sh publish seedmix vX.Y.Z` there), from a fresh
clone of the pushed tag.

**Before every tag, add the release to `RELEASES.md`** (newest first).
Write it for the people who use seedmix: what's new, what's fixed, and
what they must do. Then read the new section once more for anything
that mustn't be published:
- secrets, test keys included;
- hosts, ports and paths;
- personal details;
- how a security issue could be exploited;
- internal plan IDs and notes;
- quotes.
Write each line fresh rather than copying commit messages or plan logs.

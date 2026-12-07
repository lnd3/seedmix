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
| `cmd/seedmix-sshkey` | An Ed25519 SSH key from seedmix; ssh-keygen checks the file and adds the passphrase. |
| `cmd/seedmix-seed` | A device seed for a server nobody can ask, piped straight to it. |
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

ssh-keygen can't take outside randomness, so `seedmix-sshkey` makes the
key and hands the rest to ssh-keygen. An Ed25519 key is a 32-byte random
seed, so it's the key ssh-keygen would make from its own 32 bytes.

Install from your own checkout, with no module proxy or checksum
service involved:

```sh
cd ~/repos/seedmix && git pull
GOPROXY=off go install ./cmd/seedmix-sshkey ./cmd/seedmix-seed   # into ~/go/bin
```

`GOPROXY=off` makes Go use only the module cache; the dependencies
(`golang.org/x/term`, `x/sys`) are checked against this repo's `go.sum`.
On a machine whose cache lacks them, `GOPROXY=direct GOSUMDB=off` fetches
them from their own repositories instead, still checked against
`go.sum`.

```sh
seedmix-sshkey -f ~/.ssh/id_ed25519_bh3 -C bh3          # type randomly until the bar fills, then Enter
seedmix-sshkey -mouse -f ~/.ssh/id_ed25519_bh3 -C bh3   # or move the mouse on a local page
```

1. Your typing (which keys, and when, to the nanosecond), or with
   `-mouse` your movement on a page on 127.0.0.1, mixed with the OS's
   randomness. Typing is the default: it works over SSH and anywhere
   without a browser, and a terminal times keys far more finely than a
   browser times the mouse.
2. The key file written to `/dev/shm` (memory, never disk).
3. `ssh-keygen -y` reads it back: OpenSSH itself checks the format.
4. `ssh-keygen -p -a 100` asks for the passphrase and encrypts it. It
   refuses an empty one unless `-no-passphrase`.
5. The encrypted file and `.pub` go into place; existing files are never
   replaced. The fingerprint is printed.

Checked against ssh-keygen (`TestSameEntropySameKeyAsSSHKeygen`): from
the 32-byte seed of keys ssh-keygen made, this tool rebuilds the same key,
the same `.pub` and the same file, byte for byte; and ssh-keygen's own
rewrite of this tool's file matches it.

## A device seed for a server

```sh
seedmix-seed | ssh SERVER 'umask 077; cat > /path/the/product/reads'
```

The seed never touches this machine's disk. A device seed must only come
from seedmix (`NewDeviceSeed`, or this tool): 64 bytes from anywhere else
give keys from OS randomness alone.

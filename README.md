# seedmix

Key material from the operating system's randomness **mixed with the
user's own**: mouse or touch movement, or keystroke timings. Either
source alone is never used. If the OS source is crippled, the user's
input still makes the keys unpredictable, and the other way round.

Design: `plan/designs/D001-user-randomness.md` (from superplan D019).

```go
// A long-lived key: ask the user.
pool := seedmix.NewPointerPool()           // or NewKeyPool(), or term.Collect(...)
// ... pool.AddBrowserEvents(body) for each post (after CheckBrowserRequest
//     and your session token) until pool.Ready() == nil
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
| `Pool` | A running SHA-512 over raw events. It refuses too few events, scripted shapes (lines, zigzags, circles, jumps), a held key or a short cycle of keys. `Sum` gives an `Input`; `Discard` ends it on cancel. |
| `Input` | The user's input, hashed and opaque. A wiped or blank one is refused. |
| `Derive` | HKDF-SHA-512 over fresh OS bytes, the input, the device seed, a counter and the clock. It refuses to run without the user's input or a device seed, and refuses a replaced `crypto/rand.Reader`. |
| `DeviceSeed` | 64 bytes, made from movement once per device. It ratchets on every use; store it encrypted. A wiped or all-zero seed is refused. |
| `CheckBrowserRequest` | Refuses posts of events that another site's page could have made. Add your own session token. |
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

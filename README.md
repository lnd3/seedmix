# seedmix

Key material from the operating system's randomness **mixed with the
user's own**: mouse or touch movement, or keystroke timings. Either
source alone is never used. If the OS source is crippled, the user's
input still makes the keys unpredictable, and the other way round.

Design: `plan/designs/D001-user-randomness.md` (from superplan D019).

```go
// A long-lived key: ask the user.
pool := seedmix.NewPointerPool()           // or NewKeyPool(), or term.Collect(...)
// ... pool.AddPointer(x, y, tMicros) / pool.AddBrowserEvents(body) until pool.Ready() == nil
sum, _ := pool.Sum()
defer seedmix.Wipe(sum)

seed, _ := seedmix.NewDeviceSeed(sum)      // once per device; store it encrypted
key, _ := seedmix.Ed25519("persona/identity", sum, seed)
// save seed again (it ratcheted) before using key

// Later, a key made without asking: the device seed carries the user's randomness.
eph, _ := seedmix.X25519("cinder/friend-code", nil, seed)
```

| Piece | What |
|---|---|
| `Pool` | A running SHA-512 over raw events. It refuses too few events, a scripted line or a held-down key. |
| `Derive` | HKDF-SHA-512 over fresh OS bytes, the pool, the device seed, a counter and the clock. It refuses to run without the user's input or a device seed. |
| `DeviceSeed` | 64 bytes, made from movement once per device. It ratchets on every use; store it encrypted. |
| `Ed25519`, `X25519`, `P256`, `MLKEM768`, `MLDSA65` (Go 1.27), `Secp256k1`, `AgeX25519`, `AgeHybrid` | Keys built from derived bytes. Go 1.26+ ignores random readers passed to `GenerateKey`. |
| `CollectorJS` / `collector.js` | The browser collector: `await seedmix.collect(box)`, then POST the events to your own backend. |
| `term.Collect` | Random typing in a terminal, with a progress bar. |

Dependencies: the standard library; `term/` adds `golang.org/x/term`.

```sh
go test ./...                              # everything
go test -tags seedmix_brokenrand .         # with a zero OS source: the user's input alone decides
(cd agetest && go test ./...)              # real age parses and uses the identities
```

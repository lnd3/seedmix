//go:build seedmix_brokenrand

package seedmix

import (
	"bytes"
	"crypto/hkdf"
	"crypto/sha512"
	"encoding/binary"
	"testing"
	"time"
)

// Run with: go test -tags seedmix_brokenrand
// The OS source returns zeros here: what the user wants protection from.

func TestBuiltWithBrokenSource(t *testing.T) {
	if !BrokenRandomForTests {
		t.Fatal("not the broken source")
	}
}

func TestTheUserRescuesABrokenSource(t *testing.T) {
	// A zero OS source and a frozen clock: the user's movement is then the
	// only thing that differs, and it alone decides the key.
	frozen := time.Unix(1_800_000_000, 0)
	old := now
	now = func() time.Time { return frozen }
	defer func() { now = old }()
	a, _ := Derive("k", 32, readyPointerPool(t, 1), nil)
	a2, _ := Derive("k", 32, readyPointerPool(t, 1), nil)
	b, _ := Derive("k", 32, readyPointerPool(t, 2), nil)
	if !bytes.Equal(a, a2) {
		t.Fatal("expected the same movement to give the same key here (nothing else varies)")
	}
	if bytes.Equal(a, b) {
		t.Fatal("different movement gave the same key")
	}
}

func TestTheDeviceSeedNeverRepeats(t *testing.T) {
	// Even with a zero OS source and a frozen clock, the counter keeps
	// derivations apart.
	frozen := time.Unix(1_800_000_000, 0)
	old := now
	now = func() time.Time { return frozen }
	defer func() { now = old }()
	d, _ := NewDeviceSeed(readyPointerPool(t, 3))
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		k, _ := Derive("k", 32, nil, d)
		if seen[string(k)] {
			t.Fatalf("derivation %d repeated", i)
		}
		seen[string(k)] = true
	}
}

// The construction as written in superplan D019, recomputed by hand.
func TestKnownAnswerMatchesTheDesign(t *testing.T) {
	at := time.Unix(1_800_000_000, 123)
	old := now
	now = func() time.Time { return at }
	defer func() { now = old }()

	pool := bytes.Repeat([]byte{0xAB}, PoolSize)
	in := &Input{ok: true}
	copy(in.b[:], pool)
	d := &DeviceSeed{counter: 7, ok: true}
	copy(d.seed[:], bytes.Repeat([]byte{0xCD}, SeedSize))
	seedBefore := d.seed

	got, err := Derive("persona/identity", 32, in, d)
	if err != nil {
		t.Fatal(err)
	}

	ikm := make([]byte, 64) // the broken OS source: zeros
	ikm = append(ikm, 1)
	ikm = append(ikm, pool...)
	ikm = append(ikm, 1)
	ikm = append(ikm, seedBefore[:]...)
	info := []byte("seedmix-v1 key\x00")
	info = binary.BigEndian.AppendUint16(info, uint16(len("persona/identity")))
	info = append(info, "persona/identity"...)
	info = binary.BigEndian.AppendUint64(info, 7)
	info = binary.BigEndian.AppendUint64(info, uint64(at.UnixNano()))
	want, _ := hkdf.Key(sha512.New, ikm, []byte("seedmix-v1"), string(info), 32)
	if !bytes.Equal(got, want) {
		t.Fatalf("Derive differs from the design:\n got %x\nwant %x", got, want)
	}

	ratchet := append(append(seedBefore[:], make([]byte, 64)...), pool...)
	wantSeed, _ := hkdf.Key(sha512.New, ratchet, []byte("seedmix-v1 ratchet"), "", SeedSize)
	if !bytes.Equal(d.seed[:], wantSeed) || d.counter != 8 {
		t.Fatal("the ratchet differs from the design")
	}
}

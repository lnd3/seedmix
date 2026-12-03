package seedmix

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/elliptic"
	"math/big"
	mrand "math/rand" // test data only: simulated hand movement
	"strings"
	"testing"
	"time"
)

// fakeClock replaces the clock for one test.
func fakeClock(t *testing.T, step time.Duration) {
	t.Helper()
	cur := time.Unix(1_800_000_000, 0)
	old := now
	now = func() time.Time { cur = cur.Add(step); return cur }
	t.Cleanup(func() { now = old })
}

// wander feeds a hand-like random walk: n events, 10 ms apart.
func wander(p *Pool, n int, seed int64) {
	r := mrand.New(mrand.NewSource(seed))
	x, y := int64(500), int64(300)
	for i := 0; i < n; i++ {
		x += int64(r.Intn(41) - 20)
		y += int64(r.Intn(41) - 20)
		p.AddPointer(x, y, int64(i)*10_000)
	}
}

func readyPointerPool(t *testing.T, seed int64) []byte {
	t.Helper()
	p := NewPointerPool()
	wander(p, 400, seed)
	sum, err := p.Sum()
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

func TestPointerMinimums(t *testing.T) {
	fakeClock(t, time.Millisecond)
	p := NewPointerPool()
	wander(p, 100, 1)
	if err := p.Ready(); err != ErrNotEnough {
		t.Fatalf("100 events: %v, want ErrNotEnough", err)
	}
	if _, err := p.Sum(); err != ErrNotEnough {
		t.Fatalf("Sum before ready: %v", err)
	}
	wander(p, 300, 2)
	if err := p.Ready(); err != nil {
		t.Fatalf("400 events: %v", err)
	}
	sum, err := p.Sum()
	if err != nil || len(sum) != PoolSize {
		t.Fatalf("sum: %d bytes, %v", len(sum), err)
	}
	if _, err := p.Sum(); err != ErrUsed {
		t.Fatalf("second Sum: %v, want ErrUsed", err)
	}
}

func TestPointerRefusesAScriptedLine(t *testing.T) {
	fakeClock(t, time.Millisecond)
	p := NewPointerPool()
	for i := int64(0); i < 400; i++ {
		p.AddPointer(i*10, i*5, i*10_000) // the same delta every time
	}
	if err := p.Ready(); err != ErrTooRegular {
		t.Fatalf("straight line: %v, want ErrTooRegular", err)
	}
}

func TestPointerNeedsTimeAndDistance(t *testing.T) {
	fakeClock(t, time.Millisecond)
	p := NewPointerPool()
	r := mrand.New(mrand.NewSource(3))
	for i := int64(0); i < 400; i++ { // fast: all within 0.4 s
		p.AddPointer(int64(r.Intn(400)), int64(r.Intn(400)), i*1000)
	}
	if err := p.Ready(); err != ErrNotEnough {
		t.Fatalf("0.4 s of movement: %v, want ErrNotEnough", err)
	}
}

func TestKeyMinimums(t *testing.T) {
	fakeClock(t, 70*time.Millisecond)
	p := NewKeyPool()
	for i := 0; i < 63; i++ {
		p.AddKey(byte('a' + i%26))
	}
	if err := p.Ready(); err != ErrNotEnough {
		t.Fatalf("63 keys: %v", err)
	}
	p.AddKey('z')
	if err := p.Ready(); err != nil {
		t.Fatalf("64 keys over 4.4 s: %v", err)
	}
}

func TestKeyRefusesAHeldKey(t *testing.T) {
	fakeClock(t, 70*time.Millisecond)
	p := NewKeyPool()
	for i := 0; i < 80; i++ {
		p.AddKey('x')
	}
	if err := p.Ready(); err != ErrTooRegular {
		t.Fatalf("held key: %v, want ErrTooRegular", err)
	}
	// Varied typing afterwards dilutes it.
	for i := 0; i < 300; i++ {
		p.AddKey(byte('a' + i%26))
	}
	if err := p.Ready(); err != nil {
		t.Fatalf("after varied typing: %v", err)
	}
}

func TestBrowserEvents(t *testing.T) {
	fakeClock(t, time.Millisecond)
	p := NewPointerPool()
	var sb strings.Builder
	sb.WriteString("[")
	r := mrand.New(mrand.NewSource(4))
	x, y := 0, 0
	for i := 0; i < 400; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		x += r.Intn(41) - 20
		y += r.Intn(41) - 20
		sb.WriteString("[" + itoa(x) + "," + itoa(y) + "," + itoa(i*10_000) + "]")
	}
	sb.WriteString("]")
	if err := p.AddBrowserEvents([]byte(sb.String())); err != nil {
		t.Fatal(err)
	}
	if err := p.Ready(); err != nil {
		t.Fatal(err)
	}
	if err := p.AddBrowserEvents([]byte(`{"x":1}`)); err == nil {
		t.Fatal("malformed events accepted")
	}
	if !bytes.Contains(CollectorJS, []byte("seedmix")) {
		t.Fatal("collector.js not embedded")
	}
}

func itoa(i int) string { return big.NewInt(int64(i)).String() }

func TestDeriveNeedsTheUser(t *testing.T) {
	if _, err := Derive("x", 32, nil, nil); err == nil {
		t.Fatal("derived from OS randomness alone")
	}
	if _, err := Derive("", 32, readyPointerPool(t, 5), nil); err == nil {
		t.Fatal("derived without a purpose")
	}
	if _, err := Derive("x", 32, []byte("short"), nil); err == nil {
		t.Fatal("accepted a pool that isn't a Pool sum")
	}
	if _, err := Derive("x", MaxDerive+1, readyPointerPool(t, 5), nil); err == nil {
		t.Fatal("derived more than HKDF allows")
	}
}

func TestDeviceSeedAdvancesAndRoundTrips(t *testing.T) {
	d, err := NewDeviceSeed(readyPointerPool(t, 6))
	if err != nil {
		t.Fatal(err)
	}
	before := d.seed
	a, err := Derive("test/a", 32, nil, d)
	if err != nil {
		t.Fatal(err)
	}
	if d.Counter() != 1 || d.seed == before {
		t.Fatal("the seed didn't ratchet")
	}
	b, _ := Derive("test/a", 32, nil, d)
	if bytes.Equal(a, b) {
		t.Fatal("two derivations gave the same key")
	}
	stored, _ := d.MarshalBinary()
	var e DeviceSeed
	if err := e.UnmarshalBinary(stored); err != nil || e != *d {
		t.Fatalf("round trip: %v", err)
	}
	if err := e.UnmarshalBinary(stored[1:]); err == nil {
		t.Fatal("accepted a damaged seed")
	}
	if _, err := NewDeviceSeed(nil); err == nil {
		t.Fatal("made a device seed without the user's input")
	}
	refreshed := *d
	if err := refreshed.Refresh(readyPointerPool(t, 7)); err != nil || refreshed.seed == d.seed {
		t.Fatal("Refresh didn't change the seed")
	}
	d.Wipe()
	if d.seed != [SeedSize]byte{} {
		t.Fatal("Wipe left the seed")
	}
}

func TestKeys(t *testing.T) {
	pool := readyPointerPool(t, 8)
	d, _ := NewDeviceSeed(pool)

	ed, err := Ed25519("test/ed", pool, d)
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(ed, []byte("m"))
	if !ed25519.Verify(ed.Public().(ed25519.PublicKey), []byte("m"), sig) {
		t.Fatal("ed25519 key doesn't verify")
	}
	x1, err := X25519("test/x", nil, d)
	if err != nil {
		t.Fatal(err)
	}
	x2, _ := ecdh.X25519().GenerateKey(nil)
	s1, _ := x1.ECDH(x2.PublicKey())
	s2, _ := x2.ECDH(x1.PublicKey())
	if !bytes.Equal(s1, s2) {
		t.Fatal("x25519 key doesn't agree")
	}
	pk, err := P256("test/p256", nil, d)
	if err != nil || !elliptic.P256().IsOnCurve(pk.X, pk.Y) {
		t.Fatalf("p256: %v", err)
	}
	kem, err := MLKEM768("test/kem", nil, d)
	if err != nil {
		t.Fatal(err)
	}
	shared, ct := kem.EncapsulationKey().Encapsulate()
	got, err := kem.Decapsulate(ct)
	if err != nil || !bytes.Equal(shared, got) {
		t.Fatal("ml-kem key doesn't decapsulate")
	}
	k, err := Secp256k1("test/k1", nil, d)
	n := new(big.Int).SetBytes(k)
	if err != nil || len(k) != 32 || n.Sign() <= 0 || n.Cmp(secp256k1N) >= 0 {
		t.Fatalf("secp256k1 out of range: %v", err)
	}
	for _, f := range []func(string, []byte, *DeviceSeed) (string, error){AgeX25519, AgeHybrid} {
		s, err := f("test/age", nil, d)
		if err != nil || !strings.HasPrefix(s, "AGE-SECRET-KEY-") || strings.ToUpper(s) != s {
			t.Fatalf("age identity %q: %v", s, err)
		}
	}
	if d.Counter() < 7 {
		t.Fatalf("counter %d: not every key advanced the seed", d.Counter())
	}
}

// BIP 173's test vectors.
func TestBech32Vectors(t *testing.T) {
	got, _ := bech32Encode("A", nil)
	if got != "A12UEL5L" {
		t.Fatalf("got %s", got)
	}
	data := []byte{0x00, 0x44, 0x32, 0x14, 0xc7, 0x42, 0x54, 0xb6, 0x35, 0xcf, 0x84, 0x65, 0x3a, 0x56, 0xd7, 0xc6, 0x75, 0xbe, 0x77, 0xdf}
	got, _ = bech32Encode("ABCDEF", data)
	if got != strings.ToUpper("abcdef1qpzry9x8gf2tvdw0s3jn54khce6mua7lmqqqxw") {
		t.Fatalf("got %s", got)
	}
}

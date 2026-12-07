package seedmix

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/elliptic"
	"math"
	"math/big"
	mrand "math/rand" // test data only: simulated hand movement
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// stepping is a clock that moves step forward on every call.
func stepping(step time.Duration) func() time.Time {
	var mu sync.Mutex
	cur := time.Unix(1_800_000_000, 0)
	return func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		cur = cur.Add(step)
		return cur
	}
}

func pointerPool(step time.Duration) *Pool {
	p := NewPointerPool()
	p.clock = stepping(step)
	return p
}

func keyPool(step time.Duration) *Pool {
	p := NewKeyPool()
	p.clock = stepping(step)
	return p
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

func readyPointerPool(t *testing.T, seed int64) *Input {
	t.Helper()
	p := pointerPool(10 * time.Millisecond)
	wander(p, 400, seed)
	in, err := p.Sum()
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func TestPointerMinimums(t *testing.T) {
	p := pointerPool(10 * time.Millisecond)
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
	if _, err := p.Sum(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Sum(); err != ErrUsed {
		t.Fatalf("second Sum: %v, want ErrUsed", err)
	}
	if err := p.AddPointer(1, 1, 1); err != ErrUsed {
		t.Fatalf("AddPointer after Sum: %v", err)
	}
}

func TestPointerNeedsTimeAndDistance(t *testing.T) {
	p := pointerPool(10 * time.Millisecond)
	r := mrand.New(mrand.NewSource(3))
	for i := int64(0); i < 400; i++ { // the events' clock: all within 0.4 s
		p.AddPointer(int64(r.Intn(400)), int64(r.Intn(400)), i*1000)
	}
	if err := p.Ready(); err != ErrNotEnough {
		t.Fatalf("0.4 s of movement: %v, want ErrNotEnough", err)
	}
}

// Finding 3: accidental or trivial input that met the old minimums. Shapes
// a hand also makes (circles, loops) pass: scripts are out of scope (D001).
func TestPointerRefusesSyntheticInput(t *testing.T) {
	r := mrand.New(mrand.NewSource(1))
	cases := map[string]func(i int64) (int64, int64){
		"a straight line": func(i int64) (int64, int64) { return i * 10, i * 5 },
		"a noisy line": func(i int64) (int64, int64) {
			return i*3 + int64(r.Intn(3)), i*2 + int64(r.Intn(3))
		},
		"a zigzag": func(i int64) (int64, int64) {
			return i * 10, (i % 2) * 10
		},
		"back and forth": func(i int64) (int64, int64) {
			k := i % 200
			if k > 100 {
				k = 200 - k
			}
			return k * 7, k * 3
		},
		"a few jumps": func(i int64) (int64, int64) {
			return 5000 * (i / 100 % 2), i % 3
		},
	}
	for name, f := range cases {
		p := pointerPool(10 * time.Millisecond)
		for i := int64(0); i < 3000; i++ {
			x, y := f(i)
			p.AddPointer(x, y, i*10_000)
		}
		if err := p.Ready(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// The checks mustn't refuse a person. A mouse reports every 8 ms; a hand
// moves with momentum and wanders in direction. Slow or fast, smooth or
// jittery, it must be accepted within 20 s.
func TestHandLikeMovementIsAccepted(t *testing.T) {
	for _, wiggle := range []float64{0.05, 0.1, 0.25, 0.5} {
		for _, speed := range []float64{2, 4, 8, 16, 30} { // px per event: 250-3750 px/s
			for seed := int64(0); seed < 20; seed++ {
				r := mrand.New(mrand.NewSource(seed))
				p := pointerPool(8 * time.Millisecond)
				x, y, vx, vy := 500.0, 400.0, 0.0, 0.0
				heading := r.Float64() * 2 * math.Pi
				for i := int64(0); i < 2500 && p.Ready() != nil; i++ {
					heading += r.NormFloat64() * wiggle
					vx = 0.8*vx + 0.2*speed*math.Cos(heading)
					vy = 0.8*vy + 0.2*speed*math.Sin(heading)
					x, y = x+vx, y+vy
					p.AddPointer(int64(math.Round(x)), int64(math.Round(y)), i*8000)
				}
				if err := p.Ready(); err != nil {
					t.Errorf("wiggle %.2f, %v px/event, seed %d: %v (steps %d, repeats %d, deltas %d)",
						wiggle, speed, seed, err, p.steps, p.repeats, p.deltas.count())
				}
			}
		}
	}
}

// The second review's hands: loops (one direction, drifting radius, round
// or oval) and side-to-side scribbles, at 125 Hz and 1000 Hz. They were all
// refused while the checks wanted switches of turning direction.
func TestLoopsAndScribblesAreAccepted(t *testing.T) {
	type gen func(r *mrand.Rand) (float64, float64)
	loops := func(radius, revPerEvent, aspect float64) gen {
		a, rr := 0.0, radius
		return func(r *mrand.Rand) (float64, float64) {
			a += 2 * math.Pi * revPerEvent * (1 + 0.3*r.NormFloat64())
			rr = math.Max(radius*0.5, math.Min(radius*1.5, rr+r.NormFloat64()*0.5))
			return 500 + rr*math.Cos(a) + r.NormFloat64()*0.7, 400 + rr*aspect*math.Sin(a) + r.NormFloat64()*0.7
		}
	}
	scribble := func(amp, cyclesPerEvent float64) gen {
		ph, yd := 0.0, 0.0
		return func(r *mrand.Rand) (float64, float64) {
			ph += 2 * math.Pi * cyclesPerEvent * (1 + 0.2*r.NormFloat64())
			yd += r.NormFloat64() * 0.3
			return 500 + amp*math.Sin(ph), 400 + 20*math.Sin(ph*0.5+1) + yd
		}
	}
	for _, hz := range []float64{125, 1000} {
		var cases []gen
		names := []string{}
		for _, rad := range []float64{40, 100, 200} {
			for _, rev := range []float64{1, 2, 3} {
				for _, aspect := range []float64{1, 0.8} {
					cases = append(cases, loops(rad, rev/hz, aspect))
					names = append(names, "loops r="+strconv.Itoa(int(rad))+" rev/s="+strconv.Itoa(int(rev))+" aspect="+strconv.FormatFloat(aspect, 'f', 1, 64))
				}
			}
		}
		for _, amp := range []float64{100, 300} {
			for _, f := range []float64{1, 2, 4} {
				cases = append(cases, scribble(amp, f/hz))
				names = append(names, "scribble amp="+strconv.Itoa(int(amp))+" f="+strconv.Itoa(int(f)))
			}
		}
		for k, g := range cases {
			for seed := int64(0); seed < 3; seed++ {
				r := mrand.New(mrand.NewSource(seed))
				p := pointerPool(time.Duration(float64(time.Second) / hz))
				for i := 0; i < int(30*hz) && p.Ready() != nil; i++ {
					x, y := g(r)
					p.AddPointer(int64(math.Round(x)), int64(math.Round(y)), int64(float64(i)*1e6/hz))
				}
				if err := p.Ready(); err != nil {
					t.Errorf("%v Hz %s seed %d: %v (deltas %d, repeats %d/%d)", hz, names[k], seed, err, p.deltas.count(), p.repeats, p.steps)
				}
			}
		}
	}
}

func TestPointerRefusesOneBatchOfEverything(t *testing.T) {
	// A whole collection posted at once: the events claim 4 s, but they
	// arrived within microseconds.
	p := pointerPool(time.Microsecond)
	wander(p, 400, 4)
	if err := p.Ready(); err != ErrNotEnough {
		t.Fatalf("one batch: %v, want ErrNotEnough", err)
	}
}

func typeKeys(p *Pool, s string) {
	for i := 0; i < len(s); i++ {
		p.AddKey(s[i])
	}
}

func randomTyping(n int, seed int64) string {
	r := mrand.New(mrand.NewSource(seed))
	const keys = "abcdefghijklmnopqrstuvwxyz0123456789;,."
	var sb strings.Builder
	for i := 0; i < n; i++ {
		sb.WriteByte(keys[r.Intn(len(keys))])
	}
	return sb.String()
}

func TestKeyMinimums(t *testing.T) {
	p := keyPool(70 * time.Millisecond)
	s := randomTyping(64, 1)
	typeKeys(p, s[:63])
	if err := p.Ready(); err != ErrNotEnough {
		t.Fatalf("63 keys: %v", err)
	}
	typeKeys(p, s[63:])
	if err := p.Ready(); err != nil {
		t.Fatalf("64 keys over 4.5 s: %v", err)
	}
}

func TestKeyRefusesAHeldKey(t *testing.T) {
	p := keyPool(70 * time.Millisecond)
	typeKeys(p, strings.Repeat("x", 80))
	if err := p.Ready(); err != ErrTooRegular {
		t.Fatalf("held key: %v, want ErrTooRegular", err)
	}
	// Varied typing afterwards dilutes it.
	typeKeys(p, randomTyping(300, 2))
	if err := p.Ready(); err != nil {
		t.Fatalf("after varied typing: %v", err)
	}
}

// Finding 3: keys that met the old minimums.
func TestKeyRefusesPatterns(t *testing.T) {
	cases := map[string]string{
		"ababab":          strings.Repeat("ab", 60),
		"a held arrow":    strings.Repeat("\x1b[A", 100),
		"arrows in turn":  strings.Repeat("\x1b[A\x1b[B\x1b[C\x1b[D", 30),
		"a short cycle":   strings.Repeat("qwerty", 20),
		"an SS3 arrow":    strings.Repeat("\x1bOA", 100),
		"Alt+a, held":     strings.Repeat("\x1ba", 100),
		"a numbered line": strings.Repeat("1234567890", 10),
	}
	for name, s := range cases {
		p := keyPool(70 * time.Millisecond)
		typeKeys(p, s)
		if err := p.Ready(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// An arrow is one key, not three.
	p := keyPool(70 * time.Millisecond)
	typeKeys(p, "\x1b[A\x1b[1;5C")
	if p.n != 2 {
		t.Fatalf("two escape sequences counted as %d keys", p.n)
	}
}

// Second review F: a key that never ends, a paste, and UTF-8.
func TestKeyEdgeCases(t *testing.T) {
	p := keyPool(70 * time.Millisecond)
	typeKeys(p, "åäö€")
	if p.n != 4 {
		t.Fatalf("four UTF-8 characters counted as %d keys", p.n)
	}
	p = keyPool(70 * time.Millisecond)
	typeKeys(p, "\x1b["+strings.Repeat("1", 1000))
	if p.n < 900 {
		t.Fatalf("an unterminated escape swallowed the typing: %d keys", p.n)
	}
	p = keyPool(10 * time.Microsecond) // pasted: every byte within microseconds
	typeKeys(p, randomTyping(300, 9))
	if p.n != 1 {
		t.Fatalf("a paste counted as %d keys", p.n)
	}
	if err := p.Ready(); err != ErrNotEnough {
		t.Fatalf("a paste: %v", err)
	}
}

// Second review H: a copy of an Input is wiped with it.
func TestCopiedInputIsWipedToo(t *testing.T) {
	in := readyPointerPool(t, 30)
	cp := Input{b: in.b, ok: true} // what cp := *in copies
	in.Wipe()
	if _, err := Derive("x", 32, &cp, nil); err != ErrNoInput {
		t.Fatalf("the copy survived Wipe: %v", err)
	}
}

func browserBody(n int, seed int64, start int) string {
	var sb strings.Builder
	sb.WriteString("[")
	r := mrand.New(mrand.NewSource(seed))
	x, y := 0, 0
	for i := 0; i < n; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		x += r.Intn(41) - 20
		y += r.Intn(41) - 20
		sb.WriteString("[" + strconv.Itoa(x) + "," + strconv.Itoa(y) + "," + strconv.Itoa((start+i)*10_000) + "]")
	}
	sb.WriteString("]")
	return sb.String()
}

func TestBrowserEvents(t *testing.T) {
	p := pointerPool(10 * time.Millisecond)
	for b := 0; b < 8; b++ { // eight posts while the user moves
		if err := p.AddBrowserEvents([]byte(browserBody(50, int64(b), b*50))); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Ready(); err != nil {
		t.Fatal(err)
	}
	bad := []string{`{"x":1}`, `[[1,2]]`, `[[1,2,3,4]]`, `[[1,2,"3"]]`}
	for _, b := range bad {
		if err := pointerPool(time.Millisecond).AddBrowserEvents([]byte(b)); err == nil {
			t.Errorf("accepted %s", b)
		}
	}
	if err := keyPool(time.Millisecond).AddBrowserEvents([]byte(`[[1,2,3]]`)); err == nil {
		t.Error("a key pool accepted pointer events")
	}
	if err := pointerPool(time.Millisecond).AddBrowserEvents(make([]byte, MaxBrowserBody+1)); err == nil {
		t.Error("accepted a post over the size limit")
	}
	if !bytes.Contains(CollectorJS, []byte("seedmix")) {
		t.Fatal("collector.js not embedded")
	}
}

func TestCheckBrowserRequest(t *testing.T) {
	tok := NewBrowserToken()
	check := func(method, host, ctype string, hdr ...string) error {
		r := httptest.NewRequest(method, "http://"+host+"/api/seedmix", strings.NewReader("[]"))
		if ctype != "" {
			r.Header.Set("Content-Type", ctype)
		}
		r.Header.Set(TokenHeader, tok)
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		return CheckBrowserRequest(r, tok)
	}
	const local = "127.0.0.1:8080"
	if err := check("POST", local, "application/json", "Origin", "http://127.0.0.1:8080", "Sec-Fetch-Site", "same-origin"); err != nil {
		t.Fatalf("same origin refused: %v", err)
	}
	for _, h := range []string{"localhost:8080", "[::1]:8080", "LOCALHOST:1"} {
		if err := check("POST", h, "application/json; charset=utf-8"); err != nil {
			t.Fatalf("%s refused: %v", h, err)
		}
	}
	refused := map[string]error{
		"GET":             check("GET", local, "application/json"),
		"text/plain":      check("POST", local, "text/plain"),
		"a form":          check("POST", local, "application/x-www-form-urlencoded"),
		"cross-site":      check("POST", local, "application/json", "Sec-Fetch-Site", "cross-site"),
		"another origin":  check("POST", local, "application/json", "Origin", "https://evil.example"),
		"same host, port": check("POST", local, "application/json", "Origin", "http://127.0.0.1:9999"),
		"DNS rebinding": check("POST", "evil.example:8080", "application/json",
			"Origin", "http://evil.example:8080", "Sec-Fetch-Site", "same-origin"),
		"no token":    check("POST", local, "application/json", TokenHeader, ""),
		"wrong token": check("POST", local, "application/json", TokenHeader, NewBrowserToken()),
	}
	for name, err := range refused {
		if err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// A product reached by another name says so.
	r := httptest.NewRequest("POST", "http://vault.lan:8080/", nil)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(TokenHeader, tok)
	if err := CheckBrowserRequest(r, tok, "vault.lan"); err != nil {
		t.Fatalf("named host refused: %v", err)
	}
	if err := CheckBrowserRequest(r, ""); err == nil {
		t.Fatal("an empty expected token accepted")
	}
}

func TestDeriveNeedsTheUser(t *testing.T) {
	if _, err := Derive("x", 32, nil, nil); err == nil {
		t.Fatal("derived from OS randomness alone")
	}
	if _, err := Derive("", 32, readyPointerPool(t, 5), nil); err == nil {
		t.Fatal("derived without a purpose")
	}
	if _, err := Derive("x", MaxDerive+1, readyPointerPool(t, 5), nil); err == nil {
		t.Fatal("derived more than HKDF allows")
	}
}

// Finding 1: a wiped, blank or forged Input or DeviceSeed gave OS-only keys.
func TestRefusesWipedOrBlankInput(t *testing.T) {
	in := readyPointerPool(t, 10)
	d, err := NewDeviceSeed(in)
	if err != nil {
		t.Fatal(err)
	}
	in.Wipe()
	if _, err := Derive("x", 32, in, nil); err != ErrNoInput {
		t.Fatalf("wiped input: %v", err)
	}
	if _, err := Derive("x", 32, in, d); err != ErrNoInput {
		t.Fatalf("wiped input with a seed: %v", err)
	}
	if _, err := Derive("x", 32, &Input{}, nil); err != ErrNoInput {
		t.Fatalf("blank input: %v", err)
	}
	if _, err := NewDeviceSeed(&Input{}); err != ErrNoInput {
		t.Fatalf("seed from blank input: %v", err)
	}
	if _, err := NewDeviceSeed(nil); err != ErrNoInput {
		t.Fatalf("seed from no input: %v", err)
	}
	if _, err := Derive("x", 32, nil, &DeviceSeed{}); err != ErrNoSeed {
		t.Fatalf("blank seed: %v", err)
	}
	if _, err := Derive("x", 32, nil, &DeviceSeed{ok: true}); err != ErrNoSeed {
		t.Fatalf("all-zero seed: %v", err)
	}
	stored, _ := d.MarshalBinary()
	d.Wipe()
	if _, err := Derive("x", 32, nil, d); err != ErrNoSeed {
		t.Fatalf("wiped seed: %v", err)
	}
	if _, err := d.MarshalBinary(); err == nil {
		t.Fatal("stored a wiped seed")
	}
	clear(stored[len(seedMagic) : len(seedMagic)+SeedSize])
	var e DeviceSeed
	if err := e.UnmarshalBinary(stored); err == nil {
		t.Fatal("loaded an all-zero seed")
	}
	if err := e.Refresh(readyPointerPool(t, 11)); err != ErrNoSeed {
		t.Fatalf("refreshed a blank seed: %v", err)
	}
}

func TestDeviceSeedAdvancesAndRoundTrips(t *testing.T) {
	d, err := NewDeviceSeed(readyPointerPool(t, 6))
	if err != nil {
		t.Fatal(err)
	}
	before, _ := d.MarshalBinary()
	a, err := Derive("test/a", 32, nil, d)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := d.MarshalBinary()
	if d.Counter() != 1 || bytes.Equal(before[:len(before)-8], after[:len(after)-8]) {
		t.Fatal("the seed didn't ratchet")
	}
	b, _ := Derive("test/a", 32, nil, d)
	if bytes.Equal(a, b) {
		t.Fatal("two derivations gave the same key")
	}
	stored, _ := d.MarshalBinary()
	var e DeviceSeed
	if err := e.UnmarshalBinary(stored); err != nil {
		t.Fatalf("round trip: %v", err)
	}
	again, _ := e.MarshalBinary()
	if !bytes.Equal(stored, again) {
		t.Fatal("round trip changed the seed")
	}
	if err := e.UnmarshalBinary(stored[1:]); err == nil {
		t.Fatal("accepted a damaged seed")
	}
	if err := e.Refresh(readyPointerPool(t, 7)); err != nil {
		t.Fatal(err)
	}
	refreshed, _ := e.MarshalBinary()
	if bytes.Equal(refreshed[:len(refreshed)-8], stored[:len(stored)-8]) {
		t.Fatal("Refresh didn't change the seed")
	}
	d.Wipe()
	if d.seed != [SeedSize]byte{} {
		t.Fatal("Wipe left the seed")
	}
}

// Finding 4: concurrent use (run with -race).
func TestConcurrentUse(t *testing.T) {
	d, _ := NewDeviceSeed(readyPointerPool(t, 12))
	in := readyPointerPool(t, 13)
	p := pointerPool(10 * time.Millisecond)
	const n = 16
	keys := make([][]byte, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if keys[i], err = Derive("test/concurrent", 32, in, d); err != nil {
				t.Error(err)
			}
			wander(p, 30, int64(i))
			p.Progress()
		}()
	}
	wg.Wait()
	if d.Counter() != n {
		t.Fatalf("counter %d after %d derivations", d.Counter(), n)
	}
	seen := map[string]bool{}
	for _, k := range keys {
		if seen[string(k)] {
			t.Fatal("two concurrent derivations gave the same key")
		}
		seen[string(k)] = true
	}
}

func TestKeys(t *testing.T) {
	in := readyPointerPool(t, 8)
	d, _ := NewDeviceSeed(in)

	ed, err := Ed25519("test/ed", in, d)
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
	for _, f := range []func(string, *Input, *DeviceSeed) (string, error){AgeX25519, AgeHybrid} {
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

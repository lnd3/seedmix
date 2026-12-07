// Package seedmix makes key material from the operating system's randomness
// mixed with the user's own: mouse, touch or keystroke timings, and a device
// seed made from them. Either source alone is never used. If the OS source
// is crippled, the user's input still makes keys unpredictable, and the
// other way round.
//
// Design: superplan D019. The user, 2026-12-03: "Since we can ever know if
// randomness is true, we should always ask for user randomness,
// specifically random mouse movement."
//
// Three pieces:
//   - a Pool hashes raw user events as they arrive and refuses too few or
//     too regular ones; its Sum is an Input;
//   - a DeviceSeed, made once from an Input and stored encrypted by the
//     product, covers keys made without asking; it ratchets after every use;
//   - Derive mixes fresh OS bytes, an Input and/or a DeviceSeed into key
//     bytes, and keys.go builds each key type from them.
//
// Every type is safe for concurrent use.
package seedmix

import (
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"hash"
	"hash/maphash"
	"math"
	"math/bits"
	"sync"
	"time"
)

// PoolSize is the size of a finished Pool's sum.
const PoolSize = 64

// Minimums. They are fixed, not entropy estimates (D019 rule 2). They catch
// accidents (no movement, a line, a zigzag, one jump, a held key, events
// replayed in one batch) and must never refuse a person. Scripts on the
// user's own machine are out of scope: the user, 2026-12-07, "if a script
// can fake input, its equally true, it can just replace the final seed
// anyway". So a circle passes: a hand's steady loops can't be told from it.
const (
	MinPointerEvents = 256
	// MinPointerSpan applies twice: to the events' own clock and to this
	// process's clock as they arrive, so events posted in one batch don't
	// count as two seconds of movement.
	MinPointerSpan = 2 * time.Second
	MinPointerPath = 2000 // pixels
	// MaxPointerStep is the most path one event adds: one long jump isn't
	// 2000 px of movement.
	MaxPointerStep = 150
	// PointerGrain: the shape checks below look at the path in steps of
	// at least this many pixels, not event by event. A mouse reports every
	// few milliseconds, so a slow hand gives tiny steps of 1-2 px that
	// repeat and look alike even when the movement is a person's.
	PointerGrain = 8
	// MinPointerDeltas is how many different steps (dx, dy) there must be:
	// it refuses a zigzag or any short repeating pattern.
	MinPointerDeltas = 32

	MinKeyEvents = 64
	MinKeySpan   = 3 * time.Second
	// MinKeyDistinct and MinKeyPairs refuse "ababab" and other short
	// cycles: so many different keys, and different pairs of consecutive
	// keys. An arrow key (ESC [ A) counts as one key.
	MinKeyDistinct = 10
	MinKeyPairs    = 20
	// MinKeyGap: a key that starts less than this after the previous one
	// isn't counted (a paste, or a program typing); its bytes are still
	// hashed. Nobody types two keys within a millisecond.
	MinKeyGap = time.Millisecond

	// MaxRepeatShare is the largest share of keys that may repeat the
	// previous one: it refuses a held-down key. MaxPointerRepeatShare is
	// the same for pointer steps; it's higher because a fast, straight
	// stroke by hand repeats its steps often (up to ~27% in simulations).
	MaxRepeatShare        = 0.25
	MaxPointerRepeatShare = 0.5

	// MaxPoolEvents caps one Pool, so input can't make it hash without end.
	MaxPoolEvents = 200_000
)

type kind byte

const (
	pointer kind = 'P'
	keys    kind = 'K'
)

type escState byte

const (
	escNone escState = iota
	escStart
	escCSI
	escSS3
	inUTF8
)

// maxKeyBytes caps one key: an escape sequence that never ends is ended
// here, so it can't hash without counting.
const maxKeyBytes = 16

// Pool collects one round of the user's input. It keeps only a running
// SHA-512 and a few counters, never the raw events.
type Pool struct {
	mu      sync.Mutex
	h       hash.Hash
	kind    kind
	clock   func() time.Time
	started bool
	start   time.Time     // this process's clock at the first event
	local   time.Duration // ... and at the latest, since the first
	n       int
	steps   int // pointer steps of at least PointerGrain
	repeats int
	done    bool

	// pointer
	firstT, lastT  int64 // the events' own clock, microseconds
	path           float64
	havePrev       bool
	prevX, prevY   int64
	anchorX        int64 // where the current step started
	anchorY        int64
	prevDX, prevDY int64
	haveDelta      bool
	deltas         variety

	// keys
	esc          escState
	escAcc       int64
	seqLen       int
	utf8Left     int
	keyStart     time.Duration // when the current key's first byte came
	lastKeyStart time.Duration
	prevKey      int64
	haveKey      bool
	keysSeen     variety
	pairs        variety
}

// ErrNotEnough means the user should keep going.
var ErrNotEnough = errors.New("seedmix: not enough input yet")

// ErrTooRegular means the input repeats too much to be a person's.
var ErrTooRegular = errors.New("seedmix: input too regular (scripted, a pattern, or a held-down key)")

// ErrUsed means Sum or Discard was already called on this Pool.
var ErrUsed = errors.New("seedmix: pool already used")

// ErrTooMany means the Pool reached MaxPoolEvents without being ready.
var ErrTooMany = errors.New("seedmix: too many events")

var errWrongKind = errors.New("seedmix: wrong kind of event for this pool")

// NewPointerPool collects mouse or touch movement.
func NewPointerPool() *Pool { return newPool(pointer) }

// NewKeyPool collects keystroke timings (a terminal).
func NewKeyPool() *Pool { return newPool(keys) }

func newPool(k kind) *Pool {
	h := sha512.New()
	h.Write([]byte("seedmix-v1 events"))
	h.Write([]byte{byte(k)})
	p := &Pool{h: h, kind: k, clock: now}
	p.deltas.init()
	p.keysSeen.init()
	p.pairs.init()
	return p
}

// now is the clock. Tests replace it; it isn't randomness, only timing.
var now = time.Now

// stamp is this process's monotonic time since the first event, so a
// coarse event clock (browsers) still mixes in fine timing.
func (p *Pool) stamp() time.Duration {
	t := p.clock()
	if !p.started {
		p.start, p.started = t, true
	}
	p.local = t.Sub(p.start)
	return p.local
}

func (p *Pool) write(vals ...int64) {
	var b [8]byte
	for _, v := range vals {
		binary.BigEndian.PutUint64(b[:], uint64(v))
		p.h.Write(b[:])
	}
}

func (p *Pool) check(k kind) error {
	switch {
	case p.done:
		return ErrUsed
	case p.kind != k:
		return errWrongKind
	case p.n >= MaxPoolEvents:
		return ErrTooMany
	}
	return nil
}

// AddPointer adds one pointer or touch position. t is the event's own
// timestamp in microseconds (a browser's performance.now() × 1000).
func (p *Pool) AddPointer(x, y, t int64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.check(pointer); err != nil {
		return err
	}
	d := p.stamp()
	p.write(x, y, t, int64(d))
	if p.n == 0 {
		p.firstT = t
	}
	p.lastT = t
	if !p.havePrev {
		p.anchorX, p.anchorY = x, y
	} else {
		p.path += math.Min(math.Hypot(float64(x-p.prevX), float64(y-p.prevY)), MaxPointerStep)
		dx, dy := x-p.anchorX, y-p.anchorY
		if math.Hypot(float64(dx), float64(dy)) >= PointerGrain {
			if p.haveDelta && dx == p.prevDX && dy == p.prevDY {
				p.repeats++
			}
			p.deltas.add(dx, dy)
			p.prevDX, p.prevDY, p.haveDelta = dx, dy, true
			p.anchorX, p.anchorY = x, y
			p.steps++
		}
	}
	p.prevX, p.prevY, p.havePrev = x, y, true
	p.n++
	return nil
}

// AddKey adds one byte read from a raw terminal, timed by this process's
// clock. A key that sends several bytes (an arrow: ESC [ A; a function
// key; Alt plus a key; a UTF-8 character such as å) counts as one
// keystroke; all its bytes are hashed.
func (p *Pool) AddKey(b byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.check(keys); err != nil {
		return err
	}
	d := p.stamp()
	p.write(int64(b), int64(d), p.clock().UnixNano())
	p.keyByte(b, d)
	return nil
}

func (p *Pool) keyByte(b byte, d time.Duration) {
	if p.esc == inUTF8 && b&0xc0 != 0x80 {
		// Not a continuation byte: the character ends, and b starts a key.
		p.esc = escNone
		p.finishKey(p.seqID())
	}
	if p.esc == escNone {
		p.keyStart, p.seqLen, p.escAcc = d, 1, int64(b)
		switch {
		case b == 0x1b:
			p.esc = escStart
		case b >= 0xc2 && b <= 0xf4: // a UTF-8 lead byte
			p.esc, p.utf8Left = inUTF8, 1
			if b >= 0xe0 {
				p.utf8Left++
			}
			if b >= 0xf0 {
				p.utf8Left++
			}
		default:
			p.finishKey(int64(b))
		}
		return
	}
	p.seqLen++
	p.escAcc = p.escAcc*131 + int64(b)
	end := p.seqLen >= maxKeyBytes
	switch p.esc {
	case escStart:
		switch b {
		case '[':
			p.esc = escCSI
		case 'O':
			p.esc = escSS3
		default: // Alt plus a key
			end = true
		}
	case escCSI:
		end = end || (b >= 0x40 && b <= 0x7e) // the final byte
	case escSS3:
		end = true
	case inUTF8:
		p.utf8Left--
		end = end || p.utf8Left == 0
	}
	if end {
		p.esc = escNone
		p.finishKey(p.seqID())
	}
}

// seqID names a multi-byte key, apart from every single byte.
func (p *Pool) seqID() int64 { return -1 - (p.escAcc & 0x7fffffffffff) }

func (p *Pool) finishKey(id int64) {
	gap := p.keyStart - p.lastKeyStart
	p.lastKeyStart = p.keyStart
	if p.haveKey && gap < MinKeyGap {
		return // a paste: hashed, not counted
	}
	if p.haveKey {
		if id == p.prevKey {
			p.repeats++
		}
		p.pairs.add(p.prevKey, id)
	}
	p.keysSeen.add(id, 0)
	p.prevKey, p.haveKey = id, true
	p.n++
}

// Progress is between 0 and 1, for a progress bar.
func (p *Pool) Progress() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.progress()
}

func (p *Pool) progress() float64 {
	var parts []float64
	switch p.kind {
	case pointer:
		parts = []float64{
			float64(p.n) / MinPointerEvents,
			float64(time.Duration(p.lastT-p.firstT)*time.Microsecond) / float64(MinPointerSpan),
			float64(p.local) / float64(MinPointerSpan),
			p.path / MinPointerPath,
		}
	case keys:
		parts = []float64{
			float64(p.n) / MinKeyEvents,
			float64(p.local) / float64(MinKeySpan),
		}
	}
	m := 1.0
	for _, v := range parts {
		m = math.Min(m, v)
	}
	return math.Max(0, m)
}

// Ready reports whether the minimums are met: nil, ErrNotEnough,
// ErrTooRegular or ErrUsed.
func (p *Pool) Ready() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ready()
}

func (p *Pool) ready() error {
	if p.done {
		return ErrUsed
	}
	if p.progress() < 1 {
		return ErrNotEnough
	}
	// Checked only once the minimums are met, so a repeat early on doesn't
	// count against the user; more varied input dilutes repeats.
	switch p.kind {
	case pointer:
		if float64(p.repeats) > MaxPointerRepeatShare*float64(p.steps-1) ||
			p.deltas.count() < MinPointerDeltas {
			return ErrTooRegular
		}
	case keys:
		if float64(p.repeats) > MaxRepeatShare*float64(p.n-1) ||
			p.keysSeen.count() < MinKeyDistinct || p.pairs.count() < MinKeyPairs {
			return ErrTooRegular
		}
	}
	return nil
}

// Sum finishes the Pool and returns the user's input as an Input. The Pool
// can't be used again.
func (p *Pool) Sum() (*Input, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.ready(); err != nil {
		return nil, err
	}
	p.write(int64(p.n))
	in := &Input{b: new([PoolSize]byte), ok: true}
	p.h.Sum(in.b[:0])
	p.wipe()
	return in, nil
}

// Discard ends the Pool without a result (the user cancelled) and clears
// what it holds.
func (p *Pool) Discard() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.wipe()
}

// wipe clears the counters and the hash state. Go can't promise that no
// copy remains elsewhere in memory (D001, "What can't be covered").
func (p *Pool) wipe() {
	p.h.Reset()
	p.deltas.wipe()
	p.keysSeen.wipe()
	p.pairs.wipe()
	p.started, p.start, p.local, p.n, p.steps, p.repeats = false, time.Time{}, 0, 0, 0, 0
	p.firstT, p.lastT, p.path = 0, 0, 0
	p.havePrev, p.prevX, p.prevY, p.prevDX, p.prevDY, p.haveDelta = false, 0, 0, 0, 0, false
	p.anchorX, p.anchorY = 0, 0
	p.esc, p.escAcc, p.seqLen, p.utf8Left, p.prevKey, p.haveKey = escNone, 0, 0, 0, 0, false
	p.keyStart, p.lastKeyStart = 0, 0
	p.done = true
}

// Input is a finished Pool: the user's input, hashed. Pass it to Derive,
// NewDeviceSeed or DeviceSeed.Refresh as often as one ask needs, then Wipe
// it. A wiped Input, or one not made by Sum, is refused.
type Input struct {
	mu sync.Mutex
	b  *[PoolSize]byte // behind a pointer, so a copy of the Input is wiped with it
	ok bool
}

// ErrNoInput means the Input was wiped, or wasn't made by Pool.Sum.
var ErrNoInput = errors.New("seedmix: the user's input is missing or wiped")

// Wipe zeroes the Input. It can't be used afterwards.
func (in *Input) Wipe() {
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.b != nil {
		clear(in.b[:])
	}
	in.ok = false
}

func (in *Input) get(dst *[PoolSize]byte) error {
	if in == nil {
		return ErrNoInput
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if !in.ok || in.b == nil || allZero(in.b[:]) {
		return ErrNoInput
	}
	*dst = *in.b
	return nil
}

// Wipe zeroes b (key bytes from Derive) once it has been used.
func Wipe(b []byte) { clear(b) }

func allZero(b []byte) bool {
	var acc byte
	for _, v := range b {
		acc |= v
	}
	return acc == 0
}

// variety counts distinct values approximately, without keeping them: a
// 1024-bit set indexed by a hash with a per-pool random key.
type variety struct {
	seed maphash.Seed
	set  [16]uint64
}

func (v *variety) init() { v.seed = maphash.MakeSeed() }

func (v *variety) add(a, b int64) {
	var buf [16]byte
	binary.BigEndian.PutUint64(buf[:8], uint64(a))
	binary.BigEndian.PutUint64(buf[8:], uint64(b))
	i := maphash.Bytes(v.seed, buf[:]) % 1024
	v.set[i/64] |= 1 << (i % 64)
}

func (v *variety) count() int {
	n := 0
	for _, w := range v.set {
		n += bits.OnesCount64(w)
	}
	return n
}

func (v *variety) wipe() { clear(v.set[:]) }

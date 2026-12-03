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
//   - a Pool hashes raw user events as they arrive and refuses too few;
//   - a DeviceSeed, made once from a Pool and stored encrypted by the
//     product, covers keys made without asking; it ratchets after every use;
//   - Derive mixes fresh OS bytes, a Pool and/or a DeviceSeed into key
//     bytes, and keys.go builds each key type from them.
package seedmix

import (
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"hash"
	"math"
	"time"
)

// PoolSize is the size of a finished Pool's sum.
const PoolSize = 64

// Minimums. They are fixed, not entropy estimates (D019 rule 2).
const (
	MinPointerEvents = 256
	MinPointerSpan   = 2 * time.Second
	MinPointerPath   = 2000 // pixels
	MinKeyEvents     = 64
	MinKeySpan       = 3 * time.Second
	// MaxRepeatShare is the largest share of events that may repeat the
	// previous one (the same pointer delta, or the same key): it refuses a
	// scripted straight line or a held-down key.
	MaxRepeatShare = 0.25
)

type kind byte

const (
	pointer kind = 'P'
	keys    kind = 'K'
)

// Pool collects one round of the user's input. It keeps only a running
// SHA-512, never the raw events.
type Pool struct {
	h       hash.Hash
	kind    kind
	start   time.Time // local monotonic clock at the first event
	n       int
	repeats int

	// pointer
	firstT, lastT int64 // the event's own clock, microseconds
	path          float64
	havePrev      bool
	prevX, prevY  int64
	prevDX        int64
	prevDY        int64
	haveDelta     bool

	// keys
	prevKey   byte
	haveKey   bool
	lastLocal time.Duration

	done bool
}

// ErrNotEnough means the user should keep going.
var ErrNotEnough = errors.New("seedmix: not enough input yet")

// ErrTooRegular means the input repeats too much to be a person's.
var ErrTooRegular = errors.New("seedmix: input too regular (scripted or a held-down key)")

// ErrUsed means Sum was already called on this Pool.
var ErrUsed = errors.New("seedmix: pool already used")

// NewPointerPool collects mouse or touch movement.
func NewPointerPool() *Pool { return newPool(pointer) }

// NewKeyPool collects keystroke timings (a terminal).
func NewKeyPool() *Pool { return newPool(keys) }

func newPool(k kind) *Pool {
	h := sha512.New()
	h.Write([]byte("seedmix-v1 events"))
	h.Write([]byte{byte(k)})
	return &Pool{h: h, kind: k}
}

// local stamps every event with this process's own monotonic nanoseconds
// since the first event, so a coarse event clock (browsers) still mixes in
// fine timing.
func (p *Pool) local() time.Duration {
	t := now()
	if p.n == 0 {
		p.start = t
	}
	return t.Sub(p.start)
}

// now is the clock. Tests replace it; it isn't randomness, only timing.
var now = time.Now

func (p *Pool) write(vals ...int64) {
	var b [8]byte
	for _, v := range vals {
		binary.BigEndian.PutUint64(b[:], uint64(v))
		p.h.Write(b[:])
	}
}

// AddPointer adds one pointer or touch position. t is the event's own
// timestamp in microseconds (a browser's performance.now() × 1000).
func (p *Pool) AddPointer(x, y, t int64) {
	if p.done || p.kind != pointer {
		return
	}
	d := p.local()
	p.write(x, y, t, int64(d))
	if p.n == 0 {
		p.firstT = t
	}
	p.lastT = t
	if p.havePrev {
		dx, dy := x-p.prevX, y-p.prevY
		p.path += math.Hypot(float64(dx), float64(dy))
		if p.haveDelta && dx == p.prevDX && dy == p.prevDY {
			p.repeats++
		}
		p.prevDX, p.prevDY, p.haveDelta = dx, dy, true
	}
	p.prevX, p.prevY, p.havePrev = x, y, true
	p.n++
}

// AddKey adds one keystroke: the byte, timed by this process's clock.
func (p *Pool) AddKey(b byte) {
	if p.done || p.kind != keys {
		return
	}
	d := p.local()
	p.write(int64(b), int64(d), now().UnixNano())
	if p.haveKey && b == p.prevKey {
		p.repeats++
	}
	p.prevKey, p.haveKey = b, true
	p.lastLocal = d
	p.n++
}

// Progress is between 0 and 1, for a progress bar.
func (p *Pool) Progress() float64 {
	var parts []float64
	switch p.kind {
	case pointer:
		parts = []float64{
			float64(p.n) / MinPointerEvents,
			float64(time.Duration(p.lastT-p.firstT)*time.Microsecond) / float64(MinPointerSpan),
			p.path / MinPointerPath,
		}
	case keys:
		parts = []float64{
			float64(p.n) / MinKeyEvents,
			float64(p.lastLocal) / float64(MinKeySpan),
		}
	}
	m := 1.0
	for _, v := range parts {
		m = math.Min(m, v)
	}
	return math.Max(0, m)
}

// Ready reports whether the minimums are met: nil, ErrNotEnough or
// ErrTooRegular.
func (p *Pool) Ready() error {
	if p.done {
		return ErrUsed
	}
	if p.Progress() < 1 {
		return ErrNotEnough
	}
	// Checked only once the minimums are met, so a repeat early on doesn't
	// count against the user; more varied input dilutes repeats.
	if float64(p.repeats) > MaxRepeatShare*float64(p.n-1) {
		return ErrTooRegular
	}
	return nil
}

// Sum finishes the Pool and returns its 64 bytes. The Pool can't be used
// again.
func (p *Pool) Sum() ([]byte, error) {
	if err := p.Ready(); err != nil {
		return nil, err
	}
	p.write(int64(p.n))
	out := p.h.Sum(nil)
	p.h.Reset()
	p.done = true
	return out, nil
}

// Wipe zeroes b (a Pool sum, a key seed) once it has been used.
func Wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

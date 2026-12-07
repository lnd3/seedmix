package seedmix

import (
	"crypto/hkdf"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
)

// SeedSize is the size of a device seed.
const SeedSize = 64

// DeviceSeed is made once per device from the user's movement and kept,
// encrypted, by the product with its other secrets. Every Derive with it
// advances it (a counter, and a ratchet so a seed stolen later can't
// recompute earlier keys), so the product must save it again before using
// the key it got. A zero DeviceSeed, a wiped one, or a stored one of all
// zeros is refused.
type DeviceSeed struct {
	mu      sync.Mutex
	seed    [SeedSize]byte
	counter uint64
	ok      bool
}

// ErrNoSeed means the DeviceSeed was wiped, or wasn't made by NewDeviceSeed
// or UnmarshalBinary.
var ErrNoSeed = errors.New("seedmix: the device seed is missing or wiped")

// ErrReplacedRandom means something in the program replaced
// crypto/rand.Reader. seedmix won't use it: a replaced source is exactly
// the manipulated entropy it exists to prevent.
var ErrReplacedRandom = errors.New("seedmix: crypto/rand.Reader was replaced; refusing to use it")

const seedMagic = "seedmix-v1 device seed\x00"

// NewDeviceSeed makes a device seed from the user's input and fresh OS
// randomness.
func NewDeviceSeed(in *Input) (*DeviceSeed, error) {
	var pool [PoolSize]byte
	if err := in.get(&pool); err != nil {
		return nil, err
	}
	defer clear(pool[:])
	os := make([]byte, 64)
	defer Wipe(os)
	if err := osRandom(os); err != nil {
		return nil, err
	}
	ikm := concat(os, pool[:])
	defer Wipe(ikm)
	b, err := hkdf.Key(sha512.New, ikm, []byte("seedmix-v1 device seed"), "", SeedSize)
	if err != nil {
		return nil, err
	}
	d := &DeviceSeed{ok: true}
	copy(d.seed[:], b)
	Wipe(b)
	return d, nil
}

// MarshalBinary returns the seed to store. Encrypt it as the product's
// other secrets are.
func (d *DeviceSeed) MarshalBinary() ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.ok {
		return nil, ErrNoSeed
	}
	out := make([]byte, 0, len(seedMagic)+SeedSize+8)
	out = append(out, seedMagic...)
	out = append(out, d.seed[:]...)
	out = binary.BigEndian.AppendUint64(out, d.counter)
	return out, nil
}

// UnmarshalBinary reads a stored seed. A seed of all zeros (a wiped or
// blank store) is refused.
//
// Only load what MarshalBinary wrote for a seed from NewDeviceSeed: here,
// or on the user's machine with cmd/seedmix-seed for a server nobody can
// ask. Making the 64 bytes any other way (from crypto/rand, say) is
// forbidden: every key would then come from OS randomness alone, which
// seedmix can't detect once the bytes look random.
func (d *DeviceSeed) UnmarshalBinary(b []byte) error {
	if len(b) != len(seedMagic)+SeedSize+8 || string(b[:len(seedMagic)]) != seedMagic {
		return errors.New("seedmix: not a device seed")
	}
	s := b[len(seedMagic) : len(seedMagic)+SeedSize]
	if allZero(s) {
		return errors.New("seedmix: the stored device seed is all zeros")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	copy(d.seed[:], s)
	d.counter = binary.BigEndian.Uint64(b[len(seedMagic)+SeedSize:])
	d.ok = true
	return nil
}

// Counter is how many keys have been derived with this seed.
func (d *DeviceSeed) Counter() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.counter
}

// Wipe zeroes the seed in memory. It can't be used afterwards.
func (d *DeviceSeed) Wipe() {
	d.mu.Lock()
	defer d.mu.Unlock()
	clear(d.seed[:])
	d.counter = 0
	d.ok = false
}

// usable reports whether d can be used; d.mu must be held.
func (d *DeviceSeed) usable() error {
	if !d.ok || allZero(d.seed[:]) {
		return ErrNoSeed
	}
	return nil
}

// MaxDerive is the most Derive returns at once (HKDF-SHA-512's limit).
const MaxDerive = 255 * sha512.Size

// Derive returns n bytes of key material for purpose ("persona/identity",
// "notevault/device", ...).
//
//   - in: the user's input when they were just asked (long-lived keys);
//     nil for keys made without asking.
//   - d: the device seed; nil only before one exists, and then in is
//     required.
//
// Fresh OS randomness is always mixed in too. With d, Derive also advances
// d (and refreshes it with in when given): save d before using the key.
// Derive refuses a wiped Input or DeviceSeed, and a replaced
// crypto/rand.Reader.
func Derive(purpose string, n int, in *Input, d *DeviceSeed) ([]byte, error) {
	if purpose == "" || len(purpose) > 0xffff {
		return nil, errors.New("seedmix: a purpose is required")
	}
	if n < 1 || n > MaxDerive {
		return nil, fmt.Errorf("seedmix: can't derive %d bytes", n)
	}
	if in == nil && d == nil {
		// D019: never OS randomness alone where a user can be asked.
		return nil, errors.New("seedmix: needs the user's input or a device seed")
	}

	var pool [PoolSize]byte
	defer clear(pool[:])
	if in != nil {
		if err := in.get(&pool); err != nil {
			return nil, err
		}
	}
	if d != nil {
		d.mu.Lock()
		defer d.mu.Unlock()
		if err := d.usable(); err != nil {
			return nil, err
		}
	}

	os := make([]byte, 64)
	defer Wipe(os)
	if err := osRandom(os); err != nil {
		return nil, err
	}

	var zero [64]byte
	ikm := make([]byte, 0, 64+1+64+1+64)
	defer func() { Wipe(ikm) }()
	ikm = append(ikm, os...)
	if in != nil {
		ikm = append(ikm, 1)
		ikm = append(ikm, pool[:]...)
	} else {
		ikm = append(ikm, 0)
		ikm = append(ikm, zero[:]...)
	}
	var counter uint64
	if d != nil {
		ikm = append(ikm, 1)
		ikm = append(ikm, d.seed[:]...)
		counter = d.counter
	} else {
		ikm = append(ikm, 0)
		ikm = append(ikm, zero[:]...)
	}

	// The counter and the clock make every derivation distinct even if the
	// OS source returned constants and the seed were stolen.
	info := make([]byte, 0, 15+2+len(purpose)+16)
	info = append(info, "seedmix-v1 key\x00"...)
	info = binary.BigEndian.AppendUint16(info, uint16(len(purpose)))
	info = append(info, purpose...)
	info = binary.BigEndian.AppendUint64(info, counter)
	info = binary.BigEndian.AppendUint64(info, uint64(now().UnixNano()))

	out, err := hkdf.Key(sha512.New, ikm, []byte("seedmix-v1"), string(info), n)
	if err != nil {
		return nil, err
	}
	if d != nil {
		var p []byte
		if in != nil {
			p = pool[:]
		}
		if err := d.advance(p); err != nil {
			Wipe(out)
			return nil, err
		}
	}
	return out, nil
}

// advance ratchets the seed one step, mixing in fresh OS bytes and, when
// the user was just asked, their new input. d.mu must be held.
func (d *DeviceSeed) advance(pool []byte) error {
	os := make([]byte, 64)
	defer Wipe(os)
	if err := osRandom(os); err != nil {
		return err
	}
	ikm := concat(d.seed[:], os, pool)
	defer Wipe(ikm)
	b, err := hkdf.Key(sha512.New, ikm, []byte("seedmix-v1 ratchet"), "", SeedSize)
	if err != nil {
		return err
	}
	copy(d.seed[:], b)
	Wipe(b)
	d.counter++
	return nil
}

// Refresh mixes new user input into the seed without deriving a key.
func (d *DeviceSeed) Refresh(in *Input) error {
	var pool [PoolSize]byte
	if err := in.get(&pool); err != nil {
		return err
	}
	defer clear(pool[:])
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.usable(); err != nil {
		return err
	}
	return d.advance(pool[:])
}

func concat(parts ...[]byte) []byte {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := make([]byte, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

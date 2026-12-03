package seedmix

import (
	"crypto/hkdf"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"fmt"
)

// SeedSize is the size of a device seed.
const SeedSize = 64

// DeviceSeed is made once per device from the user's movement and kept,
// encrypted, by the product with its other secrets. Every Derive with it
// advances it (a counter, and a ratchet so a seed stolen later can't
// recompute earlier keys), so the product must save it again before using
// the key it got.
type DeviceSeed struct {
	seed    [SeedSize]byte
	counter uint64
}

const seedMagic = "seedmix-v1 device seed\x00"

// NewDeviceSeed makes a device seed from a finished Pool's sum and fresh OS
// randomness.
func NewDeviceSeed(pool []byte) (*DeviceSeed, error) {
	if len(pool) != PoolSize {
		return nil, errors.New("seedmix: a device seed needs the user's input (a Pool sum)")
	}
	os := make([]byte, 64)
	osRandom(os)
	defer Wipe(os)
	b, err := hkdf.Key(sha512.New, concat(os, pool), []byte("seedmix-v1 device seed"), "", SeedSize)
	if err != nil {
		return nil, err
	}
	d := &DeviceSeed{}
	copy(d.seed[:], b)
	Wipe(b)
	return d, nil
}

// MarshalBinary returns the seed to store. Encrypt it as the product's
// other secrets are.
func (d *DeviceSeed) MarshalBinary() ([]byte, error) {
	out := make([]byte, 0, len(seedMagic)+SeedSize+8)
	out = append(out, seedMagic...)
	out = append(out, d.seed[:]...)
	out = binary.BigEndian.AppendUint64(out, d.counter)
	return out, nil
}

// UnmarshalBinary reads a stored seed.
func (d *DeviceSeed) UnmarshalBinary(b []byte) error {
	if len(b) != len(seedMagic)+SeedSize+8 || string(b[:len(seedMagic)]) != seedMagic {
		return errors.New("seedmix: not a device seed")
	}
	copy(d.seed[:], b[len(seedMagic):])
	d.counter = binary.BigEndian.Uint64(b[len(seedMagic)+SeedSize:])
	return nil
}

// Counter is how many keys have been derived with this seed.
func (d *DeviceSeed) Counter() uint64 { return d.counter }

// Wipe zeroes the seed in memory.
func (d *DeviceSeed) Wipe() {
	Wipe(d.seed[:])
	d.counter = 0
}

// MaxDerive is the most Derive returns at once (HKDF-SHA-512's limit).
const MaxDerive = 255 * sha512.Size

// Derive returns n bytes of key material for purpose ("persona/identity",
// "notevault/device", ...).
//
//   - pool: a finished Pool's sum when the user was just asked (long-lived
//     keys); nil for keys made without asking.
//   - d: the device seed; nil only before one exists, and then pool is
//     required.
//
// Fresh OS randomness is always mixed in too. With d, Derive also advances
// d (and refreshes it with pool when given): save d before using the key.
func Derive(purpose string, n int, pool []byte, d *DeviceSeed) ([]byte, error) {
	if purpose == "" || len(purpose) > 0xffff {
		return nil, errors.New("seedmix: a purpose is required")
	}
	if n < 1 || n > MaxDerive {
		return nil, fmt.Errorf("seedmix: can't derive %d bytes", n)
	}
	if pool != nil && len(pool) != PoolSize {
		return nil, errors.New("seedmix: pool must be a Pool sum")
	}
	if pool == nil && d == nil {
		// D019: never OS randomness alone where a user can be asked.
		return nil, errors.New("seedmix: needs the user's input or a device seed")
	}

	os := make([]byte, 64)
	osRandom(os)
	defer Wipe(os)

	var zero [64]byte
	ikm := make([]byte, 0, 64+1+64+1+64)
	ikm = append(ikm, os...)
	if pool != nil {
		ikm = append(ikm, 1)
		ikm = append(ikm, pool...)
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
	defer Wipe(ikm)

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
		if err := d.advance(pool); err != nil {
			Wipe(out)
			return nil, err
		}
	}
	return out, nil
}

// advance ratchets the seed one step, mixing in fresh OS bytes and, when
// the user was just asked, their new input.
func (d *DeviceSeed) advance(pool []byte) error {
	os := make([]byte, 64)
	osRandom(os)
	defer Wipe(os)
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
func (d *DeviceSeed) Refresh(pool []byte) error {
	if len(pool) != PoolSize {
		return errors.New("seedmix: pool must be a Pool sum")
	}
	return d.advance(pool)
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

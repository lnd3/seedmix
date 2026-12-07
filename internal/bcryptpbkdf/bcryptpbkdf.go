// Package bcryptpbkdf is OpenBSD's bcrypt_pbkdf: the passphrase key
// derivation of OpenSSH's private key format ("bcrypt" in the file), on the
// standard library only. Blowfish is inside, as bcrypt uses it.
//
// Blowfish starts from tables that are the hexadecimal digits of pi. They
// aren't copied from anywhere: piWords computes pi (Machin's formula) the
// first time they're needed. No parameter here comes from a third party.
package bcryptpbkdf

import (
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"math/big"
	"sync"
)

type state struct {
	p [18]uint32
	s [4][256]uint32
}

var (
	initOnce sync.Once
	initial  state
)

func initialState() state {
	initOnce.Do(func() {
		w := piWords(18 + 4*256)
		copy(initial.p[:], w[:18])
		for i := range initial.s {
			copy(initial.s[i][:], w[18+256*i:])
		}
	})
	return initial
}

// piWords returns the first n 32-bit words of pi's fractional part:
// 0x243F6A88, 0x85A308D3, ...
func piWords(n int) []uint32 {
	bits := uint(32*n + 64) // 64 guard bits absorb the truncation below
	unity := new(big.Int).Lsh(big.NewInt(1), bits)
	// pi = 16·atan(1/5) − 4·atan(1/239)
	pi := new(big.Int).Mul(atanInv(5, unity), big.NewInt(16))
	pi.Sub(pi, new(big.Int).Mul(atanInv(239, unity), big.NewInt(4)))
	pi.Sub(pi, new(big.Int).Lsh(big.NewInt(3), bits)) // the fraction only
	pi.Rsh(pi, 64)
	b := pi.FillBytes(make([]byte, 4*n))
	w := make([]uint32, n)
	for i := range w {
		w[i] = binary.BigEndian.Uint32(b[4*i:])
	}
	return w
}

// atanInv is atan(1/x) · unity, by its Taylor series.
func atanInv(x int64, unity *big.Int) *big.Int {
	sum, term := new(big.Int), new(big.Int)
	power := new(big.Int).Quo(unity, big.NewInt(x))
	xx := big.NewInt(x * x)
	for k := int64(0); power.Sign() != 0; k++ {
		term.Quo(power, big.NewInt(2*k+1))
		if k%2 == 0 {
			sum.Add(sum, term)
		} else {
			sum.Sub(sum, term)
		}
		power.Quo(power, xx)
	}
	return sum
}

func (c *state) f(x uint32) uint32 {
	return ((c.s[0][x>>24] + c.s[1][x>>16&0xff]) ^ c.s[2][x>>8&0xff]) + c.s[3][x&0xff]
}

// encipher is one Blowfish block.
func (c *state) encipher(l, r uint32) (uint32, uint32) {
	l ^= c.p[0]
	for i := 1; i <= 16; i += 2 {
		r ^= c.f(l) ^ c.p[i]
		l ^= c.f(r) ^ c.p[i+1]
	}
	r ^= c.p[17]
	return r, l
}

// stream2word reads 4 bytes of data at *j as one word, wrapping around.
func stream2word(data []byte, j *int) uint32 {
	var w uint32
	for i := 0; i < 4; i++ {
		if *j >= len(data) {
			*j = 0
		}
		w = w<<8 | uint32(data[*j])
		*j++
	}
	return w
}

// expand0 is Blowfish's key schedule (Blowfish_expand0state).
func (c *state) expand0(key []byte) {
	j := 0
	for i := range c.p {
		c.p[i] ^= stream2word(key, &j)
	}
	var l, r uint32
	for i := 0; i < 18; i += 2 {
		l, r = c.encipher(l, r)
		c.p[i], c.p[i+1] = l, r
	}
	for i := range c.s {
		for k := 0; k < 256; k += 2 {
			l, r = c.encipher(l, r)
			c.s[i][k], c.s[i][k+1] = l, r
		}
	}
}

// expand is the salted key schedule (Blowfish_expandstate).
func (c *state) expand(data, key []byte) {
	j := 0
	for i := range c.p {
		c.p[i] ^= stream2word(key, &j)
	}
	j = 0
	var l, r uint32
	for i := 0; i < 18; i += 2 {
		l ^= stream2word(data, &j)
		r ^= stream2word(data, &j)
		l, r = c.encipher(l, r)
		c.p[i], c.p[i+1] = l, r
	}
	for i := range c.s {
		for k := 0; k < 256; k += 2 {
			l ^= stream2word(data, &j)
			r ^= stream2word(data, &j)
			l, r = c.encipher(l, r)
			c.s[i][k], c.s[i][k+1] = l, r
		}
	}
}

var magic = []byte("OxychromaticBlowfishSwatDynamite")

// bcryptHash is bcrypt_pbkdf's inner hash: 32 bytes from SHA-512s of the
// passphrase and the salt.
func bcryptHash(out *[32]byte, sha2pass, sha2salt []byte) {
	c := initialState()
	defer func() { c = state{} }()
	c.expand(sha2salt, sha2pass)
	for i := 0; i < 64; i++ {
		c.expand0(sha2salt)
		c.expand0(sha2pass)
	}
	var cdata [8]uint32
	j := 0
	for i := range cdata {
		cdata[i] = stream2word(magic, &j)
	}
	for i := 0; i < 64; i++ {
		for b := 0; b < 8; b += 2 {
			cdata[b], cdata[b+1] = c.encipher(cdata[b], cdata[b+1])
		}
	}
	for i, w := range cdata {
		binary.LittleEndian.PutUint32(out[4*i:], w)
	}
}

// SelfTest runs one of OpenBSD's known answers (3 rounds, a few
// milliseconds), so a program can refuse to encrypt with a broken build.
func SelfTest() error {
	k, err := Key([]byte("passwordy\x00PASSWORD\x00"), []byte("salty\x00SALT\x00"), 3, 32)
	if err != nil {
		return err
	}
	want := [32]byte{0x7f, 0x31, 0x0b, 0xd3, 0xe7, 0x8c, 0x32, 0x80, 0xc5, 0x9c, 0xe4, 0x59, 0x52, 0x11, 0xa2, 0x92,
		0x8e, 0x8d, 0x4e, 0xc7, 0x44, 0xc1, 0xed, 0x2e, 0xfc, 0x9f, 0x76, 0x4e, 0x33, 0x88, 0xe0, 0xad}
	if [32]byte(k) != want {
		return errors.New("bcryptpbkdf: self-test failed")
	}
	return nil
}

// Key derives keyLen bytes from a passphrase, as OpenSSH does for an
// encrypted private key (rounds is ssh-keygen's -a).
func Key(pass, salt []byte, rounds, keyLen int) ([]byte, error) {
	if rounds < 1 || len(pass) == 0 || len(salt) == 0 || len(salt) > 1<<20 || keyLen < 1 || keyLen > 32*32 {
		return nil, errors.New("bcryptpbkdf: bad parameters")
	}
	stride := (keyLen + 31) / 32
	amt := (keyLen + stride - 1) / stride
	sha2pass := sha512.Sum512(pass)
	defer clear(sha2pass[:])
	key := make([]byte, keyLen)
	countSalt := make([]byte, len(salt)+4)
	copy(countSalt, salt)
	var tmp, out [32]byte
	defer clear(tmp[:])
	defer clear(out[:])

	for count, left := 1, keyLen; left > 0; count++ {
		binary.BigEndian.PutUint32(countSalt[len(salt):], uint32(count))
		sha2salt := sha512.Sum512(countSalt)
		bcryptHash(&tmp, sha2pass[:], sha2salt[:])
		out = tmp
		for i := 1; i < rounds; i++ {
			sha2salt = sha512.Sum512(tmp[:])
			bcryptHash(&tmp, sha2pass[:], sha2salt[:])
			for k := range out {
				out[k] ^= tmp[k]
			}
		}
		amt = min(amt, left)
		i := 0
		for ; i < amt; i++ {
			dest := i*stride + count - 1
			if dest >= keyLen {
				break
			}
			key[dest] = out[i]
		}
		left -= i
	}
	return key, nil
}

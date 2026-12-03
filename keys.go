package seedmix

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mlkem"
	"errors"
	"math/big"
	"strconv"
)

// Each key is built from Derive's bytes with a seed-based constructor:
// since Go 1.26, GenerateKey ignores a random reader it's given (D019
// rule 4). pool and d are as for Derive.

// Ed25519 makes an Ed25519 key.
func Ed25519(purpose string, pool []byte, d *DeviceSeed) (ed25519.PrivateKey, error) {
	b, err := Derive(purpose, ed25519.SeedSize, pool, d)
	if err != nil {
		return nil, err
	}
	defer Wipe(b)
	return ed25519.NewKeyFromSeed(b), nil
}

// X25519 makes an X25519 key.
func X25519(purpose string, pool []byte, d *DeviceSeed) (*ecdh.PrivateKey, error) {
	b, err := Derive(purpose, 32, pool, d)
	if err != nil {
		return nil, err
	}
	defer Wipe(b)
	return ecdh.X25519().NewPrivateKey(b)
}

// P256 makes an ECDSA P-256 key. A value outside the curve's range (about
// one in 2^32) is drawn again.
func P256(purpose string, pool []byte, d *DeviceSeed) (*ecdsa.PrivateKey, error) {
	for i := 0; i < 8; i++ {
		p := purpose
		if i > 0 {
			p = purpose + "#" + strconv.Itoa(i)
		}
		b, err := Derive(p, 32, pool, d)
		if err != nil {
			return nil, err
		}
		k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), b)
		Wipe(b)
		if err == nil {
			return k, nil
		}
	}
	return nil, errors.New("seedmix: no valid P-256 key in 8 draws")
}

// MLKEM768 makes an ML-KEM-768 decapsulation key.
func MLKEM768(purpose string, pool []byte, d *DeviceSeed) (*mlkem.DecapsulationKey768, error) {
	b, err := Derive(purpose, mlkem.SeedSize, pool, d)
	if err != nil {
		return nil, err
	}
	defer Wipe(b)
	return mlkem.NewDecapsulationKey768(b)
}

// secp256k1's group order.
var secp256k1N, _ = new(big.Int).SetString("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEBAAEDCE6AF48A03BBFD25E8CD0364141", 16)

// Secp256k1 returns a 32-byte secp256k1 private key (persona, nostr): 40
// bytes reduced mod n−1, plus 1, so it's never zero and the bias is
// negligible. Build the key with btcec.PrivKeyFromBytes.
func Secp256k1(purpose string, pool []byte, d *DeviceSeed) ([]byte, error) {
	b, err := Derive(purpose, 40, pool, d)
	if err != nil {
		return nil, err
	}
	defer Wipe(b)
	k := new(big.Int).SetBytes(b)
	k.Mod(k, new(big.Int).Sub(secp256k1N, big.NewInt(1)))
	k.Add(k, big.NewInt(1))
	out := make([]byte, 32)
	k.FillBytes(out)
	k.SetInt64(0)
	return out, nil
}

// AgeX25519 returns an age X25519 identity ("AGE-SECRET-KEY-1…") for
// age.ParseX25519Identity. age has no public from-bytes constructor.
func AgeX25519(purpose string, pool []byte, d *DeviceSeed) (string, error) {
	return ageIdentity("AGE-SECRET-KEY-", purpose, pool, d)
}

// AgeHybrid returns an age ML-KEM-768 + X25519 identity
// ("AGE-SECRET-KEY-PQ-1…") for age.ParseHybridIdentity (age v1.3+). Its
// secret is a 32-byte seed.
func AgeHybrid(purpose string, pool []byte, d *DeviceSeed) (string, error) {
	return ageIdentity("AGE-SECRET-KEY-PQ-", purpose, pool, d)
}

func ageIdentity(hrp, purpose string, pool []byte, d *DeviceSeed) (string, error) {
	b, err := Derive(purpose, 32, pool, d)
	if err != nil {
		return "", err
	}
	defer Wipe(b)
	return bech32Encode(hrp, b)
}

//go:build go1.27

package seedmix

import "crypto/mldsa"

// MLDSA65 makes an ML-DSA-65 key (Go 1.27+). Its private key is a 32-byte
// seed, so it fits on paper like an Ed25519 seed (hearth D007).
func MLDSA65(purpose string, pool []byte, d *DeviceSeed) (*mldsa.PrivateKey, error) {
	b, err := Derive(purpose, mldsa.PrivateKeySize, pool, d)
	if err != nil {
		return nil, err
	}
	defer Wipe(b)
	return mldsa.NewPrivateKey(mldsa.MLDSA65(), b)
}

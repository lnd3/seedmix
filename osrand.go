//go:build !seedmix_brokenrand

package seedmix

import "crypto/rand"

// osRandom fills b from the operating system. It can't be replaced at run
// time; only the seedmix_brokenrand build tag (tests) swaps it.
func osRandom(b []byte) {
	rand.Read(b) // never fails since Go 1.24; it crashes the program instead
}

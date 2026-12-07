//go:build !seedmix_brokenrand

package seedmix

import (
	"crypto/rand"
	"io"
	"reflect"
)

// osRandom fills b from the operating system. Any package in the program
// can replace crypto/rand.Reader, and crypto/rand.Read then reads from the
// replacement. So osRandom takes the Reader once, refuses it unless it is
// Go's own default (a type only the standard library can make), and reads
// from that same value. Only the seedmix_brokenrand build tag (tests)
// swaps the source.
func osRandom(b []byte) error {
	r := rand.Reader
	if !isDefaultReader(r) {
		return ErrReplacedRandom
	}
	_, err := io.ReadFull(r, b)
	return err
}

// isDefaultReader reports whether r is Go's default crypto/rand.Reader,
// crypto/internal/rand.reader, which reads the OS through the standard
// library's own generator. Code outside the standard library can't make a
// value of that type. If a Go release renames it, every call fails loudly
// (TestOSRandomIsTheDefault), never silently.
func isDefaultReader(r io.Reader) bool {
	if r == nil {
		return false
	}
	t := reflect.TypeOf(r)
	return t.PkgPath() == "crypto/internal/rand" && t.Name() == "reader"
}

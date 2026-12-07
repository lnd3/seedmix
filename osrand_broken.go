//go:build seedmix_brokenrand

package seedmix

import "testing"

// A crippled OS source for tests only (go test -tags seedmix_brokenrand):
// it returns zeros, so the tests can show the user's input and the device
// seed still make keys unpredictable. Outside a test binary it refuses to
// run, so GOFLAGS=-tags=seedmix_brokenrand can't slip into a real build.
func osRandom(b []byte) error {
	if !testing.Testing() {
		panic("seedmix: built with seedmix_brokenrand outside tests")
	}
	clear(b)
	return nil
}

// BrokenRandomForTests lets a test confirm it was built with the tag.
const BrokenRandomForTests = true

//go:build seedmix_brokenrand

package seedmix

// A crippled OS source for tests only (go test -tags seedmix_brokenrand):
// it returns zeros, so the tests can show the user's input and the device
// seed still make keys unpredictable.
func osRandom(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// BrokenRandomForTests lets a test confirm it was built with the tag.
const BrokenRandomForTests = true

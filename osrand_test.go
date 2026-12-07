//go:build !seedmix_brokenrand

package seedmix

import (
	"bytes"
	"crypto/rand"
	"testing"
)

type zeroReader struct{}

func (zeroReader) Read(b []byte) (int, error) { clear(b); return len(b), nil }

func TestOSRandomIsTheDefault(t *testing.T) {
	b := make([]byte, 64)
	if err := osRandom(b); err != nil {
		t.Fatalf("Go's own crypto/rand.Reader not recognised (a new Go release?): %v", err)
	}
	if allZero(b) {
		t.Fatal("the OS source gave zeros")
	}
}

// Finding 2: any package could replace crypto/rand.Reader.
func TestRefusesAReplacedReader(t *testing.T) {
	in := readyPointerPool(t, 20)
	d, _ := NewDeviceSeed(in)
	old := rand.Reader
	defer func() { rand.Reader = old }()

	for _, r := range []any{zeroReader{}, &zeroReader{}, bytes.NewReader(make([]byte, 1<<16))} {
		rand.Reader = r.(interface{ Read([]byte) (int, error) })
		if _, err := Derive("x", 32, in, d); err != ErrReplacedRandom {
			t.Errorf("%T: Derive %v", r, err)
		}
		if _, err := NewDeviceSeed(in); err != ErrReplacedRandom {
			t.Errorf("%T: NewDeviceSeed %v", r, err)
		}
		if err := d.Refresh(in); err != ErrReplacedRandom {
			t.Errorf("%T: Refresh %v", r, err)
		}
	}
	if d.Counter() != 0 {
		t.Fatal("a refused derivation still advanced the seed")
	}
}

//go:build go1.27

package seedmix

import (
	"crypto/mldsa"
	"testing"
)

func TestMLDSA65(t *testing.T) {
	d, _ := NewDeviceSeed(readyPointerPool(t, 9))
	k, err := MLDSA65("test/mldsa", nil, d)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := k.Sign(nil, []byte("m"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := mldsa.Verify(k.PublicKey(), []byte("m"), sig, nil); err != nil {
		t.Fatal(err)
	}
}

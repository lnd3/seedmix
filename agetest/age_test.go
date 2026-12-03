// Package agetest checks seedmix's age identities with the real age
// library. It's a separate module so seedmix itself depends on nothing but
// the standard library and x/term.
package agetest

import (
	"bytes"
	"io"
	"testing"

	"filippo.io/age"
	"github.com/lnd3/seedmix"
)

func TestAgeParsesAndRoundTrips(t *testing.T) {
	d := testSeed(t)
	xs, err := seedmix.AgeX25519("test/age", nil, d)
	if err != nil {
		t.Fatal(err)
	}
	x, err := age.ParseX25519Identity(xs)
	if err != nil {
		t.Fatalf("age rejects the X25519 identity: %v", err)
	}
	hs, err := seedmix.AgeHybrid("test/age-pq", nil, d)
	if err != nil {
		t.Fatal(err)
	}
	h, err := age.ParseHybridIdentity(hs)
	if err != nil {
		t.Fatalf("age rejects the hybrid identity: %v", err)
	}
	if h.String() != hs || x.String() != xs {
		t.Fatal("age re-encodes the identity differently")
	}
	for _, c := range []struct {
		r age.Recipient
		i age.Identity
	}{{x.Recipient(), x}, {h.Recipient(), h}} {
		var buf bytes.Buffer
		w, err := age.Encrypt(&buf, c.r)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte("secret"))
		w.Close()
		r, err := age.Decrypt(&buf, c.i)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(r)
		if string(got) != "secret" {
			t.Fatal("round trip failed")
		}
	}
}

func testSeed(t *testing.T) *seedmix.DeviceSeed {
	pp := seedmix.NewPointerPool()
	x, y := int64(0), int64(0)
	for i := int64(0); i < 400; i++ {
		x += (i*7)%41 - 20
		y += (i*13)%37 - 18
		pp.AddPointer(x, y, i*10_000)
	}
	sum, err := pp.Sum()
	if err != nil {
		t.Fatal(err)
	}
	d, err := seedmix.NewDeviceSeed(sum)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

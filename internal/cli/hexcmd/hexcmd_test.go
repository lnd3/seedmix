package hexcmd

import (
	"bytes"
	"encoding/hex"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/lnd3/seedmix"
)

// handInput is a real Input from a hand-like walk, as the pool accepts it.
// The pool also wants real time to pass (MinPointerSpan on its own clock),
// so this takes about 2.4 s; the tests using it run in parallel.
func handInput(t *testing.T) *seedmix.Input {
	t.Helper()
	t.Parallel()
	p := seedmix.NewPointerPool()
	r := rand.New(rand.NewSource(1))
	x, y := int64(500), int64(300)
	for i := range 400 {
		x += int64(r.Intn(41) - 20)
		y += int64(r.Intn(41) - 20)
		if err := p.AddPointer(x, y, int64(i)*10_000); err != nil {
			t.Fatal(err)
		}
		time.Sleep(6 * time.Millisecond)
	}
	in, err := p.Sum()
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func TestGenerate(t *testing.T) {
	in := handInput(t)
	defer in.Wipe()
	for _, size := range []int{1, 16, 32, 100} {
		var out bytes.Buffer
		if err := generate(&out, in, size, 5); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
		if len(lines) != 5 {
			t.Fatalf("size %d: %d lines, want 5", size, len(lines))
		}
		seen := map[string]bool{}
		for _, l := range lines {
			if len(l) != 2*size || strings.ToLower(l) != l {
				t.Fatalf("size %d: %q isn't %d lowercase hex characters", size, l, 2*size)
			}
			if _, err := hex.DecodeString(l); err != nil {
				t.Fatalf("size %d: %q: %v", size, l, err)
			}
			if size >= 8 && seen[l] {
				t.Fatalf("size %d: %q twice", size, l)
			}
			seen[l] = true
		}
	}
}

// The same input twice gives different strings: fresh OS randomness goes
// into every one.
func TestSameInputDifferentStrings(t *testing.T) {
	in := handInput(t)
	defer in.Wipe()
	var a, b bytes.Buffer
	if err := generate(&a, in, 32, 1); err != nil {
		t.Fatal(err)
	}
	if err := generate(&b, in, 32, 1); err != nil {
		t.Fatal(err)
	}
	if a.String() == b.String() {
		t.Fatal("same string twice from the same input")
	}
	in.Wipe()
	if err := generate(&bytes.Buffer{}, in, 32, 1); err == nil {
		t.Fatal("a wiped input was used")
	}
}

func TestParseArgs(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		bytes string
		count int
		ok    bool
	}{
		{"32", 1, true}, {"1", 1000, true}, {"16320", 1, true},
		{"0", 1, false}, {"-1", 1, false}, {"16321", 1, false}, {"x", 1, false}, {"3.5", 1, false},
		{"32", 0, false}, {"32", 1001, false},
	} {
		if _, err := parseArgs(c.bytes, c.count); (err == nil) != c.ok {
			t.Errorf("parseArgs(%q, %d): %v", c.bytes, c.count, err)
		}
	}
}

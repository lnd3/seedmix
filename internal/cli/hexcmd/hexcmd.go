// Package hexcmd is `seedmix hex`: random hex strings from the OS's
// randomness mixed with the user's own typing (or mouse movement with
// -mouse), for passwords, tokens and test keys.
//
//	seedmix hex 32          one string of 32 bytes (64 hex characters)
//	seedmix hex -n 5 16     five strings of 16 bytes, from one round of typing
//
// The length is in bytes, as `openssl rand -hex`. The user is asked
// every time (D001: long-lived secrets come from a fresh ask, never from
// a stored device seed); -n makes one ask serve a batch. Each string is
// its own Derive, with fresh OS randomness, so the strings are
// independent. The strings go to standard output, one per line; prompts
// and the progress bar go to standard error.
package hexcmd

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"

	"github.com/lnd3/seedmix"
	"github.com/lnd3/seedmix/page"
	"github.com/lnd3/seedmix/term"
)

// purpose is Derive's label for these strings.
const purpose = "seedmix/hex"

// MaxCount is the most strings one run makes.
const MaxCount = 1000

// Main runs the tool with args (without the program name) and returns the
// exit code. name is how the tool is called in messages.
func Main(name string, args []string) int {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	count := fs.Int("n", 1, "how many strings to make, from one round of typing")
	mouse := fs.Bool("mouse", false, "collect mouse movement on a local page instead of random typing")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: %s [-n COUNT] [-mouse] BYTES\n\n"+
			"Prints COUNT random hex strings of BYTES bytes each (2×BYTES characters).\n\n", name)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	size, err := parseArgs(fs.Arg(0), *count)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		return 2
	}
	if err := run(os.Stdout, size, *count, !*mouse); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		return 1
	}
	return 0
}

func parseArgs(bytes string, count int) (int, error) {
	size, err := strconv.Atoi(bytes)
	if err != nil || size < 1 || size > seedmix.MaxDerive {
		return 0, fmt.Errorf("BYTES must be a whole number from 1 to %d", seedmix.MaxDerive)
	}
	if count < 1 || count > MaxCount {
		return 0, fmt.Errorf("-n must be from 1 to %d", MaxCount)
	}
	return size, nil
}

func run(w io.Writer, size, count int, keys bool) error {
	why := "a random hex string"
	if count > 1 {
		why = fmt.Sprintf("%d random hex strings", count)
	}
	var in *seedmix.Input
	var err error
	if keys {
		in, err = term.Collect(os.Stdin, os.Stderr, why)
	} else {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		in, err = page.Collect(ctx, os.Stderr, why)
		stop()
	}
	if err != nil {
		return err
	}
	defer in.Wipe()
	return generate(w, in, size, count)
}

// generate writes count strings of size bytes, hex-encoded, one per line.
func generate(w io.Writer, in *seedmix.Input, size, count int) error {
	line := make([]byte, 2*size+1)
	defer seedmix.Wipe(line)
	for range count {
		b, err := seedmix.Derive(purpose, size, in, nil)
		if err != nil {
			return err
		}
		hex.Encode(line, b)
		seedmix.Wipe(b)
		line[2*size] = '\n'
		if _, err := w.Write(line); err != nil {
			return err
		}
	}
	return nil
}

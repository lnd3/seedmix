// Command seedmix-seed makes a device seed from the user's random typing
// (or mouse movement with -mouse), for a machine that has nobody to ask:
// hearth-serve,
// ephemnetd, cinder's relay (D001, "Headless machines").
//
// The seed goes to standard output, so it can travel straight to the
// server without touching this machine's disk:
//
//	seedmix-seed | ssh SERVER 'umask 077; cat > /path/the/product/reads'
//
// ssh starts at the same time and shares the terminal, so this suits key
// logins; if ssh asks for a password, use -o FILE and copy it instead.
//
// The product loads it with DeviceSeed.UnmarshalBinary, and stores it again
// (encrypted, as its other secrets) after every key it derives, since the
// seed ratchets. A device seed must only ever come from NewDeviceSeed: one
// made any other way (from crypto/rand, say) gives keys from OS randomness
// alone.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/lnd3/seedmix"
	"github.com/lnd3/seedmix/page"
	"github.com/lnd3/seedmix/term"
	xterm "golang.org/x/term"
)

func main() {
	mouse := flag.Bool("mouse", false, "collect mouse movement on a local page instead of random typing")
	out := flag.String("o", "", "write to this file (mode 0600, never replacing one) instead of standard output")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: seedmix-seed [-mouse] [-o FILE] | ssh SERVER 'umask 077; cat > SEEDFILE'\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(!*mouse, *out); err != nil {
		fmt.Fprintln(os.Stderr, "seedmix-seed:", err)
		os.Exit(1)
	}
}

func run(keys bool, out string) error {
	if out == "" && xterm.IsTerminal(int(os.Stdout.Fd())) {
		return errors.New("the seed is binary: pipe it to the server (see -h), or give -o FILE")
	}
	if out != "" {
		if _, err := os.Lstat(out); err == nil {
			return fmt.Errorf("%s already exists; not overwriting it", out)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var in *seedmix.Input
	var err error
	if keys {
		in, err = term.Collect(os.Stdin, os.Stderr, "a device seed")
	} else {
		in, err = page.Collect(ctx, os.Stderr, "a device seed")
	}
	if err != nil {
		return err
	}
	defer in.Wipe()

	d, err := seedmix.NewDeviceSeed(in)
	if err != nil {
		return err
	}
	defer d.Wipe()
	b, err := d.MarshalBinary()
	if err != nil {
		return err
	}
	defer seedmix.Wipe(b)

	if out == "" {
		_, err = os.Stdout.Write(b)
		return err
	}
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(out)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Wrote %s. Install it on the server, then delete this copy.\n", out)
	return nil
}

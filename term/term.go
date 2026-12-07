// Package term asks for random typing in a terminal and returns the
// user's input as a seedmix Input. It's for command lines and setup steps
// without a browser (D019): the keystrokes' bytes and nanosecond timings
// are what count.
package term

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lnd3/seedmix"
	xterm "golang.org/x/term"
)

// ErrCancelled means the user pressed Ctrl-C or the input ended.
var ErrCancelled = errors.New("seedmix: cancelled")

// Collect puts the terminal in raw mode and reads keystrokes from in until
// the minimums are met, drawing progress on out. why says what the
// randomness is for ("your persona identity").
func Collect(in *os.File, out io.Writer, why string) (*seedmix.Input, error) {
	fd := int(in.Fd())
	if !xterm.IsTerminal(fd) {
		return nil, errors.New("seedmix: random typing needs a terminal")
	}
	old, err := xterm.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	defer xterm.Restore(fd, old)

	fmt.Fprintf(out, "Creating %s.\r\nType random keys, varied and unevenly timed, until the bar is full.\r\n", why)
	pool := seedmix.NewKeyPool()
	buf := make([]byte, 1)
	defer seedmix.Wipe(buf)
	cancel := func() (*seedmix.Input, error) {
		pool.Discard()
		fmt.Fprint(out, "\r\n")
		return nil, ErrCancelled
	}
	for {
		if _, err := in.Read(buf); err != nil {
			return cancel()
		}
		if buf[0] == 3 || buf[0] == 4 { // Ctrl-C, Ctrl-D
			return cancel()
		}
		if err := pool.AddKey(buf[0]); err != nil {
			pool.Discard()
			fmt.Fprint(out, "\r\n")
			return nil, err
		}
		switch err := pool.Ready(); err {
		case nil:
			fmt.Fprintf(out, "\r%s done. Stop typing, then press Enter.\r\n", bar(1))
			// Keys typed after the bar filled are still waiting in the
			// terminal; the next prompt (a passphrase, the shell) would
			// read them.
			buf[0] = 0
			for buf[0] != '\r' && buf[0] != '\n' && buf[0] != 3 {
				if _, err := in.Read(buf); err != nil {
					break
				}
			}
			return pool.Sum()
		case seedmix.ErrTooRegular:
			fmt.Fprintf(out, "\r%s too regular: more different keys  ", bar(1))
		default:
			fmt.Fprintf(out, "\r%s                        ", bar(pool.Progress()))
		}
	}
}

func bar(p float64) string {
	const width = 30
	n := int(p * width)
	if n > width {
		n = width
	}
	return "[" + strings.Repeat("#", n) + strings.Repeat(".", width-n) + "]"
}

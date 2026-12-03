// Package term asks for random typing in a terminal and returns a finished
// seedmix Pool sum. It's for command lines and setup steps without a
// browser (D019): the keystrokes' bytes and nanosecond timings are what
// count.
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
func Collect(in *os.File, out io.Writer, why string) ([]byte, error) {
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
	for {
		if _, err := in.Read(buf); err != nil {
			fmt.Fprint(out, "\r\n")
			return nil, ErrCancelled
		}
		if buf[0] == 3 || buf[0] == 4 { // Ctrl-C, Ctrl-D
			fmt.Fprint(out, "\r\n")
			return nil, ErrCancelled
		}
		pool.AddKey(buf[0])
		switch err := pool.Ready(); err {
		case nil:
			fmt.Fprintf(out, "\r%s done\r\n", bar(1))
			return pool.Sum()
		case seedmix.ErrTooRegular:
			fmt.Fprintf(out, "\r%s too regular: vary the keys  ", bar(1))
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

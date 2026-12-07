// Command seedmix-sshkey makes an Ed25519 SSH key from the OS's randomness
// mixed with the user's own: mouse movement on a local page, or random
// typing with -keys (superplan D019, P025).
//
// ssh-keygen can't take outside randomness, so this tool makes the key
// itself. An Ed25519 key is a 32-byte random seed, so a seed from seedmix
// gives exactly the key ssh-keygen would make from its own. ssh-keygen
// then does the rest:
//   - it reads the new file back (ssh-keygen -y), so the format is checked
//     by OpenSSH itself;
//   - it adds the passphrase (ssh-keygen -p -a ROUNDS);
//   - it prints the fingerprint.
//
// The unencrypted key only ever exists in memory: a private directory under
// /dev/shm (RAM), removed afterwards.
package main

import (
	"context"
	"crypto/ed25519"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lnd3/seedmix"
	"github.com/lnd3/seedmix/term"
)

const purpose = "ssh/ed25519"

func main() {
	file := flag.String("f", "", "where to write the key, e.g. ~/.ssh/id_ed25519_bh3 (the .pub goes next to it)")
	comment := flag.String("C", defaultComment(), "comment on the key")
	keys := flag.Bool("keys", false, "collect random typing in the terminal instead of mouse movement")
	rounds := flag.Int("a", 100, "passphrase KDF rounds for ssh-keygen -p")
	noPass := flag.Bool("no-passphrase", false, "leave the key without a passphrase (not recommended)")
	tmp := flag.String("tmp", "/dev/shm", "a RAM-backed directory for the unencrypted key while ssh-keygen adds the passphrase")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: seedmix-sshkey -f FILE [-C comment] [-keys] [-a rounds]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *file == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*file, *comment, *keys, *rounds, *noPass, *tmp); err != nil {
		fmt.Fprintln(os.Stderr, "seedmix-sshkey:", err)
		os.Exit(1)
	}
}

func defaultComment() string {
	u, _ := user.Current()
	h, _ := os.Hostname()
	if u == nil || h == "" {
		return ""
	}
	return u.Username + "@" + h
}

func run(file, comment string, keys bool, rounds int, noPass bool, tmp string) error {
	if strings.ContainsAny(comment, "\r\n") {
		return errors.New("the comment can't contain line breaks")
	}
	file = expandHome(file)
	for _, f := range []string{file, file + ".pub"} {
		if _, err := os.Lstat(f); err == nil {
			return fmt.Errorf("%s already exists; not overwriting it", f)
		}
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		return errors.New("ssh-keygen not found")
	}
	if st, err := os.Stat(tmp); err != nil || !st.IsDir() {
		return fmt.Errorf("%s isn't available for the unencrypted key; give a RAM-backed directory with -tmp", tmp)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// 1. The user's randomness.
	var in *seedmix.Input
	var err error
	if keys {
		in, err = term.Collect(os.Stdin, os.Stderr, "your SSH key")
		if err == nil {
			// Keys typed after the bar filled are still waiting in the
			// terminal; ssh-keygen would read them as the passphrase.
			fmt.Fprint(os.Stderr, "Stop typing, then press Enter.")
			discardLine()
		}
	} else {
		in, err = collectMouse(ctx, os.Stderr)
	}
	if err != nil {
		return err
	}
	defer in.Wipe()

	// 2. The key: 32 seed bytes and 4 for the file's check value, all mixed.
	b, err := seedmix.Derive(purpose, ed25519.SeedSize+4, in, nil)
	if err != nil {
		return err
	}
	key := ed25519.NewKeyFromSeed(b[:ed25519.SeedSize])
	check := binary.BigEndian.Uint32(b[ed25519.SeedSize:])
	seedmix.Wipe(b)
	pem := privateKeyPEM(key, comment, check)
	pub := authorizedKey(key.Public().(ed25519.PublicKey), comment)
	clear(key)
	defer clear(pem)

	// 3. The unencrypted file, in RAM only.
	dir, err := os.MkdirTemp(tmp, "seedmix-sshkey-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	plain := filepath.Join(dir, "key")
	defer overwrite(plain)
	if err := os.WriteFile(plain, pem, 0o600); err != nil {
		return err
	}

	// 4. OpenSSH reads it back and must find the same public key.
	got, err := exec.Command("ssh-keygen", "-y", "-f", plain).Output()
	if err != nil {
		return fmt.Errorf("ssh-keygen couldn't read the new key: %v", err)
	}
	if fields(string(got)) != fields(pub) {
		return errors.New("ssh-keygen read a different public key; nothing written")
	}

	// 5. The passphrase, by ssh-keygen.
	if !noPass {
		fmt.Fprintln(os.Stderr, "\nNow choose a passphrase for the key (ssh-keygen asks):")
		cmd := exec.Command("ssh-keygen", "-p", "-a", strconv.Itoa(rounds), "-f", plain)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stderr, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("ssh-keygen -p: %v", err)
		}
	}
	final, err := os.ReadFile(plain)
	if err != nil {
		return err
	}
	defer clear(final)
	c, err := cipherName(final)
	if err != nil {
		return err
	}
	if c == "none" && !noPass {
		return errors.New("the key still has no passphrase (an empty one was given); nothing written. Use -no-passphrase if you mean it")
	}

	// 6. Into place, refusing to replace anything.
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	if err := writeNew(file, final, 0o600); err != nil {
		return err
	}
	if err := writeNew(file+".pub", []byte(pub), 0o644); err != nil {
		return err
	}
	fp, _ := exec.Command("ssh-keygen", "-l", "-f", file+".pub").Output()
	fmt.Fprintf(os.Stderr, "\nWrote %s and %s.pub (cipher %s)\n%s", file, file, c, fp)
	return nil
}

// discardLine reads and drops input up to the next Enter.
func discardLine() {
	var b [1]byte
	for {
		if n, err := os.Stdin.Read(b[:]); err != nil || (n == 1 && (b[0] == '\n' || b[0] == '\r')) {
			b[0] = 0
			return
		}
	}
}

func writeNew(path string, b []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// overwrite zeroes a file before it's removed (it's in RAM; this is tidiness).
func overwrite(path string) {
	if st, err := os.Stat(path); err == nil {
		os.WriteFile(path, make([]byte, st.Size()), 0o600)
	}
}

// fields compares public keys without the comment's spacing mattering.
func fields(s string) string {
	f := strings.Fields(s)
	if len(f) < 2 {
		return s
	}
	return f[0] + " " + f[1]
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[1:])
		}
	}
	return p
}

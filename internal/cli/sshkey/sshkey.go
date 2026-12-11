// Package sshkey is `seedmix sshkey` (and the seedmix-sshkey command). It
// makes an Ed25519 SSH key from the OS's randomness mixed with the user's
// own: random typing in the terminal, timed to the nanosecond, or mouse
// movement on a local page with -mouse (superplan D019, P025). ssh-keygen has no way to take either.
//
// It needs no ssh-keygen. An Ed25519 key is a 32-byte seed; ours comes
// from seedmix, and so do the passphrase salt and the file's check value,
// so no other random source touches the key file. The file is OpenSSH's own
// format, encrypted as ssh-keygen does it (bcrypt_pbkdf, AES-256-CTR), and
// byte for byte what ssh-keygen writes for the same key, salt and check
// value (the tests compare against ssh-keygen where it's installed).
//
// Before writing, the tool decrypts its own file with the passphrase and
// must get the same key back. Nothing unencrypted is written anywhere.
package sshkey

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/lnd3/seedmix"
	"github.com/lnd3/seedmix/internal/bcryptpbkdf"
	"github.com/lnd3/seedmix/page"
	"github.com/lnd3/seedmix/term"
	xterm "golang.org/x/term"
)

const purpose = "ssh/ed25519"

// Main runs the tool with args (without the program name) and returns the
// exit code. name is how the tool is called in messages: "seedmix sshkey"
// or "seedmix-sshkey".
func Main(name string, args []string) int {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	file := fs.String("f", "", "where to write the key, e.g. ~/.ssh/id_ed25519_HOST (the .pub goes next to it)")
	comment := fs.String("C", "", "comment on the key (default: user@hostname)")
	mouse := fs.Bool("mouse", false, "collect mouse movement on a local page instead of random typing")
	rounds := fs.Int("a", 100, "passphrase KDF rounds (bcrypt_pbkdf), as ssh-keygen -a")
	noPass := fs.Bool("no-passphrase", false, "leave the key without a passphrase (not recommended)")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: %s -f FILE [-C comment] [-mouse] [-a rounds]\n\n", name)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *file == "" || fs.NArg() != 0 {
		fs.Usage()
		return 2
	}
	commentSet := false
	fs.Visit(func(f *flag.Flag) { commentSet = commentSet || f.Name == "C" })
	if !commentSet { // computed here, so -h never shows this machine's names
		*comment = defaultComment()
	}
	if err := run(*file, *comment, !*mouse, *rounds, *noPass); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		return 1
	}
	return 0
}

func defaultComment() string {
	u, _ := user.Current()
	h, _ := os.Hostname()
	if u == nil || h == "" {
		return ""
	}
	return u.Username + "@" + h
}

func run(file, comment string, keys bool, rounds int, noPass bool) error {
	if strings.ContainsAny(comment, "\r\n") {
		return errors.New("the comment can't contain line breaks")
	}
	if rounds < 1 || rounds > 1<<16 {
		return errors.New("-a must be between 1 and 65536")
	}
	file = expandHome(file)
	if strings.HasPrefix(file, "~") {
		return errors.New("only ~/ is expanded; give the full path")
	}
	for _, f := range []string{file, file + ".pub"} {
		if _, err := os.Lstat(f); err == nil {
			return fmt.Errorf("%s already exists; not overwriting it", f)
		}
	}
	if !noPass && !xterm.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("the passphrase is read from a terminal")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// 1. The user's randomness.
	var in *seedmix.Input
	var err error
	if keys {
		in, err = term.Collect(os.Stdin, os.Stderr, "your SSH key")
	} else {
		in, err = page.Collect(ctx, os.Stderr, "your SSH key")
	}
	if err != nil {
		return err
	}
	defer in.Wipe()
	stop() // Ctrl-C exits again from here on (the passphrase prompt, the KDF)

	// 2. Everything random in the file, mixed: the 32-byte seed, the 4-byte
	//    check value and the 16-byte passphrase salt.
	b, err := seedmix.Derive(purpose, ed25519.SeedSize+4+saltSize, in, nil)
	if err != nil {
		return err
	}
	defer seedmix.Wipe(b)
	key := ed25519.NewKeyFromSeed(b[:ed25519.SeedSize])
	defer clear(key)
	check := binary.BigEndian.Uint32(b[ed25519.SeedSize:])
	salt := b[ed25519.SeedSize+4:]
	pubKey := key.Public().(ed25519.PublicKey)

	// 3. The passphrase.
	s := sealed{}
	if !noPass {
		pass, err := askPassphrase()
		if err != nil {
			return err
		}
		defer clear(pass)
		s = sealed{pass: pass, salt: salt, rounds: rounds}
		fmt.Fprintf(os.Stderr, "Encrypting (%d rounds)...\n", rounds)
	}

	// 4. The file, and a check that it opens to the same key.
	final, err := privateKeyFile(key, comment, check, s)
	if err != nil {
		return err
	}
	defer clear(final)
	if s.pass != nil {
		if err := bcryptpbkdf.SelfTest(); err != nil {
			return err
		}
	}
	got, err := readPrivateKeyFile(final, s.pass)
	if err != nil {
		return fmt.Errorf("the new key file doesn't read back: %v; nothing written", err)
	}
	wantCipher, _, _ := s.names()
	if !got.key.Equal(key) || got.comment != comment || got.check != check || got.cipher != wantCipher ||
		(s.pass != nil && (!bytes.Equal(got.salt, s.salt) || got.rounds != s.rounds)) {
		clear(got.key)
		return errors.New("the new key file reads back differently; nothing written")
	}
	clear(got.key)

	// 5. Into place, refusing to replace anything.
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	if err := writeNew(file, final, 0o600); err != nil {
		return err
	}
	if err := writeNew(file+".pub", []byte(authorizedKey(pubKey, comment)), 0o644); err != nil {
		return err
	}
	c, _, _ := s.names()
	fmt.Fprintf(os.Stderr, "\nWrote %s and %s.pub (cipher %s)\n%s\n", file, file, c, fingerprint(pubKey, comment))
	return nil
}

// askPassphrase reads the passphrase twice from the terminal. It wants at
// least 5 characters (seedmix's rule; ssh-keygen takes anything) and no NUL
// byte, since OpenSSH cuts a passphrase at the first one and the key would
// never open in ssh.
func askPassphrase() ([]byte, error) {
	fd := int(os.Stdin.Fd())
	for {
		fmt.Fprint(os.Stderr, "Enter passphrase (at least 5 characters): ")
		a, err := xterm.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return nil, err
		}
		if bytes.IndexByte(a, 0) >= 0 {
			clear(a)
			fmt.Fprintln(os.Stderr, "It contains a NUL byte, which OpenSSH can't take; try again.")
			continue
		}
		if utf8.RuneCount(a) < 5 {
			clear(a)
			fmt.Fprintln(os.Stderr, "Too short; try again (or use -no-passphrase if you mean none).")
			continue
		}
		fmt.Fprint(os.Stderr, "Enter the same passphrase again: ")
		b, err := xterm.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			clear(a)
			return nil, err
		}
		same := subtle.ConstantTimeCompare(a, b) == 1
		clear(b)
		if same {
			return a, nil
		}
		clear(a)
		fmt.Fprintln(os.Stderr, "They don't match; try again.")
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
		os.Remove(path)
		return err
	}
	return f.Close()
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[1:])
		}
	}
	return p
}

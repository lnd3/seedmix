package sshkey

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// ssh-keygen isn't used by the tool. Here it's the independent judge.
func needSSHKeygen(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not installed")
	}
}

func sshKeygen(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("ssh-keygen", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("ssh-keygen %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// fields compares public key lines without the comment.
func fields(s string) string {
	f := strings.Fields(s)
	if len(f) < 2 {
		return s
	}
	return f[0] + " " + f[1]
}

var testSeed = bytes.Repeat([]byte{7}, 32)

func encrypted(pass string) sealed {
	return sealed{pass: []byte(pass), salt: bytes.Repeat([]byte{0x5a}, saltSize), rounds: 4}
}

func TestReadsItsOwnFiles(t *testing.T) {
	key := ed25519.NewKeyFromSeed(testSeed)
	for _, s := range []sealed{{}, encrypted("correct horse")} {
		f, err := privateKeyFile(key, "c@x", 0x01020304, s)
		if err != nil {
			t.Fatal(err)
		}
		got, err := readPrivateKeyFile(f, s.pass)
		if err != nil || !got.key.Equal(key) || got.comment != "c@x" || got.check != 0x01020304 {
			t.Fatalf("%+v: %v", got, err)
		}
	}
	f, _ := privateKeyFile(key, "c@x", 1, encrypted("correct horse"))
	if _, err := readPrivateKeyFile(f, []byte("wrong horse")); err == nil {
		t.Fatal("a wrong passphrase opened the key")
	}
	if _, err := readPrivateKeyFile(f, nil); err == nil {
		t.Fatal("opened an encrypted key without a passphrase")
	}
}

// OpenSSH itself must read and use the files we write, with and without a
// passphrase, and print the same fingerprint.
func TestOpenSSHAcceptsTheKey(t *testing.T) {
	needSSHKeygen(t)
	dir := t.TempDir()
	key := ed25519.NewKeyFromSeed(testSeed)
	pub := authorizedKey(key.Public().(ed25519.PublicKey), "test@seedmix")

	for name, s := range map[string]sealed{"plain": {}, "enc": encrypted("pw-for-test")} {
		path := filepath.Join(dir, name)
		f, _ := privateKeyFile(key, "test@seedmix", 0x01020304, s)
		os.WriteFile(path, f, 0o600)
		os.WriteFile(path+".pub", []byte(pub), 0o644)
		args := []string{"-y", "-f", path}
		if s.pass != nil {
			args = []string{"-y", "-P", string(s.pass), "-f", path}
		}
		if got := sshKeygen(t, args...); fields(got) != fields(pub) {
			t.Fatalf("%s: ssh-keygen -y gave %s", name, got)
		}
		if got := sshKeygen(t, "-l", "-f", path+".pub"); strings.TrimSpace(got) != fingerprint(key.Public().(ed25519.PublicKey), "test@seedmix") {
			t.Fatalf("fingerprints differ:\n%s%s", got, fingerprint(key.Public().(ed25519.PublicKey), "test@seedmix"))
		}
	}

	// Sign with the private file, verify against the public line.
	path := filepath.Join(dir, "plain")
	msg := filepath.Join(dir, "msg")
	os.WriteFile(msg, []byte("hello"), 0o600)
	sshKeygen(t, "-Y", "sign", "-f", path, "-n", "test", msg)
	cmd := exec.Command("ssh-keygen", "-Y", "check-novalidate", "-n", "test", "-f", path+".pub", "-s", msg+".sig")
	cmd.Stdin = strings.NewReader("hello")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("verify: %v %s", err, out)
	}
}

// The user, 2026-12-07: "check ssh-keygen by actually creating the ed25519
// key, from the entropy ourselves, then comparing". ssh-keygen can't take
// outside entropy, so the comparison starts from its keys:
//   - ssh-keygen makes a key, with and without a passphrase. From its seed
//     (the entropy), its salt and its check value, our code must write the
//     very same file, byte for byte, and the same .pub.
//   - ssh-keygen rewrites our file (a new passphrase, its own writer), and
//     from that file's salt and check value our code must again write the
//     very same bytes.
func TestSameEntropySameFileAsSSHKeygen(t *testing.T) {
	needSSHKeygen(t)
	dir := t.TempDir()
	for i := 0; i < 14; i++ {
		path := filepath.Join(dir, "k"+strconv.Itoa(i))
		comment := "cmp-" + strconv.Itoa(i) + "@seedmix"
		if i >= 12 {
			comment = "" // empty comments, with and without a passphrase
		}
		pass := ""
		if i%2 == 1 {
			pass = "pass-" + strconv.Itoa(i)
		}
		sshKeygen(t, "-q", "-t", "ed25519", "-a", "4", "-N", pass, "-C", comment, "-f", path)
		theirs, _ := os.ReadFile(path)
		theirPub, _ := os.ReadFile(path + ".pub")

		var p []byte
		if pass != "" {
			p = []byte(pass)
		}
		got, err := readPrivateKeyFile(theirs, p)
		if err != nil {
			t.Fatalf("key %d: can't read ssh-keygen's file: %v", i, err)
		}
		ours := ed25519.NewKeyFromSeed(got.key.Seed()) // from the entropy alone
		s := sealed{}
		if pass != "" {
			s = sealed{pass: p, salt: got.salt, rounds: got.rounds}
		}
		mine, err := privateKeyFile(ours, comment, got.check, s)
		if err != nil || !bytes.Equal(mine, theirs) {
			t.Fatalf("key %d (passphrase %v): our file differs from ssh-keygen's\nours:\n%s\ntheirs:\n%s", i, pass != "", mine, theirs)
		}
		if a := authorizedKey(ours.Public().(ed25519.PublicKey), comment); a != string(theirPub) {
			t.Fatalf("key %d: our .pub differs:\n%q\n%q", i, a, theirPub)
		}
		if fp := sshKeygen(t, "-l", "-f", path+".pub"); strings.TrimSpace(fp) != fingerprint(ours.Public().(ed25519.PublicKey), comment) {
			t.Fatalf("key %d: fingerprints differ:\n%s", i, fp)
		}

		// The other way: ssh-keygen re-encrypts our file with its own writer.
		m := filepath.Join(dir, "m"+strconv.Itoa(i))
		f, _ := privateKeyFile(ours, comment, 0x0badc0de, encrypted("first-pass"))
		os.WriteFile(m, f, 0o600)
		sshKeygen(t, "-q", "-p", "-a", "5", "-P", "first-pass", "-N", "second-pass", "-f", m)
		rewritten, _ := os.ReadFile(m)
		back, err := readPrivateKeyFile(rewritten, []byte("second-pass"))
		if err != nil || !back.key.Equal(ours) || back.comment != comment || back.rounds != 5 {
			t.Fatalf("key %d: reading ssh-keygen's rewrite: %v", i, err)
		}
		again, _ := privateKeyFile(ours, comment, back.check, sealed{pass: []byte("second-pass"), salt: back.salt, rounds: 5})
		if !bytes.Equal(again, rewritten) {
			t.Fatalf("key %d: ssh-keygen's rewrite of our file differs from ours", i)
		}
	}
}

// The reader is as strict as OpenSSH: trailing bytes or a wrong outer
// public key are refused, so the self-check can't pass a file ssh won't load.
func TestReaderIsStrict(t *testing.T) {
	key := ed25519.NewKeyFromSeed(testSeed)
	other := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{8}, 32))
	f, _ := privateKeyFile(key, "c", 1, sealed{})
	raw := mustDecode(t, f)

	if _, err := readPrivateKeyFile(armor(append(append([]byte(nil), raw...), 0)), nil); err == nil {
		t.Fatal("accepted trailing bytes")
	}
	swapped := bytes.Replace(raw, publicBlob(key.Public().(ed25519.PublicKey)), publicBlob(other.Public().(ed25519.PublicKey)), 1)
	if _, err := readPrivateKeyFile(armor(swapped), nil); err == nil {
		t.Fatal("accepted a different outer public key")
	}
}

func mustDecode(t *testing.T, f []byte) []byte {
	t.Helper()
	got, err := readPrivateKeyFile(f, nil)
	if err != nil || got == nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(f)), "\n")
	b, err := base64.StdEncoding.DecodeString(strings.Join(lines[1:len(lines)-1], ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

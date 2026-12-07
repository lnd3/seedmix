package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func needSSHKeygen(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not installed")
	}
}

// OpenSSH itself must read, use and encrypt the file we write.
func TestOpenSSHAcceptsTheKey(t *testing.T) {
	needSSHKeygen(t)
	dir := t.TempDir()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32))
	path := filepath.Join(dir, "k")
	os.WriteFile(path, privateKeyPEM(key, "test@seedmix", 0x01020304), 0o600)
	pub := authorizedKey(key.Public().(ed25519.PublicKey), "test@seedmix")
	os.WriteFile(path+".pub", []byte(pub), 0o644)

	got, err := exec.Command("ssh-keygen", "-y", "-f", path).CombinedOutput()
	if err != nil || fields(string(got)) != fields(pub) {
		t.Fatalf("ssh-keygen -y: %v %s\nwant %s", err, got, pub)
	}

	// Sign with the private file, verify against the public line.
	msg := filepath.Join(dir, "msg")
	os.WriteFile(msg, []byte("hello"), 0o600)
	if out, err := exec.Command("ssh-keygen", "-Y", "sign", "-f", path, "-n", "test", msg).CombinedOutput(); err != nil {
		t.Fatalf("sign: %v %s", err, out)
	}
	cmd := exec.Command("ssh-keygen", "-Y", "check-novalidate", "-n", "test", "-f", path+".pub", "-s", msg+".sig")
	cmd.Stdin = strings.NewReader("hello")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("verify: %v %s", err, out)
	}

	// The passphrase step, as the tool runs it (non-interactive here).
	if c, _ := cipherName(must(os.ReadFile(path))); c != "none" {
		t.Fatalf("cipher before -p: %s", c)
	}
	if out, err := exec.Command("ssh-keygen", "-p", "-a", "16", "-N", "pw-for-test", "-f", path).CombinedOutput(); err != nil {
		t.Fatalf("-p: %v %s", err, out)
	}
	if c, _ := cipherName(must(os.ReadFile(path))); c == "none" {
		t.Fatal("still unencrypted after -p")
	}
	got, err = exec.Command("ssh-keygen", "-y", "-P", "pw-for-test", "-f", path).CombinedOutput()
	if err != nil || fields(string(got)) != fields(pub) {
		t.Fatalf("after -p: %v %s", err, got)
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

// parseUnencrypted reads an unencrypted OpenSSH ed25519 key file the way
// PROTOCOL.key lays it out, independently of privateKeyPEM.
func parseUnencrypted(t *testing.T, file []byte) (priv ed25519.PrivateKey, comment string, check uint32) {
	t.Helper()
	blk, _ := pem.Decode(file)
	if blk == nil {
		t.Fatal("no PEM block")
	}
	b := blk.Bytes
	if !bytes.HasPrefix(b, []byte(keyMagic)) {
		t.Fatal("no magic")
	}
	b = b[len(keyMagic):]
	next := func() []byte {
		n := binary.BigEndian.Uint32(b)
		s := b[4 : 4+n]
		b = b[4+n:]
		return s
	}
	if c, k := string(next()), string(next()); c != "none" || k != "none" {
		t.Fatalf("encrypted (%s, %s)", c, k)
	}
	next() // kdf options
	if binary.BigEndian.Uint32(b) != 1 {
		t.Fatal("not one key")
	}
	b = b[4:]
	next() // public key blob
	b = next()
	c1, c2 := binary.BigEndian.Uint32(b), binary.BigEndian.Uint32(b[4:])
	if c1 != c2 {
		t.Fatal("check values differ")
	}
	b = b[8:]
	if string(next()) != "ssh-ed25519" {
		t.Fatal("not ed25519")
	}
	pub := next()
	sk := next()
	comment = string(next())
	if len(sk) != 64 || !bytes.Equal(sk[32:], pub) {
		t.Fatal("bad private key")
	}
	return ed25519.PrivateKey(sk), comment, c1
}

// The user, 2026-12-07: "check ssh-keygen by actually creating the ed25519
// key, from the entropy ourselves, then comparing". ssh-keygen can't take
// outside entropy, so the comparison runs both ways from its keys:
//   - ssh-keygen makes a key; its 32-byte seed is the entropy. Our code
//     builds the key and the file from that seed alone (plus the file's
//     random check value and the comment), and must produce the same
//     public key, the same private key and the same file, byte for byte.
//   - ssh-keygen rewrites our file with its own writer, and that must
//     match ours too (apart from the new random check value).
func TestSameEntropySameKeyAsSSHKeygen(t *testing.T) {
	needSSHKeygen(t)
	dir := t.TempDir()
	for i := 0; i < 20; i++ {
		path := filepath.Join(dir, "k"+strconv.Itoa(i))
		comment := "cmp-" + strconv.Itoa(i) + "@seedmix"
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", comment, "-f", path).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen: %v %s", err, out)
		}
		theirs, _ := os.ReadFile(path)
		theirPub, _ := os.ReadFile(path + ".pub")
		priv, c, check := parseUnencrypted(t, theirs)
		if c != comment {
			t.Fatalf("comment %q", c)
		}

		seed := priv.Seed() // the entropy ssh-keygen drew
		ours := ed25519.NewKeyFromSeed(seed)
		if !bytes.Equal(ours, priv) {
			t.Fatalf("key %d: Go derives a different key from ssh-keygen's seed", i)
		}
		if got := privateKeyPEM(ours, comment, check); !bytes.Equal(got, theirs) {
			t.Fatalf("key %d: our file differs from ssh-keygen's\nours:\n%s\ntheirs:\n%s", i, got, theirs)
		}
		if got := authorizedKey(ours.Public().(ed25519.PublicKey), comment); got != string(theirPub) {
			t.Fatalf("key %d: our .pub differs:\n%q\n%q", i, got, theirPub)
		}

		// The other way: ssh-keygen re-saves our file with its own writer.
		mine := filepath.Join(dir, "m"+strconv.Itoa(i))
		os.WriteFile(mine, privateKeyPEM(ours, comment, 0x0badc0de), 0o600)
		if out, err := exec.Command("ssh-keygen", "-q", "-p", "-P", "", "-N", "", "-f", mine).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen -p on ours: %v %s", err, out)
		}
		rewritten, _ := os.ReadFile(mine)
		p2, c2, check2 := parseUnencrypted(t, rewritten)
		if !bytes.Equal(p2, ours) || c2 != comment {
			t.Fatalf("key %d: ssh-keygen read a different key or comment back", i)
		}
		if !bytes.Equal(rewritten, privateKeyPEM(ours, comment, check2)) {
			t.Fatalf("key %d: ssh-keygen's rewrite of our file differs from ours", i)
		}
	}
}

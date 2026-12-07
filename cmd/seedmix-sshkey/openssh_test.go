package main

import (
	"bytes"
	"crypto/ed25519"
	"os"
	"os/exec"
	"path/filepath"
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

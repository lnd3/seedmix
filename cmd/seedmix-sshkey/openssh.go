package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"errors"
)

// The OpenSSH private key format (OpenSSH's PROTOCOL.key), unencrypted.
// ssh-keygen -p adds the passphrase afterwards.

const keyMagic = "openssh-key-v1\x00"

func sshString(b *bytes.Buffer, s []byte) {
	binary.Write(b, binary.BigEndian, uint32(len(s)))
	b.Write(s)
}

func publicBlob(pub ed25519.PublicKey) []byte {
	var b bytes.Buffer
	sshString(&b, []byte("ssh-ed25519"))
	sshString(&b, pub)
	return b.Bytes()
}

// authorizedKey is the .pub line: "ssh-ed25519 AAAA... comment".
func authorizedKey(pub ed25519.PublicKey, comment string) string {
	s := "ssh-ed25519 " + base64.StdEncoding.EncodeToString(publicBlob(pub))
	if comment != "" {
		s += " " + comment
	}
	return s + "\n"
}

// privateKeyPEM encodes key unencrypted. check is the format's "checkint",
// which only lets a reader tell a wrong passphrase from a right one.
func privateKeyPEM(key ed25519.PrivateKey, comment string, check uint32) []byte {
	pub := key.Public().(ed25519.PublicKey)

	var inner bytes.Buffer
	binary.Write(&inner, binary.BigEndian, check)
	binary.Write(&inner, binary.BigEndian, check)
	sshString(&inner, []byte("ssh-ed25519"))
	sshString(&inner, pub)
	sshString(&inner, key) // seed || public, 64 bytes
	sshString(&inner, []byte(comment))
	for i := byte(1); inner.Len()%8 != 0; i++ { // "none" pads to 8
		inner.WriteByte(i)
	}

	var b bytes.Buffer
	b.WriteString(keyMagic)
	sshString(&b, []byte("none")) // cipher
	sshString(&b, []byte("none")) // kdf
	sshString(&b, nil)            // kdf options
	binary.Write(&b, binary.BigEndian, uint32(1))
	sshString(&b, publicBlob(pub))
	sshString(&b, inner.Bytes())
	clear(inner.Bytes())

	out := armor(b.Bytes())
	clear(b.Bytes())
	return out
}

// armor wraps the key as ssh-keygen does: base64 in lines of 70 (Go's
// encoding/pem uses 64; both read the same, but this way our file is
// byte for byte what ssh-keygen writes for the same key).
func armor(raw []byte) []byte {
	enc := make([]byte, base64.StdEncoding.EncodedLen(len(raw)))
	base64.StdEncoding.Encode(enc, raw)
	defer clear(enc[:cap(enc)])
	out := []byte("-----BEGIN OPENSSH PRIVATE KEY-----\n")
	for len(enc) > 70 {
		out = append(append(out, enc[:70]...), '\n')
		enc = enc[70:]
	}
	out = append(append(out, enc...), '\n')
	return append(out, "-----END OPENSSH PRIVATE KEY-----\n"...)
}

// cipherName reads the cipher of an OpenSSH private key file: "none" when
// it has no passphrase.
func cipherName(file []byte) (string, error) {
	blk, _ := pem.Decode(file)
	if blk == nil || blk.Type != "OPENSSH PRIVATE KEY" {
		return "", errors.New("not an OpenSSH private key")
	}
	b := blk.Bytes
	if !bytes.HasPrefix(b, []byte(keyMagic)) || len(b) < len(keyMagic)+4 {
		return "", errors.New("not an OpenSSH private key")
	}
	b = b[len(keyMagic):]
	n := binary.BigEndian.Uint32(b)
	if uint64(n) > uint64(len(b)-4) {
		return "", errors.New("damaged key file")
	}
	return string(b[4 : 4+n]), nil
}

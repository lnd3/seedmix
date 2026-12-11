package sshkey

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"

	"github.com/lnd3/seedmix/internal/bcryptpbkdf"
)

// The OpenSSH private key format (OpenSSH's PROTOCOL.key), written and read
// here without ssh-keygen: unencrypted ("none"), or with a passphrase the
// way ssh-keygen does it (bcrypt_pbkdf, then AES-256-CTR).

const (
	keyMagic = "openssh-key-v1\x00"
	saltSize = 16 // what ssh-keygen uses
)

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
	// ssh-keygen writes the space even when the comment is empty.
	return "ssh-ed25519 " + base64.StdEncoding.EncodeToString(publicBlob(pub)) + " " + comment + "\n"
}

// fingerprint is what ssh-keygen -l prints for the key.
func fingerprint(pub ed25519.PublicKey, comment string) string {
	sum := sha256.Sum256(publicBlob(pub))
	if comment == "" {
		comment = "no comment"
	}
	return fmt.Sprintf("256 SHA256:%s %s (ED25519)", base64.RawStdEncoding.EncodeToString(sum[:]), comment)
}

// sealed says how the private part is protected: no passphrase (pass is
// nil), or bcrypt_pbkdf over pass with salt and rounds, then AES-256-CTR.
type sealed struct {
	pass   []byte
	salt   []byte
	rounds int
}

func (s sealed) names() (cipherName, kdf string, opts []byte) {
	if s.pass == nil {
		return "none", "none", nil
	}
	var b bytes.Buffer
	sshString(&b, s.salt)
	binary.Write(&b, binary.BigEndian, uint32(s.rounds))
	return "aes256-ctr", "bcrypt", b.Bytes()
}

func (s sealed) blockSize() int {
	if s.pass == nil {
		return 8
	}
	return aes.BlockSize
}

// stream is AES-256-CTR with key and IV from bcrypt_pbkdf (48 bytes).
func (s sealed) stream() (cipher.Stream, error) {
	k, err := bcryptpbkdf.Key(s.pass, s.salt, s.rounds, 32+aes.BlockSize)
	if err != nil {
		return nil, err
	}
	defer clear(k)
	block, err := aes.NewCipher(k[:32])
	if err != nil {
		return nil, err
	}
	return cipher.NewCTR(block, k[32:]), nil
}

// privateKeyFile encodes key. check is the format's "checkint", which lets
// a reader tell a wrong passphrase from a right one.
func privateKeyFile(key ed25519.PrivateKey, comment string, check uint32, s sealed) ([]byte, error) {
	pub := key.Public().(ed25519.PublicKey)

	var inner bytes.Buffer
	binary.Write(&inner, binary.BigEndian, check)
	binary.Write(&inner, binary.BigEndian, check)
	sshString(&inner, []byte("ssh-ed25519"))
	sshString(&inner, pub)
	sshString(&inner, key) // seed || public, 64 bytes
	sshString(&inner, []byte(comment))
	for i := byte(1); inner.Len()%s.blockSize() != 0; i++ {
		inner.WriteByte(i)
	}
	private := inner.Bytes()
	defer clear(private)
	if s.pass != nil {
		st, err := s.stream()
		if err != nil {
			return nil, err
		}
		st.XORKeyStream(private, private)
	}

	c, kdf, opts := s.names()
	var b bytes.Buffer
	b.WriteString(keyMagic)
	sshString(&b, []byte(c))
	sshString(&b, []byte(kdf))
	sshString(&b, opts)
	binary.Write(&b, binary.BigEndian, uint32(1))
	sshString(&b, publicBlob(pub))
	sshString(&b, private)
	defer clear(b.Bytes())
	return armor(b.Bytes()), nil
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

// parsed is what readPrivateKeyFile found.
type parsed struct {
	key     ed25519.PrivateKey
	comment string
	check   uint32
	cipher  string
	salt    []byte
	rounds  int
}

var errFormat = errors.New("not an OpenSSH ed25519 private key")

type reader struct{ b []byte }

func (r *reader) u32() (uint32, error) {
	if len(r.b) < 4 {
		return 0, errFormat
	}
	v := binary.BigEndian.Uint32(r.b)
	r.b = r.b[4:]
	return v, nil
}

func (r *reader) str() ([]byte, error) {
	n, err := r.u32()
	if err != nil || uint64(n) > uint64(len(r.b)) {
		return nil, errFormat
	}
	s := r.b[:n]
	r.b = r.b[n:]
	return s, nil
}

// readPrivateKeyFile decodes (and with pass, decrypts) an OpenSSH ed25519
// key file: ours, or one ssh-keygen wrote.
func readPrivateKeyFile(file, pass []byte) (*parsed, error) {
	blk, _ := pem.Decode(file)
	if blk == nil || blk.Type != "OPENSSH PRIVATE KEY" || !bytes.HasPrefix(blk.Bytes, []byte(keyMagic)) {
		return nil, errFormat
	}
	defer clear(blk.Bytes)
	r := &reader{blk.Bytes[len(keyMagic):]}
	c, err1 := r.str()
	kdf, err2 := r.str()
	opts, err3 := r.str()
	n, err4 := r.u32()
	outerPub, err5 := r.str() // the public key, repeated inside
	private, err6 := r.str()
	// Nothing may follow, as OpenSSH requires.
	if err := errors.Join(err1, err2, err3, err4, err5, err6); err != nil || n != 1 || len(r.b) != 0 {
		return nil, errFormat
	}
	p := &parsed{cipher: string(c)}
	s := sealed{}
	switch {
	case string(c) == "none" && string(kdf) == "none":
	case string(c) == "aes256-ctr" && string(kdf) == "bcrypt":
		if pass == nil {
			return nil, errors.New("the key has a passphrase")
		}
		o := &reader{opts}
		salt, err := o.str()
		rounds, err2 := o.u32()
		if err != nil || err2 != nil || rounds == 0 || rounds > 1<<20 {
			return nil, errFormat
		}
		p.salt, p.rounds = append([]byte(nil), salt...), int(rounds)
		s = sealed{pass: pass, salt: p.salt, rounds: p.rounds}
	default:
		return nil, fmt.Errorf("unsupported cipher %s/%s", c, kdf)
	}
	if len(private)%s.blockSize() != 0 {
		return nil, errFormat
	}
	inner := append([]byte(nil), private...)
	defer clear(inner)
	if s.pass != nil {
		st, err := s.stream()
		if err != nil {
			return nil, err
		}
		st.XORKeyStream(inner, inner)
	}
	in := &reader{inner}
	c1, _ := in.u32()
	c2, err := in.u32()
	if err != nil || c1 != c2 {
		return nil, errors.New("wrong passphrase, or a damaged key")
	}
	typ, err1 := in.str()
	pub, err2 := in.str()
	sk, err3 := in.str()
	comment, err4 := in.str()
	if errors.Join(err1, err2, err3, err4) != nil || string(typ) != "ssh-ed25519" || len(pub) != 32 || len(sk) != 64 {
		return nil, errFormat
	}
	key := ed25519.NewKeyFromSeed(sk[:32])
	if subtle.ConstantTimeCompare(key[32:], pub) != 1 || subtle.ConstantTimeCompare(sk[32:], pub) != 1 {
		// The stored public half must be the seed's (Go uses it unchecked).
		return nil, errors.New("the public key doesn't match the private key")
	}
	if !bytes.Equal(outerPub, publicBlob(pub)) {
		return nil, errors.New("the outer public key doesn't match the private key")
	}
	for i, b := range in.b { // padding 1, 2, 3, ...
		if b != byte(i+1) {
			return nil, errFormat
		}
	}
	p.key, p.comment, p.check = key, string(comment), c1
	return p, nil
}

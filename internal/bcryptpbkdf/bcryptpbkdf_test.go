package bcryptpbkdf

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

// Pi's first fractional words, as everyone knows them (0x243F6A88 ...),
// and the last S-box word Blowfish uses: a wrong digit anywhere in between
// also fails the vectors below.
func TestPiTables(t *testing.T) {
	c := initialState()
	if c.p[0] != 0x243F6A88 || c.p[1] != 0x85A308D3 || c.p[17] != 0x8979FB1B {
		t.Fatalf("P starts %08x %08x ... ends %08x", c.p[0], c.p[1], c.p[17])
	}
	if c.s[0][0] != 0xD1310BA6 || c.s[3][255] != 0x3AC372E6 {
		t.Fatalf("S starts %08x, ends %08x", c.s[0][0], c.s[3][255])
	}
}

func unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// Eric Young's Blowfish test vectors: key, plaintext, ciphertext.
func TestBlowfishVectors(t *testing.T) {
	for _, v := range [][3]string{
		{"0000000000000000", "0000000000000000", "4EF997456198DD78"},
		{"FFFFFFFFFFFFFFFF", "FFFFFFFFFFFFFFFF", "51866FD5B85ECB8A"},
		{"3000000000000000", "1000000000000001", "7D856F9A613063F2"},
		{"1111111111111111", "1111111111111111", "2466DD878B963C9D"},
		{"0123456789ABCDEF", "1111111111111111", "61F9C3802281B096"},
		{"1111111111111111", "0123456789ABCDEF", "7D0CC630AFDA1EC7"},
		{"FEDCBA9876543210", "0123456789ABCDEF", "0ACEAB0FC6A0A28D"},
	} {
		key, in, want := unhex(v[0]), unhex(v[1]), unhex(v[2])
		c := initialState()
		c.expand0(key)
		l, r := c.encipher(binary.BigEndian.Uint32(in), binary.BigEndian.Uint32(in[4:]))
		got := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, l), r)
		if !bytes.Equal(got, want) {
			t.Errorf("key %s: got %X, want %s", v[0], got, v[2])
		}
	}
}

// OpenBSD's bcrypt_pbkdf vectors.
func TestKeyVectors(t *testing.T) {
	for i, v := range []struct {
		rounds     int
		pass, salt string
		want       string
	}{
		{12, "password", "salt", "1ae42c05d487bc02f64921a4ebe4ea93bcacfe135fda99974c06b7b01fae149a"},
		{3, "passwordy\x00PASSWORD\x00", "salty\x00SALT\x00", "7f310bd3e78c3280c59ce4595211a2928e8d4ec744c1ed2efc9f764e3388e0ad"},
		{8, "секретное слово", "посолить немножко",
			"8df43fc6fe131fc47f0c9e39224bd94c70b6fcc8ee8135faddf61156e6cb2733ea765f315a3e1e4afc35bf8687d189254c1e05a6fe80c0617f9183d67260d6a115c6c94e3603e2303fbb43a76a64523ffda686b1d4518543"},
	} {
		got, err := Key([]byte(v.pass), []byte(v.salt), v.rounds, len(v.want)/2)
		if err != nil || hex.EncodeToString(got) != v.want {
			t.Errorf("%d: %x, %v\nwant %s", i, got, err, v.want)
		}
	}
}

func TestBcryptHashVector(t *testing.T) {
	var pass, salt [64]byte
	for i := range pass {
		pass[i], salt[i] = byte(i), byte(i+64)
	}
	var out [32]byte
	bcryptHash(&out, pass[:], salt[:])
	if hex.EncodeToString(out[:]) != "87904870eef9deddf8e7611a140106e6aaf1a363d9a2c504db356443721eb555" {
		t.Fatalf("got %x", out)
	}
}

func TestKeyRefusesBadParameters(t *testing.T) {
	for _, c := range []struct {
		pass, salt []byte
		rounds, n  int
	}{{nil, []byte("s"), 1, 32}, {[]byte("p"), nil, 1, 32}, {[]byte("p"), []byte("s"), 0, 32}, {[]byte("p"), []byte("s"), 1, 0}, {[]byte("p"), []byte("s"), 1, 1025}, {[]byte("p"), make([]byte, 1<<20+1), 1, 32}} {
		if _, err := Key(c.pass, c.salt, c.rounds, c.n); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
}

func TestSelfTest(t *testing.T) {
	if err := SelfTest(); err != nil {
		t.Fatal(err)
	}
}

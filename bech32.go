package seedmix

import (
	"errors"
	"strings"
)

// bech32Encode is BIP 173 Bech32 without the 90-character limit, as age
// uses it for secret keys, returned in upper case as age writes them.
func bech32Encode(hrp string, data []byte) (string, error) {
	if hrp == "" || strings.ToUpper(hrp) != hrp {
		return "", errors.New("seedmix: bech32 prefix must be upper case")
	}
	values := convertBits(data)
	lower := strings.ToLower(hrp)
	checksum := bech32Checksum(lower, values)
	const charset = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"
	var sb strings.Builder
	sb.WriteString(lower)
	sb.WriteByte('1')
	for _, v := range append(values, checksum...) {
		sb.WriteByte(charset[v])
	}
	return strings.ToUpper(sb.String()), nil
}

// convertBits regroups 8-bit bytes into 5-bit values, padding the last.
func convertBits(data []byte) []byte {
	var out []byte
	acc, bits := 0, 0
	for _, b := range data {
		acc = acc<<8 | int(b)
		bits += 8
		for bits >= 5 {
			bits -= 5
			out = append(out, byte(acc>>bits&31))
		}
	}
	if bits > 0 {
		out = append(out, byte(acc<<(5-bits)&31))
	}
	return out
}

func bech32Polymod(values []byte) uint32 {
	gen := [5]uint32{0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3}
	chk := uint32(1)
	for _, v := range values {
		top := chk >> 25
		chk = (chk&0x1ffffff)<<5 ^ uint32(v)
		for i := 0; i < 5; i++ {
			if top>>i&1 == 1 {
				chk ^= gen[i]
			}
		}
	}
	return chk
}

func bech32Checksum(hrp string, values []byte) []byte {
	var exp []byte
	for i := 0; i < len(hrp); i++ {
		exp = append(exp, hrp[i]>>5)
	}
	exp = append(exp, 0)
	for i := 0; i < len(hrp); i++ {
		exp = append(exp, hrp[i]&31)
	}
	exp = append(exp, values...)
	exp = append(exp, 0, 0, 0, 0, 0, 0)
	mod := bech32Polymod(exp) ^ 1
	out := make([]byte, 6)
	for i := range out {
		out[i] = byte(mod >> (5 * (5 - i)) & 31)
	}
	return out
}

package main

import (
	"encoding/base64"
	"strings"
)

// Hikvision encrypts QR-export credentials with AES-128, a fixed key and only
// 4 rounds instead of the standard 10. Go's crypto/aes cannot change the round
// count, so this is a small textbook implementation of the inverse cipher.

var hikKey = []byte("dkfj4593@#&*wlfm")

const hikRounds = 4

// Built by a var initializer (not init()) so that hikCipher, also a package
// var, sees the tables already filled: Go runs var initializers before init.
var sbox, invSbox = buildSboxes()

func buildSboxes() (sbox, invSbox [256]byte) {
	for i := 0; i < 256; i++ {
		x := byte(i)
		var inv byte
		if x != 0 { // multiplicative inverse in GF(2^8): x^254
			inv = 1
			b, e := x, 254
			for e > 0 {
				if e&1 == 1 {
					inv = gmul(inv, b)
				}
				b = gmul(b, b)
				e >>= 1
			}
		}
		s := inv ^ rotl8(inv, 1) ^ rotl8(inv, 2) ^ rotl8(inv, 3) ^ rotl8(inv, 4) ^ 0x63
		sbox[i] = s
		invSbox[s] = x
	}
	return
}

func rotl8(x byte, n uint) byte { return x<<n | x>>(8-n) }

func gmul(a, b byte) byte {
	var p byte
	for b > 0 {
		if b&1 != 0 {
			p ^= a
		}
		hi := a & 0x80
		a <<= 1
		if hi != 0 {
			a ^= 0x1b
		}
		b >>= 1
	}
	return p
}

type reducedAES struct {
	rk [][16]byte
	nr int
}

func newReducedAES(key []byte, nr int) *reducedAES {
	words := 4 * (nr + 1)
	w := make([][4]byte, words)
	for i := 0; i < 4; i++ {
		copy(w[i][:], key[4*i:4*i+4])
	}
	rcon := byte(1)
	for i := 4; i < words; i++ {
		t := w[i-1]
		if i%4 == 0 {
			t = [4]byte{sbox[t[1]] ^ rcon, sbox[t[2]], sbox[t[3]], sbox[t[0]]}
			rcon = gmul(rcon, 2)
		}
		for j := 0; j < 4; j++ {
			w[i][j] = w[i-4][j] ^ t[j]
		}
	}
	rk := make([][16]byte, nr+1)
	for r := 0; r <= nr; r++ {
		for c := 0; c < 4; c++ {
			copy(rk[r][4*c:], w[4*r+c][:])
		}
	}
	return &reducedAES{rk: rk, nr: nr}
}

func (a *reducedAES) decryptBlock(dst, src []byte) {
	var s [16]byte
	copy(s[:], src)
	addRoundKey(&s, &a.rk[a.nr])
	for r := a.nr - 1; r >= 1; r-- {
		invShiftRows(&s)
		invSubBytes(&s)
		addRoundKey(&s, &a.rk[r])
		invMixColumns(&s)
	}
	invShiftRows(&s)
	invSubBytes(&s)
	addRoundKey(&s, &a.rk[0])
	copy(dst, s[:])
}

func addRoundKey(s, k *[16]byte) {
	for i := range s {
		s[i] ^= k[i]
	}
}

func invSubBytes(s *[16]byte) {
	for i := range s {
		s[i] = invSbox[s[i]]
	}
}

// State is column-major: s[r+4c]. Row r was rotated left by r, undo it.
func invShiftRows(s *[16]byte) {
	var t [16]byte
	for c := 0; c < 4; c++ {
		for r := 0; r < 4; r++ {
			t[r+4*((c+r)%4)] = s[r+4*c]
		}
	}
	*s = t
}

func invMixColumns(s *[16]byte) {
	for c := 0; c < 4; c++ {
		a0, a1, a2, a3 := s[4*c], s[4*c+1], s[4*c+2], s[4*c+3]
		s[4*c] = gmul(a0, 14) ^ gmul(a1, 11) ^ gmul(a2, 13) ^ gmul(a3, 9)
		s[4*c+1] = gmul(a0, 9) ^ gmul(a1, 14) ^ gmul(a2, 11) ^ gmul(a3, 13)
		s[4*c+2] = gmul(a0, 13) ^ gmul(a1, 9) ^ gmul(a2, 14) ^ gmul(a3, 11)
		s[4*c+3] = gmul(a0, 11) ^ gmul(a1, 13) ^ gmul(a2, 9) ^ gmul(a3, 14)
	}
}

var hikCipher = newReducedAES(hikKey, hikRounds)

// hikDecryptB64 decrypts a Base64 value from a Hikvision QR export.
func hikDecryptB64(value string) (string, error) {
	raw, err := b64decode(value)
	if err != nil {
		return "", err
	}
	out := make([]byte, 0, len(raw))
	block := make([]byte, 16)
	for off := 0; off+16 <= len(raw); off += 16 {
		hikCipher.decryptBlock(block, raw[off:off+16])
		out = append(out, block...)
	}
	return strings.ToValidUTF8(strings.TrimRight(string(out), "\x00"), ""), nil
}

func b64decode(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
}

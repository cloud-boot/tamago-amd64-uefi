// cloud-boot UEFI board — ChaCha20 fast-key-erasure DRBG.
//
// The Go runtime asks the board for random bytes (map hash seeds, ASLR-
// like choices). The board seeds this generator once, from
// EFI_RNG_PROTOCOL.GetRNG (UEFI 2.10, "Secure Technologies" chapter, "EFI_RNG_PROTOCOL"), while boot
// services are still available, then expands the seed locally so no later
// call needs firmware.
//
// Construction ("fast key erasure", D. J. Bernstein 2017): one ChaCha20
// block (RFC 8439 §2.3) is computed per refill under the current key; its
// first 32 bytes REPLACE the key and its last 32 bytes are the output.
// Serving the output and overwriting the key means a later memory
// disclosure reveals nothing about bytes already returned.
//
// The file has no build tags so the generator is unit-tested and fuzzed on
// the host; the firmware call lives in rng_seed_arm64.go.

package uefiboard

import "errors"

// rngSeedLen is the seed the board asks the firmware for: a 256-bit key.
const rngSeedLen = 32

var errRNGSeedZero = errors.New("uefiboard: firmware RNG returned an all-zero seed")

// chachaDRBG is the generator state. The zero value is unseeded.
type chachaDRBG struct {
	key    [8]uint32 // ChaCha20 key words
	pool   [32]byte  // unserved output of the last refill
	avail  int       // bytes of pool still unserved (the tail pool[32-avail:])
	seeded bool
}

// seed installs a 32-byte seed. An all-zero seed is refused: a firmware
// that answers EFI_SUCCESS with a zeroed buffer has not produced entropy.
func (d *chachaDRBG) seed(s []byte) error {
	if len(s) != rngSeedLen {
		return errors.New("uefiboard: RNG seed must be 32 bytes")
	}
	var or byte
	for _, b := range s {
		or |= b
	}
	if or == 0 {
		return errRNGSeedZero
	}
	for i := range d.key {
		d.key[i] = uint32(s[4*i]) | uint32(s[4*i+1])<<8 |
			uint32(s[4*i+2])<<16 | uint32(s[4*i+3])<<24
	}
	d.pool = [32]byte{}
	d.avail = 0
	d.seeded = true
	return nil
}

func rotl32(v uint32, n uint) uint32 { return v<<n | v>>(32-n) }

func quarterRound(s *[16]uint32, a, b, c, d int) {
	s[a] += s[b]
	s[d] = rotl32(s[d]^s[a], 16)
	s[c] += s[d]
	s[b] = rotl32(s[b]^s[c], 12)
	s[a] += s[b]
	s[d] = rotl32(s[d]^s[a], 8)
	s[c] += s[d]
	s[b] = rotl32(s[b]^s[c], 7)
}

// chacha20Block computes the RFC 8439 §2.3 block function: 20 rounds over
// the state (constants, key, counter, nonce), then adds the input state.
func chacha20Block(key *[8]uint32, counter uint32, nonce *[3]uint32) [16]uint32 {
	in := [16]uint32{
		0x61707865, 0x3320646e, 0x79622d32, 0x6b206574,
		key[0], key[1], key[2], key[3],
		key[4], key[5], key[6], key[7],
		counter, nonce[0], nonce[1], nonce[2],
	}
	x := in
	for i := 0; i < 10; i++ {
		quarterRound(&x, 0, 4, 8, 12)
		quarterRound(&x, 1, 5, 9, 13)
		quarterRound(&x, 2, 6, 10, 14)
		quarterRound(&x, 3, 7, 11, 15)
		quarterRound(&x, 0, 5, 10, 15)
		quarterRound(&x, 1, 6, 11, 12)
		quarterRound(&x, 2, 7, 8, 13)
		quarterRound(&x, 3, 4, 9, 14)
	}
	for i := range x {
		x[i] += in[i]
	}
	return x
}

// refill runs one block under the current key (counter 0, zero nonce: the
// key changes every time, so (key, nonce) never repeats), installs the
// first half as the next key and keeps the second half as output.
func (d *chachaDRBG) refill() {
	var nonce [3]uint32
	out := chacha20Block(&d.key, 0, &nonce)
	for i := 0; i < 8; i++ {
		d.key[i] = out[i]
	}
	for i := 0; i < 8; i++ {
		w := out[8+i]
		d.pool[4*i] = byte(w)
		d.pool[4*i+1] = byte(w >> 8)
		d.pool[4*i+2] = byte(w >> 16)
		d.pool[4*i+3] = byte(w >> 24)
	}
	d.avail = len(d.pool)
}

// read fills b. It reports false, leaving b untouched, if the generator
// was never seeded: serving bytes from an unseeded generator is exactly the
// fixed-seed behaviour this type replaces.
func (d *chachaDRBG) read(b []byte) bool {
	if !d.seeded {
		return false
	}
	for len(b) > 0 {
		if d.avail == 0 {
			d.refill()
		}
		off := len(d.pool) - d.avail
		n := copy(b, d.pool[off:])
		for i := off; i < off+n; i++ {
			d.pool[i] = 0 // erase what has been served
		}
		d.avail -= n
		b = b[n:]
	}
	return true
}

// cloud-boot UEFI board — seeded runtime RNG.
//
// The Go runtime asks the board for random bytes (map hash seeds, ASLR-
// like choices). The board seeds this generator once, from
// EFI_RNG_PROTOCOL.GetRNG while boot services are still available (see
// edk2-stable202408 MdePkg/Include/Protocol/Rng.h:111-140, "RNGAlgorithm ...
// May be NULL in which case the function will use its default RNG
// algorithm"),
// then expands the seed locally so no later call needs firmware.
//
// The expansion is the standard library's math/rand/v2.ChaCha8, the
// chacha8rand construction the Go runtime itself uses (fast key erasure,
// no heap allocation: a value, not a pointer). One implementation, no
// local cipher code. It is a ChaCha8, not a ChaCha20, so there is no RFC
// 8439 vector for it; the golang.org/x/crypto/chacha20 alternative needs a
// heap-allocated cipher, and this runs from goos.InitRNG before the heap
// exists.
//
// No build tags: the wrapper is tested and fuzzed on the host; the firmware
// call lives in board_arm64.go.

package uefiboard

import (
	"crypto/sha256"
	"errors"
	"math/rand/v2"
)

// rngSeedLen is the seed the board asks the firmware for: a 256-bit key.
const rngSeedLen = 32

var (
	errRNGSeedZero = errors.New("uefiboard: firmware RNG returned an all-zero seed")
	errRNGSeedLen  = errors.New("uefiboard: RNG seed must be 32 bytes")
	errRNGRepeat   = errors.New("uefiboard: firmware RNG returned the same bytes twice")
)

// deriveSeed builds the generator seed from two successive firmware GetRNG
// outputs plus local counters: SHA-256("cloud-boot/rng-seed/v1" || a || b ||
// cntpct || haveRNDR || rndr). It refuses an all-zero output and two equal
// outputs (a stuck or constant firmware source). The counters add nothing
// against a hostile firmware; they keep a weak-but-not-constant one from
// seeding two boots alike. No heap allocation: it runs before the Go heap.
func deriveSeed(a, b [rngSeedLen]byte, cntpct, rndr uint64, haveRNDR bool) ([rngSeedLen]byte, error) {
	var zero [rngSeedLen]byte
	if a == zero || b == zero {
		return zero, errRNGSeedZero
	}
	if a == b {
		return zero, errRNGRepeat
	}
	const label = "cloud-boot/rng-seed/v1"
	var in [len(label) + 2*rngSeedLen + 8 + 1 + 8]byte
	n := copy(in[:], label)
	n += copy(in[n:], a[:])
	n += copy(in[n:], b[:])
	for i := 0; i < 8; i++ {
		in[n] = byte(cntpct >> (8 * i))
		n++
	}
	if haveRNDR {
		in[n] = 1
	}
	n++
	for i := 0; i < 8; i++ {
		in[n] = byte(rndr >> (8 * i))
		n++
	}
	return sha256.Sum256(in[:n]), nil
}

// chachaDRBG is the generator state. The zero value is unseeded.
type chachaDRBG struct {
	c      rand.ChaCha8
	seeded bool
}

// seed installs a 32-byte seed. An all-zero seed is refused: a firmware
// that answers EFI_SUCCESS with a zeroed buffer has not produced entropy.
func (d *chachaDRBG) seed(s []byte) error {
	if len(s) != rngSeedLen {
		return errRNGSeedLen
	}
	var a [rngSeedLen]byte
	var or byte
	copy(a[:], s)
	for _, b := range a {
		or |= b
	}
	if or == 0 {
		return errRNGSeedZero
	}
	d.c.Seed(a)
	d.seeded = true
	return nil
}

// read fills b. It reports false, leaving b untouched, if the generator
// was never seeded: serving bytes from an unseeded generator is exactly the
// fixed-seed behaviour this type replaces.
func (d *chachaDRBG) read(b []byte) bool {
	if !d.seeded {
		return false
	}
	d.c.Read(b)
	return true
}

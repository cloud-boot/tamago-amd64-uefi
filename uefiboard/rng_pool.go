// cloud-boot UEFI board — pre-generated pool for the published
// EFI_RNG_PROTOCOL.
//
// The GetRNG callback the board publishes to chain-loaded kernels runs on
// the firmware's stack with no usable Go runtime state (see
// rng_protocol_tamago.go), so it cannot drive the seeded generator. The
// pool is filled from that generator while still in ordinary Go context
// (PublishRNG), and the callback only copies out of it and erases what it
// served. A drained pool returns a short count, which GetRNG reports as an
// error: no byte is ever repeated and none is predictable.

package uefiboard

import "unsafe"

// rngPoolSize is far above what a Linux EFI stub asks for (16-32 bytes,
// a handful of times).
const rngPoolSize = 4096

type rngPool struct {
	buf [rngPoolSize]byte
	pos uintptr // next unserved byte
}

// fill replaces the whole pool with n fresh bytes from src and rewinds.
func (p *rngPool) fill(src func([]byte)) {
	src(p.buf[:])
	p.pos = 0
}

// take copies up to n unserved bytes to buf, zeroes them in the pool and
// returns how many it copied (less than n only when the pool is drained).
//
//go:nosplit
func (p *rngPool) take(buf, n uintptr) uintptr {
	var i uintptr
	for i = 0; i < n && p.pos < rngPoolSize; i++ {
		*(*byte)(unsafe.Pointer(buf + i)) = p.buf[p.pos]
		p.buf[p.pos] = 0
		p.pos++
	}
	return i
}

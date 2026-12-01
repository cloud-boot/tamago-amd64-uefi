package uefiboard

import (
	"bytes"
	"testing"
)

// RFC 8439 §2.3.2: key 00..1f, nonce 00:00:00:09:00:00:00:4a:00:00:00:00,
// block counter 1.
func TestChaCha20BlockRFC8439(t *testing.T) {
	var key [8]uint32
	for i := range key {
		b := uint32(4 * i)
		key[i] = b | (b+1)<<8 | (b+2)<<16 | (b+3)<<24
	}
	nonce := [3]uint32{0x09000000, 0x4a000000, 0}
	want := [16]uint32{
		0xe4e7f110, 0x15593bd1, 0x1fdd0f50, 0xc47120a3,
		0xc7f4d1c7, 0x0368c033, 0x9aaa2204, 0x4e6cd4c3,
		0x466482d2, 0x09aa9f07, 0x05d7c214, 0xa2028bd9,
		0xd19c12b5, 0xb94e16de, 0xe883d0cb, 0x4e3c50a2,
	}
	if got := chacha20Block(&key, 1, &nonce); got != want {
		t.Fatalf("block mismatch:\n got %#x\nwant %#x", got, want)
	}
}

func seedBytes(fill byte) []byte {
	s := make([]byte, rngSeedLen)
	for i := range s {
		s[i] = fill + byte(i)
	}
	return s
}

func TestDRBGUnseededRefuses(t *testing.T) {
	var d chachaDRBG
	b := []byte{1, 2, 3}
	if d.read(b) {
		t.Fatal("unseeded generator served bytes")
	}
	if !bytes.Equal(b, []byte{1, 2, 3}) {
		t.Fatal("unseeded read modified the buffer")
	}
}

func TestDRBGSeedValidation(t *testing.T) {
	var d chachaDRBG
	if err := d.seed(make([]byte, rngSeedLen)); err != errRNGSeedZero {
		t.Fatalf("zero seed: got %v, want errRNGSeedZero", err)
	}
	if d.seeded {
		t.Fatal("zero seed left the generator seeded")
	}
	// Non-zero, so only the length check can refuse them.
	// Long first: without the guard it is silently accepted (an assertion
	// failure), while a short one would panic on the index instead.
	if err := d.seed(append(seedBytes(1), 1)); err == nil || err == errRNGSeedZero {
		t.Fatalf("long seed: got %v, want a length error", err)
	}
	if err := d.seed(seedBytes(1)[:16]); err == nil || err == errRNGSeedZero {
		t.Fatalf("short seed: got %v, want a length error", err)
	}
	if err := d.seed(seedBytes(1)); err != nil {
		t.Fatal(err)
	}
}

func TestDRBGDeterministicAndSeedSensitive(t *testing.T) {
	read := func(s []byte, n int) []byte {
		var d chachaDRBG
		if err := d.seed(s); err != nil {
			t.Fatal(err)
		}
		b := make([]byte, n)
		d.read(b)
		return b
	}
	a, b := read(seedBytes(1), 200), read(seedBytes(1), 200)
	if !bytes.Equal(a, b) {
		t.Fatal("same seed gave different streams")
	}
	if bytes.Equal(a, read(seedBytes(2), 200)) {
		t.Fatal("different seeds gave the same stream")
	}
	if bytes.Equal(a[:32], a[32:64]) {
		t.Fatal("consecutive refills repeated")
	}
}

func TestDRBGErasesServedBytes(t *testing.T) {
	var d chachaDRBG
	if err := d.seed(seedBytes(7)); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 20)
	d.read(b)
	for i := 0; i < 20; i++ {
		if d.pool[i] != 0 {
			t.Fatalf("served byte %d still in the pool", i)
		}
	}
}

// Reading in arbitrary pieces must give the same stream as one big read.
func FuzzDRBGChunking(f *testing.F) {
	f.Add([]byte{1, 2, 3, 32, 64, 5})
	f.Add([]byte{0})
	f.Add([]byte{255, 255, 1})
	f.Fuzz(func(t *testing.T, sizes []byte) {
		var a, b chachaDRBG
		if err := a.seed(seedBytes(9)); err != nil {
			t.Fatal(err)
		}
		_ = b.seed(seedBytes(9))
		total := 0
		var chunked []byte
		for _, s := range sizes {
			buf := make([]byte, int(s))
			a.read(buf)
			chunked = append(chunked, buf...)
			total += int(s)
		}
		whole := make([]byte, total)
		b.read(whole)
		if !bytes.Equal(chunked, whole) {
			t.Fatalf("chunked stream differs from whole stream (sizes %v)", sizes)
		}
	})
}

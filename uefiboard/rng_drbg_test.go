package uefiboard

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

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
	if err := d.seed(append(seedBytes(1), 1)); err != errRNGSeedLen {
		t.Fatalf("long seed: got %v, want errRNGSeedLen", err)
	}
	if err := d.seed(seedBytes(1)[:16]); err != errRNGSeedLen {
		t.Fatalf("short seed: got %v, want errRNGSeedLen", err)
	}
	if err := d.seed(seedBytes(1)); err != nil {
		t.Fatal(err)
	}
}

// Known answer: the wrapper's stream is exactly the standard library's
// ChaCha8 for the same seed, nothing more, nothing less.
func TestDRBGMatchesStdlibChaCha8(t *testing.T) {
	var seed [rngSeedLen]byte
	copy(seed[:], seedBytes(7))
	var d chachaDRBG
	if err := d.seed(seed[:]); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 300)
	if !d.read(got) {
		t.Fatal("seeded read refused")
	}
	want := make([]byte, 300)
	rand.NewChaCha8(seed).Read(want)
	if !bytes.Equal(got, want) {
		t.Fatal("wrapper output differs from rand.NewChaCha8(seed).Read")
	}
}

func fw(fill byte) [rngSeedLen]byte {
	var a [rngSeedLen]byte
	copy(a[:], seedBytes(fill))
	return a
}

func TestDeriveSeedRefusals(t *testing.T) {
	var zero [rngSeedLen]byte
	if _, err := deriveSeed(zero, fw(1), 1, 2, true); err != errRNGSeedZero {
		t.Fatalf("zero first output: got %v", err)
	}
	if _, err := deriveSeed(fw(1), zero, 1, 2, true); err != errRNGSeedZero {
		t.Fatalf("zero second output: got %v", err)
	}
	if _, err := deriveSeed(fw(1), fw(1), 1, 2, true); err != errRNGRepeat {
		t.Fatalf("equal outputs: got %v, want errRNGRepeat", err)
	}
	if _, err := deriveSeed(fw(1), fw(2), 1, 2, true); err != nil {
		t.Fatalf("good outputs refused: %v", err)
	}
}

// Every input moves the seed: both firmware outputs, order, CNTPCT, the
// RNDR value and its presence flag.
func TestDeriveSeedMixesEveryInput(t *testing.T) {
	base, err := deriveSeed(fw(1), fw(2), 10, 20, true)
	if err != nil {
		t.Fatal(err)
	}
	same, _ := deriveSeed(fw(1), fw(2), 10, 20, true)
	if base != same {
		t.Fatal("not deterministic")
	}
	variants := map[string][rngSeedLen]byte{}
	add := func(name string, a, b [rngSeedLen]byte, c, r uint64, h bool) {
		s, err := deriveSeed(a, b, c, r, h)
		if err != nil {
			t.Fatal(name, err)
		}
		variants[name] = s
	}
	add("a", fw(3), fw(2), 10, 20, true)
	add("b", fw(1), fw(3), 10, 20, true)
	add("swap", fw(2), fw(1), 10, 20, true)
	add("cntpct", fw(1), fw(2), 11, 20, true)
	add("rndr", fw(1), fw(2), 10, 21, true)
	add("flag", fw(1), fw(2), 10, 20, false)
	for name, s := range variants {
		if s == base {
			t.Errorf("changing %s did not change the seed", name)
		}
	}
}

func TestDeriveSeedNoAllocation(t *testing.T) {
	a, b := fw(1), fw(2)
	n := testing.AllocsPerRun(100, func() { _, _ = deriveSeed(a, b, 1, 2, true) })
	if n != 0 {
		t.Fatalf("deriveSeed allocates %v times; it runs before the Go heap exists", n)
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
		t.Fatal("consecutive blocks repeated")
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

// The published GetRNG must be served from the seeded generator through the
// pool, never from a fixed constant: two pools filled from differently
// seeded generators serve different bytes, the same seed serves the same
// bytes, served bytes are erased, and a drained pool answers short.
func TestRNGPoolServedFromSeededGenerator(t *testing.T) {
	serve := func(seed byte) []byte {
		var d chachaDRBG
		if err := d.seed(seedBytes(seed)); err != nil {
			t.Fatal(err)
		}
		var p rngPool
		p.fill(func(b []byte) { d.read(b) })
		out := make([]byte, 32)
		if n := p.take(addr(pin(&out[0])), 32); n != 32 {
			t.Fatalf("took %d, want 32", n)
		}
		for i := 0; i < 32; i++ {
			if p.buf[i] != 0 {
				t.Fatalf("served byte %d not erased", i)
			}
		}
		return out
	}
	a1, a2, b := serve(1), serve(1), serve(2)
	if !bytes.Equal(a1, a2) {
		t.Fatal("same seed served different bytes")
	}
	if bytes.Equal(a1, b) {
		t.Fatal("different seeds served the same bytes")
	}
	if bytes.Equal(a1, make([]byte, 32)) {
		t.Fatal("pool served zeros")
	}
}

func TestRNGPoolDrains(t *testing.T) {
	var p rngPool
	p.fill(func(b []byte) {
		for i := range b {
			b[i] = 0xA5
		}
	})
	out := make([]byte, rngPoolSize+10)
	// Too large: all-or-nothing, nothing written, nothing consumed.
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("oversized request is not refused up front, it ran off the pool: %v", r)
			}
		}()
		if n := p.take(addr(pin(&out[0])), uintptr(len(out))); n != 0 {
			t.Fatalf("oversized request served %d bytes, want 0", n)
		}
	}()
	for i, b := range out {
		if b != 0 {
			t.Fatalf("refused request wrote byte %d", i)
		}
	}
	if p.pos != 0 {
		t.Fatalf("refused request consumed %d pool bytes", p.pos)
	}
	// The whole pool is still servable, then empty.
	if n := p.take(addr(pin(&out[0])), rngPoolSize); n != rngPoolSize {
		t.Fatalf("full pool served %d, want %d", n, rngPoolSize)
	}
	if m := p.take(addr(pin(&out[0])), 1); m != 0 {
		t.Fatalf("empty pool served %d more bytes", m)
	}
}

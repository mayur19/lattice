package bitpack

import (
	"math/rand"
	"testing"
)

func TestWidthFor(t *testing.T) {
	for max, want := range map[uint64]uint{0: 0, 1: 1, 2: 2, 3: 2, 4: 3, 255: 8, 256: 9, 1<<32 - 1: 32} {
		if got := WidthFor(max); got != want {
			t.Errorf("WidthFor(%d) = %d, want %d", max, got, want)
		}
	}
}

func TestRoundTripAllWidths(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for w := uint(0); w <= 32; w++ {
		n := 1000
		v := New(n, w)
		want := make([]uint32, n)
		for i := range want {
			if w > 0 {
				want[i] = uint32(r.Uint64() & (1<<w - 1))
			}
			v.Set(i, want[i])
		}
		// Overwrite a few to check neighbours are untouched.
		for i := 0; i < n; i += 7 {
			if w > 0 {
				want[i] = uint32(r.Uint64() & (1<<w - 1))
			}
			v.Set(i, want[i])
		}
		buf := make([]uint32, n)
		v.Unpack(0, buf)
		for i := range want {
			if buf[i] != want[i] || v.Get(i) != want[i] {
				t.Fatalf("width %d index %d: got %d, want %d", w, i, buf[i], want[i])
			}
		}
	}
}

func TestSize(t *testing.T) {
	if b := New(1000, 3).Bytes(); b != 376 {
		t.Errorf("1000 x 3 bits = %d bytes, want 376", b)
	}
}

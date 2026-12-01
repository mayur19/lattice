// Package bitpack stores row-to-symbol pointers in the fewest bits that can
// address a field's symbol table (SPEC §7.1).
package bitpack

import "math/bits"

// Vector is a fixed-width packed array of unsigned integers. A width of 0
// is valid and means every element is 0 (a field with one distinct value).
type Vector struct {
	width uint
	n     int
	words []uint64
}

// WidthFor returns the number of bits needed to store values 0..max.
func WidthFor(max uint64) uint {
	if max == 0 {
		return 0
	}
	return uint(bits.Len64(max))
}

// New allocates a zeroed vector of n elements, each width bits wide.
// Width must be at most 32.
func New(n int, width uint) *Vector {
	if width > 32 {
		panic("bitpack: width above 32")
	}
	total := uint64(n) * uint64(width)
	return &Vector{width: width, n: n, words: make([]uint64, (total+63)/64)}
}

// Len returns the number of elements.
func (v *Vector) Len() int { return v.n }

// Width returns the element width in bits.
func (v *Vector) Width() uint { return v.width }

// Bytes returns the size of the packed storage in bytes.
func (v *Vector) Bytes() int { return len(v.words) * 8 }

// Set stores x at index i. x must fit in Width bits.
func (v *Vector) Set(i int, x uint32) {
	if v.width == 0 {
		return
	}
	pos := uint64(i) * uint64(v.width)
	w, off := pos/64, uint(pos%64)
	mask := uint64(1)<<v.width - 1
	val := uint64(x) & mask
	v.words[w] = v.words[w]&^(mask<<off) | val<<off
	if off+v.width > 64 {
		spill := off + v.width - 64
		v.words[w+1] = v.words[w+1]&^(mask>>(v.width-spill)) | val>>(v.width-spill)
	}
}

// Get returns the value at index i.
func (v *Vector) Get(i int) uint32 {
	if v.width == 0 {
		return 0
	}
	pos := uint64(i) * uint64(v.width)
	w, off := pos/64, uint(pos%64)
	mask := uint64(1)<<v.width - 1
	x := v.words[w] >> off
	if off+v.width > 64 {
		x |= v.words[w+1] << (64 - off)
	}
	return uint32(x & mask)
}

// Unpack decodes elements [from, from+len(dst)) into dst. It is the scan
// primitive; a word-at-a-time version is task LT-402.
func (v *Vector) Unpack(from int, dst []uint32) {
	for i := range dst {
		dst[i] = v.Get(from + i)
	}
}

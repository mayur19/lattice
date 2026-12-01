package bitmap

import "testing"

func TestBasics(t *testing.T) {
	b := New(130)
	for _, i := range []int{0, 63, 64, 129} {
		b.Set(i)
	}
	if b.Count() != 4 || !b.Has(64) || b.Has(65) {
		t.Fatal("set/has/count wrong")
	}
	b.Clear(64)
	var got []int
	b.ForEach(func(i int) { got = append(got, i) })
	if len(got) != 3 || got[2] != 129 {
		t.Fatalf("ForEach = %v", got)
	}
	f := Full(130)
	if f.Count() != 130 {
		t.Fatalf("Full count = %d", f.Count())
	}
	if !f.And(b).Equal(b) || b.Clone().Equal(f) {
		t.Fatal("and/equal/clone wrong")
	}
}

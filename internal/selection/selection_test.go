package selection

import (
	"testing"

	"lattice/internal/model"
	"lattice/internal/value"
)

func TestSetIsImmutable(t *testing.T) {
	a := Empty().Select(1, []uint32{3, 4})
	b := a.Toggle(1, 3)
	c := b.Clear(1)
	if !a.Contains(1, 3) || b.Contains(1, 3) || !b.Contains(1, 4) || c.Has(1) {
		t.Fatal("operations changed the receiver or did the wrong thing")
	}
	if got := a.Values(1); len(got) != 2 || got[0] != 3 {
		t.Fatalf("Values = %v", got)
	}
	if b.Toggle(1, 4).Has(1) {
		t.Fatal("toggling the last value off must clear the field")
	}
	if Empty().Select(2, nil).Has(2) {
		t.Fatal("selecting nothing must clear")
	}
}

func TestStateCodes(t *testing.T) {
	for s := Excluded; s <= SelectedExcluded; s++ {
		back, err := ParseShort(s.Short())
		if err != nil || back != s {
			t.Fatalf("%s round trip", s)
		}
	}
	if _, err := ParseShort('Q'); err == nil {
		t.Fatal("bad code accepted")
	}
}

func TestApplyErrors(t *testing.T) {
	m := model.New()
	b, _ := m.NewTable("T", []string{"A"})
	_ = b.Add([]value.Value{value.Text("x")})
	b.Finish()
	none := func(Set) ([][]State, error) { return nil, nil }
	if _, err := Apply(m, Empty(), Op{Kind: "select", Field: "B", Value: []string{"x"}}, none); err == nil {
		t.Error("unknown field accepted")
	}
	if _, err := Apply(m, Empty(), Op{Kind: "select", Field: "A", Value: []string{"y"}}, none); err == nil {
		t.Error("unknown value accepted")
	}
	if _, err := Apply(m, Empty(), Op{Kind: "explode", Field: "A"}, none); err == nil {
		t.Error("unknown op accepted")
	}
	s, err := Apply(m, Empty(), Op{Kind: "select", Field: "A", Value: []string{"x"}}, none)
	if err != nil || !s.Has(0) {
		t.Fatalf("select failed: %v", err)
	}
}

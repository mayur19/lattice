package reference

import (
	"testing"

	"lattice/internal/model"
	"lattice/internal/selection"
	"lattice/internal/value"
)

func build(t *testing.T, tables map[string][][]string, order []string) *model.Model {
	t.Helper()
	m := model.New()
	for _, name := range order {
		rows := tables[name]
		b, err := m.NewTable(name, rows[0])
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows[1:] {
			vals := make([]value.Value, len(r))
			for i, c := range r {
				vals[i] = value.Parse(c)
			}
			if err := b.Add(vals); err != nil {
				t.Fatal(err)
			}
		}
		b.Finish()
	}
	return m
}

// The virtual table of the star-orphans fixture has six rows: three joined
// order rows, Cy without orders, order O4 without customer or product, and
// Pot without orders. Worked out by hand in tests/fixtures/02-star-orphans.json.
func TestVirtualRowCount(t *testing.T) {
	m := build(t, map[string][][]string{
		"Customers": {{"CustomerID", "Customer"}, {"C1", "Ann"}, {"C2", "Bob"}, {"C3", "Cy"}},
		"Orders":    {{"OrderID", "CustomerID", "ProductID"}, {"O1", "C1", "P1"}, {"O2", "C1", "P2"}, {"O3", "C2", "P1"}, {"O4", "C9", "P3"}},
		"Products":  {{"ProductID", "Product"}, {"P1", "Tea"}, {"P2", "Mug"}, {"P4", "Pot"}},
	}, []string{"Customers", "Orders", "Products"})
	r, err := New(m)
	if err != nil {
		t.Fatal(err)
	}
	if r.Rows() != 6 {
		t.Fatalf("virtual rows = %d, want 6", r.Rows())
	}
}

// Join order must not change the virtual table: full outer joins along a
// tree with null-rejecting keys are associative.
func TestJoinOrderIndependent(t *testing.T) {
	tables := map[string][][]string{
		"A": {{"K", "X"}, {"1", "a"}, {"2", "b"}, {"5", "e"}},
		"B": {{"K", "J"}, {"1", "p"}, {"3", "q"}, {"1", "r"}},
		"C": {{"J", "Y"}, {"p", "u"}, {"z", "v"}},
	}
	var counts []int
	var states [][][]selection.State
	for _, order := range [][]string{{"A", "B", "C"}, {"C", "B", "A"}, {"B", "C", "A"}} {
		m := build(t, tables, order)
		r, err := New(m)
		if err != nil {
			t.Fatal(err)
		}
		counts = append(counts, r.Rows())
		f, _ := m.Field("Y")
		id, _ := f.Lookup(value.Text("u"))
		st, _ := r.States(selection.Empty().Select(f.Index, []uint32{id}))
		x, _ := m.Field("X")
		xa, _ := x.Lookup(value.Text("a"))
		xb, _ := x.Lookup(value.Text("b"))
		states = append(states, [][]selection.State{{st[x.Index][xa], st[x.Index][xb]}})
	}
	for i := 1; i < len(counts); i++ {
		if counts[i] != counts[0] {
			t.Errorf("row counts differ by join order: %v", counts)
		}
		if states[i][0][0] != states[0][0][0] || states[i][0][1] != states[0][0][1] {
			t.Errorf("states differ by join order: %v", states)
		}
	}
	// Y=u -> J=p -> B rows (1,p) -> K=1 -> A row a. So a possible, b excluded.
	if states[0][0][0] != selection.Possible || states[0][0][1] != selection.Excluded {
		t.Errorf("X states = %v, want [possible excluded]", states[0][0])
	}
}

func TestRejectsLoops(t *testing.T) {
	m := build(t, map[string][][]string{
		"A": {{"P", "Q"}, {"1", "1"}},
		"B": {{"Q", "R"}, {"1", "1"}},
		"C": {{"R", "P"}, {"1", "1"}},
	}, []string{"A", "B", "C"})
	if _, err := New(m); err == nil {
		t.Fatal("loop accepted")
	}
}

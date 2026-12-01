package model

import (
	"strings"
	"testing"

	"lattice/internal/notimpl"
	"lattice/internal/value"
)

func add(t *testing.T, m *Model, name string, fields []string, rows ...[]string) {
	t.Helper()
	b, err := m.NewTable(name, fields)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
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

func TestSharedSymbolTables(t *testing.T) {
	m := New()
	add(t, m, "A", []string{"K", "X"}, []string{"1", "a"}, []string{"2", "b"})
	add(t, m, "B", []string{"K", "Y"}, []string{"2.0", "p"}, []string{"3", "q"})
	k, _ := m.Field("K")
	if k.Cardinality() != 3 || len(k.Tables) != 2 {
		t.Fatalf("K: %d symbols, tables %v", k.Cardinality(), k.Tables)
	}
	if k.Symbols[1].Text != "2" {
		t.Errorf("symbol keeps first text, got %q", k.Symbols[1].Text)
	}
	b, _ := m.Table("B")
	if got := b.Columns[0].Ptrs.Get(0); got != 1 {
		t.Errorf("B.K row 0 = %d, want symbol 1", got)
	}
	if len(m.Links()) != 1 || len(m.Shared()) != 1 {
		t.Errorf("links %v shared %v", m.Links(), m.Shared())
	}
	if err := m.Check(); err != nil {
		t.Fatal(err)
	}
}

func TestRepackWhenFieldGrows(t *testing.T) {
	m := New()
	add(t, m, "A", []string{"K"}, []string{"1"}, []string{"2"})
	rows := [][]string{}
	for i := 0; i < 40; i++ {
		rows = append(rows, []string{value.Number(float64(i + 10)).Text})
	}
	add(t, m, "B", []string{"K"}, rows...)
	a, _ := m.Table("A")
	if a.Columns[0].Ptrs.Get(1) != 1 || a.Columns[0].Ptrs.Width() < 6 {
		t.Fatalf("A not repacked: width %d", a.Columns[0].Ptrs.Width())
	}
}

func TestCheckDetectsSyntheticKey(t *testing.T) {
	m := New()
	add(t, m, "A", []string{"K1", "K2", "X"}, []string{"1", "1", "a"})
	add(t, m, "B", []string{"K1", "K2", "Y"}, []string{"1", "1", "b"})
	err := m.Check()
	if notimpl.TaskOf(err) != "LT-231" || !strings.Contains(err.Error(), "K1") {
		t.Fatalf("got %v", err)
	}
}

func TestCheckDetectsLoop(t *testing.T) {
	m := New()
	add(t, m, "A", []string{"P", "Q"}, []string{"1", "1"})
	add(t, m, "B", []string{"Q", "R"}, []string{"1", "1"})
	add(t, m, "C", []string{"R", "P"}, []string{"1", "1"})
	err := m.Check()
	if notimpl.TaskOf(err) != "LT-235" {
		t.Fatalf("got %v", err)
	}
	for _, n := range []string{"A", "B", "C"} {
		if !strings.Contains(err.Error(), n) {
			t.Errorf("loop error %q lacks table %s", err, n)
		}
	}
}

func TestHubIsNotALoop(t *testing.T) {
	m := New()
	add(t, m, "A", []string{"K", "X"}, []string{"1", "a"})
	add(t, m, "B", []string{"K", "Y"}, []string{"1", "b"})
	add(t, m, "C", []string{"K", "Z"}, []string{"1", "c"})
	if err := m.Check(); err != nil {
		t.Fatalf("three tables on one key are a hub, not a loop: %v", err)
	}
}

func TestNewTableErrors(t *testing.T) {
	m := New()
	if _, err := m.NewTable("T", []string{"A", "A"}); err == nil {
		t.Error("duplicate field accepted")
	}
	if _, err := m.NewTable("T", nil); err == nil {
		t.Error("empty table accepted")
	}
	add(t, m, "T", []string{"A"}, []string{"1"})
	if _, err := m.NewTable("T", []string{"A"}); notimpl.TaskOf(err) != "LT-214" {
		t.Errorf("second table T: %v", err)
	}
}

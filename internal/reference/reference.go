// Package reference is the executable definition of selection semantics
// (SPEC §5.3). It is deliberately simple and slow: it materialises the
// virtual table that the model stands for (the full outer natural join of
// every connected group of tables) and answers every question by scanning
// it. The fast engine must produce exactly the same states; the
// conformance runner checks that.
//
// Do not optimise this package. Its value is that it is obviously correct.
// It is meant for models of up to a few thousand rows.
package reference

import (
	"fmt"

	"lattice/internal/model"
	"lattice/internal/selection"
)

// null marks a field with no value in a virtual row (a side of an outer
// join that had no match).
const null = -1

// Ref answers selection questions for one model.
type Ref struct {
	m *model.Model
	// rows of the virtual table: one []int32 per row, indexed by field,
	// holding a symbol id or null. Rows of different connected groups never
	// share a non-null field.
	rows [][]int32
	// group of each field (connected group of tables it belongs to).
	group []int
}

// New materialises the virtual table of m. The model must pass Check:
// loops and synthetic keys have no defined virtual table.
func New(m *model.Model) (*Ref, error) {
	if err := m.Check(); err != nil {
		return nil, fmt.Errorf("reference: %w", err)
	}
	r := &Ref{m: m, group: make([]int, len(m.Fields))}
	seen := make([]bool, len(m.Tables))
	g := 0
	for t := range m.Tables {
		if seen[t] {
			continue
		}
		order := r.component(t, seen)
		for _, ti := range order {
			for _, c := range m.Tables[ti].Columns {
				r.group[c.Field] = g
			}
		}
		r.rows = append(r.rows, r.outerJoin(order)...)
		g++
	}
	return r, nil
}

// component returns the tables connected to start, in breadth-first order,
// so each table after the first shares a field with an earlier one.
func (r *Ref) component(start int, seen []bool) []int {
	order := []int{start}
	seen[start] = true
	for i := 0; i < len(order); i++ {
		for _, c := range r.m.Tables[order[i]].Columns {
			for _, other := range r.m.Fields[c.Field].Tables {
				if !seen[other] {
					seen[other] = true
					order = append(order, other)
				}
			}
		}
	}
	return order
}

// outerJoin joins the tables in order with full outer natural joins.
func (r *Ref) outerJoin(order []int) [][]int32 {
	nf := len(r.m.Fields)
	joined := map[int]bool{} // fields present so far
	var acc [][]int32
	for _, ti := range order {
		t := r.m.Tables[ti]
		// Rows of t as virtual rows.
		trows := make([][]int32, t.Rows)
		for i := range trows {
			row := make([]int32, nf)
			for f := range row {
				row[f] = null
			}
			for _, c := range t.Columns {
				row[c.Field] = int32(c.Ptrs.Get(i))
			}
			trows[i] = row
		}
		var on []int
		for _, c := range t.Columns {
			if joined[c.Field] {
				on = append(on, c.Field)
			}
		}
		if acc == nil {
			acc = trows
		} else {
			acc = fullOuter(acc, trows, on)
		}
		for _, c := range t.Columns {
			joined[c.Field] = true
		}
	}
	return acc
}

// fullOuter joins left and right on equality of every field in on. A null
// never matches. Unmatched rows from either side are kept as they are.
func fullOuter(left, right [][]int32, on []int) [][]int32 {
	var out [][]int32
	matched := make([]bool, len(right))
	for _, l := range left {
		hit := false
		for ri, rr := range right {
			if !matches(l, rr, on) {
				continue
			}
			hit = true
			matched[ri] = true
			row := make([]int32, len(l))
			for f := range row {
				row[f] = l[f]
				if row[f] == null {
					row[f] = rr[f]
				}
			}
			out = append(out, row)
		}
		if !hit {
			out = append(out, l)
		}
	}
	for ri, rr := range right {
		if !matched[ri] {
			out = append(out, rr)
		}
	}
	return out
}

func matches(a, b []int32, on []int) bool {
	for _, f := range on {
		if a[f] == null || a[f] != b[f] {
			return false
		}
	}
	return true
}

// Rows returns the number of virtual rows (for tests and diagnostics).
func (r *Ref) Rows() int { return len(r.rows) }

// States computes the state of every value of every field (SPEC §5.2).
//
// A virtual row satisfies a selection in field f when its value of f is
// not null and is selected. Values that occur in rows satisfying every
// selection of their group are possible. For a field with a selection, the
// rows that satisfy every selection except its own decide which of its
// values are selected and which are alternative.
func (r *Ref) States(s selection.Set) ([][]selection.State, error) {
	sel := s.Fields()
	full := make([]map[int32]bool, len(r.m.Fields))    // values in rows passing all selections
	without := make([]map[int32]bool, len(r.m.Fields)) // values in rows passing all but the field's own
	for f := range full {
		full[f] = map[int32]bool{}
		without[f] = map[int32]bool{}
	}
	for _, row := range r.rows {
		var failed []int
		for _, f := range sel {
			if row[f] == null && r.inOtherGroup(row, f) {
				continue // selections never reach other groups
			}
			if row[f] == null || !s.Contains(f, uint32(row[f])) {
				failed = append(failed, f)
			}
		}
		for f, v := range row {
			if v == null {
				continue
			}
			if len(failed) == 0 {
				full[f][v] = true
				without[f][v] = true
			} else if len(failed) == 1 && failed[0] == f {
				without[f][v] = true
			}
		}
	}

	out := make([][]selection.State, len(r.m.Fields))
	for _, fld := range r.m.Fields {
		st := make([]selection.State, fld.Cardinality())
		for id := range st {
			v := int32(id)
			switch {
			case !s.Has(fld.Index) && full[fld.Index][v]:
				st[id] = selection.Possible
			case !s.Has(fld.Index):
				st[id] = selection.Excluded
			case s.Contains(fld.Index, uint32(id)) && without[fld.Index][v]:
				st[id] = selection.Selected
			case s.Contains(fld.Index, uint32(id)):
				st[id] = selection.SelectedExcluded
			case without[fld.Index][v]:
				st[id] = selection.Alternative
			default:
				st[id] = selection.Excluded
			}
		}
		out[fld.Index] = st
	}
	return out, nil
}

// inOtherGroup reports whether row belongs to a different connected group
// than field f. Every row has at least one non-null field.
func (r *Ref) inOtherGroup(row []int32, f int) bool {
	for g, v := range row {
		if v != null {
			return r.group[g] != r.group[f]
		}
	}
	return true
}

// Func adapts the reference to selection.StatesFunc.
func (r *Ref) Func() selection.StatesFunc { return r.States }

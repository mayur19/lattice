// Package engine is the fast selection engine (SPEC §8). Today it handles
// models with a single table, and any model while nothing is selected.
// Propagation across associations is task LT-401; everything the reference
// package can do, this package must eventually do within the budgets in
// tests/perf/budgets.json.
package engine

import (
	"lattice/internal/bitmap"
	"lattice/internal/model"
	"lattice/internal/notimpl"
	"lattice/internal/selection"
)

// blockRows is the number of rows unpacked per scan step.
const blockRows = 4096

// Engine computes field states for one model.
type Engine struct {
	m *model.Model
}

// New returns an engine for m. The model must not change afterwards.
func New(m *model.Model) *Engine { return &Engine{m: m} }

// Model returns the engine's model.
func (e *Engine) Model() *model.Model { return e.m }

// States computes the state of every value of every field for s.
func (e *Engine) States(s selection.Set) ([][]selection.State, error) {
	if len(s.Fields()) == 0 {
		return e.allPossible(), nil
	}
	if len(e.m.Tables) != 1 {
		return nil, notimpl.New("LT-401", "selection propagation across associated tables")
	}
	return e.singleTable(s), nil
}

func (e *Engine) allPossible() [][]selection.State {
	out := make([][]selection.State, len(e.m.Fields))
	for _, f := range e.m.Fields {
		st := make([]selection.State, f.Cardinality())
		for i := range st {
			st[i] = selection.Possible
		}
		out[f.Index] = st
	}
	return out
}

// singleTable handles the one-table case: filter rows by every selection,
// then collect the symbols present in the surviving rows. For each field
// with a selection the filter is recomputed without that field to find
// alternatives.
func (e *Engine) singleTable(s selection.Set) [][]selection.State {
	t := e.m.Tables[0]
	fields := s.Fields()

	// Per selected field: a symbol mask, and the row mask it produces.
	rowMasks := make(map[int]*bitmap.Bitmap, len(fields))
	for _, f := range fields {
		symMask := bitmap.New(e.m.Fields[f].Cardinality())
		for _, id := range s.Values(f) {
			symMask.Set(int(id))
		}
		rowMasks[f] = e.filterRows(t, t.ColumnOf(f), symMask)
	}

	combine := func(skip int) *bitmap.Bitmap {
		var acc *bitmap.Bitmap
		for _, f := range fields {
			if f == skip {
				continue
			}
			if acc == nil {
				acc = rowMasks[f].Clone()
			} else {
				acc = acc.And(rowMasks[f])
			}
		}
		return acc // nil: no restriction
	}

	full := combine(-1)
	out := make([][]selection.State, len(e.m.Fields))
	for ci, c := range t.Columns {
		fld := e.m.Fields[c.Field]
		st := make([]selection.State, fld.Cardinality())
		if !s.Has(fld.Index) {
			present := e.present(t, ci, full, fld.Cardinality())
			for id := range st {
				if present.Has(id) {
					st[id] = selection.Possible
				}
			}
		} else {
			present := e.present(t, ci, combine(fld.Index), fld.Cardinality())
			for id := range st {
				sel := s.Contains(fld.Index, uint32(id))
				poss := present.Has(id)
				switch {
				case sel && poss:
					st[id] = selection.Selected
				case sel:
					st[id] = selection.SelectedExcluded
				case poss:
					st[id] = selection.Alternative
				}
			}
		}
		out[fld.Index] = st
	}
	return out
}

// filterRows returns the rows of column ci whose symbol is in symMask.
func (e *Engine) filterRows(t *model.Table, ci int, symMask *bitmap.Bitmap) *bitmap.Bitmap {
	rows := bitmap.New(t.Rows)
	buf := make([]uint32, blockRows)
	ptrs := t.Columns[ci].Ptrs
	for base := 0; base < t.Rows; base += blockRows {
		n := blockRows
		if base+n > t.Rows {
			n = t.Rows - base
		}
		ptrs.Unpack(base, buf[:n])
		for i, id := range buf[:n] {
			if symMask.Has(int(id)) {
				rows.Set(base + i)
			}
		}
	}
	return rows
}

// present returns the symbols of column ci that occur in rows (nil: all
// rows).
func (e *Engine) present(t *model.Table, ci int, rows *bitmap.Bitmap, card int) *bitmap.Bitmap {
	out := bitmap.New(card)
	ptrs := t.Columns[ci].Ptrs
	if rows == nil {
		buf := make([]uint32, blockRows)
		for base := 0; base < t.Rows; base += blockRows {
			n := blockRows
			if base+n > t.Rows {
				n = t.Rows - base
			}
			ptrs.Unpack(base, buf[:n])
			for _, id := range buf[:n] {
				out.Set(int(id))
			}
		}
		return out
	}
	rows.ForEach(func(r int) { out.Set(int(ptrs.Get(r))) })
	return out
}

// Func adapts the engine to selection.StatesFunc.
func (e *Engine) Func() selection.StatesFunc { return e.States }

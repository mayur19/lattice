package selection

import (
	"fmt"

	"lattice/internal/model"
	"lattice/internal/value"
)

// StatesFunc computes the state of every value of every field for a set:
// result[field][symbol].
type StatesFunc func(Set) ([][]State, error)

// Resolve maps value texts of field f to symbol ids. Unknown values are an
// error (SPEC §5.4.1).
func Resolve(f *model.Field, texts []string) ([]uint32, error) {
	ids := make([]uint32, 0, len(texts))
	for _, t := range texts {
		id, ok := f.Lookup(value.Parse(t))
		if !ok {
			id, ok = f.Lookup(value.Text(t))
		}
		if !ok {
			return nil, fmt.Errorf("field %s has no value %q", f.Name, t)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// Apply performs one operation (SPEC §5.4) and returns the new set. The
// states function is consulted only by operations defined in terms of the
// current states (select-excluded, select-possible).
func Apply(m *model.Model, s Set, op Op, states StatesFunc) (Set, error) {
	if op.Kind == "clear-all" {
		return Empty(), nil
	}
	f, ok := m.Field(op.Field)
	if !ok {
		return s, fmt.Errorf("unknown field %q", op.Field)
	}
	switch op.Kind {
	case "select":
		ids, err := Resolve(f, op.Value)
		if err != nil {
			return s, err
		}
		return s.Select(f.Index, ids), nil
	case "toggle":
		ids, err := Resolve(f, op.Value)
		if err != nil {
			return s, err
		}
		out := s
		for _, id := range ids {
			out = out.Toggle(f.Index, id)
		}
		return out, nil
	case "clear":
		return s.Clear(f.Index), nil
	case "select-excluded", "select-possible":
		st, err := states(s)
		if err != nil {
			return s, err
		}
		var ids []uint32
		for id, v := range st[f.Index] {
			if op.Kind == "select-excluded" && (v == Excluded || v == Alternative) ||
				op.Kind == "select-possible" && (v == Possible || v == Selected || v == Alternative) {
				ids = append(ids, uint32(id))
			}
		}
		if len(ids) == 0 {
			return s, nil
		}
		return s.Select(f.Index, ids), nil
	}
	return s, fmt.Errorf("unknown operation %q", op.Kind)
}

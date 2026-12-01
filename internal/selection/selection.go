// Package selection defines selection sets, the per-value states that
// result from them, and the operations that change them (SPEC §5).
package selection

import (
	"fmt"
	"sort"
)

// State is the state of one field value after propagation.
type State uint8

// The value states of SPEC §5.2.
const (
	Excluded         State = iota // grey: not associated with the selections
	Possible                      // white: associated, field has no selection
	Selected                      // green: selected and still associated
	Alternative                   // light grey: would be possible without this field's own selection
	SelectedExcluded              // selected, but excluded by selections in other fields
)

var stateNames = [...]string{"excluded", "possible", "selected", "alternative", "selected-excluded"}

func (s State) String() string {
	if int(s) < len(stateNames) {
		return stateNames[s]
	}
	return fmt.Sprintf("state(%d)", s)
}

// Short returns a one-letter code used in fixtures: X P S A E.
func (s State) Short() byte { return "XPSAE"[s] }

// ParseShort is the inverse of Short.
func ParseShort(c byte) (State, error) {
	switch c {
	case 'X':
		return Excluded, nil
	case 'P':
		return Possible, nil
	case 'S':
		return Selected, nil
	case 'A':
		return Alternative, nil
	case 'E':
		return SelectedExcluded, nil
	}
	return 0, fmt.Errorf("unknown state code %q", c)
}

// Set holds the selected symbol ids per field. A field with no entry (or an
// empty entry) has no selection. Sets are values: every operation returns a
// new Set and leaves the receiver unchanged.
type Set struct {
	sel map[int]map[uint32]bool
}

// Empty returns a set with no selections.
func Empty() Set { return Set{sel: map[int]map[uint32]bool{}} }

// Fields returns the fields that have a selection, ascending.
func (s Set) Fields() []int {
	out := make([]int, 0, len(s.sel))
	for f, v := range s.sel {
		if len(v) > 0 {
			out = append(out, f)
		}
	}
	sort.Ints(out)
	return out
}

// Has reports whether field f has a selection.
func (s Set) Has(f int) bool { return len(s.sel[f]) > 0 }

// Values returns the selected symbol ids of field f, ascending.
func (s Set) Values(f int) []uint32 {
	out := make([]uint32, 0, len(s.sel[f]))
	for id := range s.sel[f] {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Contains reports whether symbol id of field f is selected.
func (s Set) Contains(f int, id uint32) bool { return s.sel[f][id] }

func (s Set) clone() Set {
	c := Empty()
	for f, v := range s.sel {
		if len(v) == 0 {
			continue
		}
		m := make(map[uint32]bool, len(v))
		for id := range v {
			m[id] = true
		}
		c.sel[f] = m
	}
	return c
}

// Select replaces the selection in field f with ids. An empty list clears
// the field.
func (s Set) Select(f int, ids []uint32) Set {
	c := s.clone()
	if len(ids) == 0 {
		delete(c.sel, f)
		return c
	}
	m := make(map[uint32]bool, len(ids))
	for _, id := range ids {
		m[id] = true
	}
	c.sel[f] = m
	return c
}

// Toggle adds id to field f's selection, or removes it if present.
func (s Set) Toggle(f int, id uint32) Set {
	c := s.clone()
	m := c.sel[f]
	if m == nil {
		m = map[uint32]bool{}
		c.sel[f] = m
	}
	if m[id] {
		delete(m, id)
	} else {
		m[id] = true
	}
	if len(m) == 0 {
		delete(c.sel, f)
	}
	return c
}

// Clear removes the selection in field f.
func (s Set) Clear(f int) Set {
	c := s.clone()
	delete(c.sel, f)
	return c
}

// Without returns the set minus field f; used to compute alternatives.
func (s Set) Without(f int) Set { return s.Clear(f) }

// Op is one step of a selection sequence, as used by the conformance
// suites and the HTTP API.
type Op struct {
	Kind  string   `json:"op"` // select, toggle, clear, clear-all, select-excluded, select-possible
	Field string   `json:"field,omitempty"`
	Value []string `json:"values,omitempty"`
}

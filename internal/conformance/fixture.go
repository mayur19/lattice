// Package conformance compares the fast engine with hand-verified fixtures
// and with the reference implementation (SPEC §12).
package conformance

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"lattice/internal/model"
	"lattice/internal/selection"
	"lattice/internal/value"
)

// Fixture is a small model with selection steps whose expected states were
// worked out by hand.
type Fixture struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Tables      []FixtureTable `json:"tables"`
	Steps       []Step         `json:"steps"`
	File        string         `json:"-"`
}

// FixtureTable is one table of a fixture, cells as text.
type FixtureTable struct {
	Name   string     `json:"name"`
	Fields []string   `json:"fields"`
	Rows   [][]string `json:"rows"`
}

// Step applies ops to the selection left by the previous step, then checks
// the states. Expect maps field name to "value:code value:code ..." with
// codes X P S A E (selection.State.Short). Every value of every field must
// be listed.
type Step struct {
	Ops    []selection.Op    `json:"ops"`
	Expect map[string]string `json:"expect"`
}

// LoadFixtures reads every *.json fixture in dir, sorted by file name.
func LoadFixtures(dir string) ([]*Fixture, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var out []*Fixture
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		fx := &Fixture{}
		if err := json.Unmarshal(b, fx); err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		fx.File = filepath.Base(p)
		out = append(out, fx)
	}
	return out, nil
}

// Model builds the fixture's model.
func (fx *Fixture) Model() (*model.Model, error) {
	m := model.New()
	for _, t := range fx.Tables {
		b, err := m.NewTable(t.Name, t.Fields)
		if err != nil {
			return nil, err
		}
		for _, r := range t.Rows {
			row := make([]value.Value, len(r))
			for i, c := range r {
				row[i] = value.Parse(c)
			}
			if err := b.Add(row); err != nil {
				return nil, err
			}
		}
		b.Finish()
	}
	return m, nil
}

// Expected parses a step's expectation into states per field per symbol.
// It fails if a field or value is unknown, or if any value of any field is
// missing.
func Expected(m *model.Model, st Step) ([][]selection.State, error) {
	out := make([][]selection.State, len(m.Fields))
	for _, f := range m.Fields {
		spec, ok := st.Expect[f.Name]
		if !ok {
			return nil, fmt.Errorf("expectation missing field %s", f.Name)
		}
		states := make([]selection.State, f.Cardinality())
		have := make([]bool, f.Cardinality())
		for _, item := range strings.Fields(spec) {
			i := strings.LastIndexByte(item, ':')
			if i < 0 || i != len(item)-2 {
				return nil, fmt.Errorf("field %s: bad item %q", f.Name, item)
			}
			ids, err := selection.Resolve(f, []string{item[:i]})
			if err != nil {
				return nil, err
			}
			s, err := selection.ParseShort(item[i+1])
			if err != nil {
				return nil, err
			}
			states[ids[0]], have[ids[0]] = s, true
		}
		for id, h := range have {
			if !h {
				return nil, fmt.Errorf("field %s: value %q has no expected state", f.Name, f.Symbols[id].Text)
			}
		}
		out[f.Index] = states
	}
	if len(st.Expect) != len(m.Fields) {
		return nil, fmt.Errorf("expectation lists %d fields, model has %d", len(st.Expect), len(m.Fields))
	}
	return out, nil
}

// Diff describes the first difference between two state tables, or ""
// when they are equal.
func Diff(m *model.Model, want, got [][]selection.State) string {
	for f := range want {
		for id := range want[f] {
			if got[f][id] != want[f][id] {
				return fmt.Sprintf("%s=%s: want %s, got %s", m.Fields[f].Name, m.Fields[f].Symbols[id].Text, want[f][id], got[f][id])
			}
		}
	}
	return ""
}

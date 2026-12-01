// Package model holds an associative data model: fields with shared symbol
// tables, and tables whose columns point into those symbol tables
// (SPEC §3 and §4).
package model

import (
	"fmt"
	"sort"

	"lattice/internal/bitpack"
	"lattice/internal/notimpl"
	"lattice/internal/value"
)

// Field is a named field with one symbol table shared by every table that
// contains a column of that name. Symbol indices are assigned in load order.
type Field struct {
	Name    string
	Index   int
	Symbols []value.Value
	lookup  map[string]uint32
	Tables  []int // indices of tables that contain this field, ascending
}

// Intern returns the symbol index of v, adding it if new.
func (f *Field) Intern(v value.Value) uint32 {
	k := v.Key()
	if id, ok := f.lookup[k]; ok {
		return id
	}
	id := uint32(len(f.Symbols))
	f.Symbols = append(f.Symbols, v)
	f.lookup[k] = id
	return id
}

// Lookup returns the symbol index of v and whether it exists.
func (f *Field) Lookup(v value.Value) (uint32, bool) {
	id, ok := f.lookup[v.Key()]
	return id, ok
}

// Cardinality returns the number of distinct values.
func (f *Field) Cardinality() int { return len(f.Symbols) }

// Column is one field of a table: a packed pointer per row into the field's
// symbol table.
type Column struct {
	Field int
	Ptrs  *bitpack.Vector
}

// Table is a set of rows over a list of fields.
type Table struct {
	Name    string
	Index   int
	Rows    int
	Columns []Column
}

// ColumnOf returns the column position of field f in t, or -1.
func (t *Table) ColumnOf(f int) int {
	for i, c := range t.Columns {
		if c.Field == f {
			return i
		}
	}
	return -1
}

// Model is a complete associative model.
type Model struct {
	Fields  []*Field
	Tables  []*Table
	byName  map[string]int
	tableBy map[string]int
}

// New returns an empty model.
func New() *Model {
	return &Model{byName: map[string]int{}, tableBy: map[string]int{}}
}

// Field returns the field with the given name.
func (m *Model) Field(name string) (*Field, bool) {
	i, ok := m.byName[name]
	if !ok {
		return nil, false
	}
	return m.Fields[i], true
}

// Table returns the table with the given name.
func (m *Model) Table(name string) (*Table, bool) {
	i, ok := m.tableBy[name]
	if !ok {
		return nil, false
	}
	return m.Tables[i], true
}

func (m *Model) fieldFor(name string) *Field {
	if i, ok := m.byName[name]; ok {
		return m.Fields[i]
	}
	f := &Field{Name: name, Index: len(m.Fields), lookup: map[string]uint32{}}
	m.Fields = append(m.Fields, f)
	m.byName[name] = f.Index
	return f
}

// TableBuilder accumulates rows for one table. Rows are interned into the
// model's shared symbol tables as they arrive, and packed on Finish.
type TableBuilder struct {
	m      *Model
	name   string
	fields []*Field
	ids    [][]uint32 // per column, symbol id per row
}

// NewTable starts a table with the given field names. Field names that
// already exist in the model associate the new table with existing tables
// (SPEC §4.1). Duplicate names within one table are an error.
func (m *Model) NewTable(name string, fieldNames []string) (*TableBuilder, error) {
	if _, dup := m.tableBy[name]; dup {
		return nil, notimpl.New("LT-214", "auto-concatenation into existing table "+name)
	}
	seen := map[string]bool{}
	b := &TableBuilder{m: m, name: name}
	for _, fn := range fieldNames {
		if seen[fn] {
			return nil, fmt.Errorf("table %s: field %s listed twice", name, fn)
		}
		seen[fn] = true
		b.fields = append(b.fields, m.fieldFor(fn))
		b.ids = append(b.ids, nil)
	}
	if len(b.fields) == 0 {
		return nil, fmt.Errorf("table %s: no fields", name)
	}
	return b, nil
}

// Add appends one row. len(row) must equal the number of fields.
func (b *TableBuilder) Add(row []value.Value) error {
	if len(row) != len(b.fields) {
		return fmt.Errorf("table %s: row has %d values, want %d", b.name, len(row), len(b.fields))
	}
	for i, v := range row {
		b.ids[i] = append(b.ids[i], b.fields[i].Intern(v))
	}
	return nil
}

// AddIDs appends one row of symbol ids that the caller interned already.
// The generator uses it to avoid building values for millions of rows.
func (b *TableBuilder) AddIDs(ids []uint32) {
	for i, id := range ids {
		b.ids[i] = append(b.ids[i], id)
	}
}

// FieldOf returns the field for column i, for callers using AddIDs.
func (b *TableBuilder) FieldOf(i int) *Field { return b.fields[i] }

// Finish packs the columns and registers the table in the model.
func (b *TableBuilder) Finish() *Table {
	t := &Table{Name: b.name, Index: len(b.m.Tables)}
	if len(b.ids) > 0 {
		t.Rows = len(b.ids[0])
	}
	for i, f := range b.fields {
		// Width is sized for the symbol table as it stands; fields that
		// later grow past it are repacked by Repack.
		w := bitpack.WidthFor(uint64(maxInt(f.Cardinality()-1, 0)))
		v := bitpack.New(t.Rows, w)
		for r, id := range b.ids[i] {
			v.Set(r, id)
		}
		t.Columns = append(t.Columns, Column{Field: f.Index, Ptrs: v})
		f.Tables = append(f.Tables, t.Index)
	}
	b.m.Tables = append(b.m.Tables, t)
	b.m.tableBy[t.Name] = t.Index
	b.m.repack()
	return t
}

// repack widens any column whose field's symbol table outgrew its width
// because a later table added new symbols.
func (m *Model) repack() {
	for _, t := range m.Tables {
		for ci, c := range t.Columns {
			f := m.Fields[c.Field]
			need := bitpack.WidthFor(uint64(maxInt(f.Cardinality()-1, 0)))
			if need <= c.Ptrs.Width() {
				continue
			}
			nv := bitpack.New(t.Rows, need)
			for r := 0; r < t.Rows; r++ {
				nv.Set(r, c.Ptrs.Get(r))
			}
			t.Columns[ci].Ptrs = nv
		}
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Link is an association between two tables through one shared field.
type Link struct {
	Field int
	A, B  int // table indices, A < B
}

// Links returns every pairwise association, ordered by field then tables.
func (m *Model) Links() []Link {
	var out []Link
	for _, f := range m.Fields {
		for i := 0; i < len(f.Tables); i++ {
			for j := i + 1; j < len(f.Tables); j++ {
				out = append(out, Link{Field: f.Index, A: f.Tables[i], B: f.Tables[j]})
			}
		}
	}
	return out
}

// Shared returns the fields that appear in more than one table (key fields).
func (m *Model) Shared() []int {
	var out []int
	for _, f := range m.Fields {
		if len(f.Tables) > 1 {
			out = append(out, f.Index)
		}
	}
	return out
}

// Check validates the association structure (SPEC §4.3, §4.4): two tables
// may share at most one field, and the table graph must be free of loops.
// Detecting both is built; resolving them (synthetic keys, loosely coupled
// tables) is not.
func (m *Model) Check() error {
	pair := map[[2]int][]string{}
	for _, l := range m.Links() {
		k := [2]int{l.A, l.B}
		pair[k] = append(pair[k], m.Fields[l.Field].Name)
	}
	keys := make([][2]int, 0, len(pair))
	for k := range pair {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i][0] != keys[j][0] {
			return keys[i][0] < keys[j][0]
		}
		return keys[i][1] < keys[j][1]
	})
	for _, k := range keys {
		if len(pair[k]) > 1 {
			return notimpl.New("LT-231", fmt.Sprintf("synthetic key for tables %s and %s over %v",
				m.Tables[k[0]].Name, m.Tables[k[1]].Name, pair[k]))
		}
	}
	if cyc := m.findLoop(); cyc != nil {
		return notimpl.New("LT-235", fmt.Sprintf("circular reference through tables %v", cyc))
	}
	return nil
}

// findLoop returns the names of tables on a loop in the table graph, or
// nil. Tables sharing one field with three or more tables form a hub, not a
// loop, so the graph used is the bipartite table–key-field graph.
func (m *Model) findLoop() []string {
	// Nodes: tables 0..T-1, shared fields T..T+F-1.
	nT := len(m.Tables)
	adj := map[int][]int{}
	for _, f := range m.Fields {
		if len(f.Tables) < 2 {
			continue
		}
		fn := nT + f.Index
		for _, t := range f.Tables {
			adj[fn] = append(adj[fn], t)
			adj[t] = append(adj[t], fn)
		}
	}
	seen := map[int]bool{}
	parent := map[int]int{}
	var loop []string
	var dfs func(n, from int) bool
	dfs = func(n, from int) bool {
		seen[n] = true
		for _, x := range adj[n] {
			if x == from {
				continue
			}
			if seen[x] {
				for c := n; ; c = parent[c] {
					if c < nT {
						loop = append(loop, m.Tables[c].Name)
					}
					if c == x {
						break
					}
				}
				return true
			}
			parent[x] = n
			if dfs(x, n) {
				return true
			}
		}
		return false
	}
	for t := 0; t < nT; t++ {
		if !seen[t] && dfs(t, -1) {
			sort.Strings(loop)
			return loop
		}
	}
	return nil
}

// Bytes estimates the in-memory size of packed columns plus symbol text.
func (m *Model) Bytes() int {
	n := 0
	for _, t := range m.Tables {
		for _, c := range t.Columns {
			n += c.Ptrs.Bytes()
		}
	}
	for _, f := range m.Fields {
		for _, s := range f.Symbols {
			n += len(s.Text) + 24
		}
	}
	return n
}

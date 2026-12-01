package gen

import "testing"

func TestDeterministic(t *testing.T) {
	for _, k := range Kinds {
		a, err := Build(Options{Kind: k, Rows: 500, Seed: 42})
		if err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		b, _ := Build(Options{Kind: k, Rows: 500, Seed: 42})
		if len(a.Tables) != len(b.Tables) {
			t.Fatalf("%s: table counts differ", k)
		}
		for ti, ta := range a.Tables {
			tb := b.Tables[ti]
			for ci := range ta.Columns {
				for r := 0; r < ta.Rows; r++ {
					if ta.Columns[ci].Ptrs.Get(r) != tb.Columns[ci].Ptrs.Get(r) {
						t.Fatalf("%s: table %s differs at row %d", k, ta.Name, r)
					}
				}
			}
		}
	}
}

func TestStarShape(t *testing.T) {
	m, err := Build(Options{Kind: "star", Rows: 20000, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Check(); err != nil {
		t.Fatal(err)
	}
	facts, _ := m.Table("Facts")
	if facts.Rows != 20000 || len(m.Tables) != 5 {
		t.Fatalf("facts %d rows, %d tables", facts.Rows, len(m.Tables))
	}
	// Orphans on both sides of CustomerID: dangling keys used by facts,
	// and customers never used by facts.
	cid, _ := m.Field("CustomerID")
	cust, _ := m.Table("Customers")
	if cid.Cardinality() <= cust.Rows {
		t.Errorf("no dangling customer keys: %d symbols, %d customers", cid.Cardinality(), cust.Rows)
	}
	used := map[uint32]bool{}
	ci := facts.ColumnOf(cid.Index)
	for r := 0; r < facts.Rows; r++ {
		used[facts.Columns[ci].Ptrs.Get(r)] = true
	}
	unused := 0
	cc := cust.ColumnOf(cid.Index)
	for r := 0; r < cust.Rows; r++ {
		if !used[cust.Columns[cc].Ptrs.Get(r)] {
			unused++
		}
	}
	if unused == 0 {
		t.Error("no customers without facts")
	}
}

func TestSnowflakeLoopSynkey(t *testing.T) {
	m, _ := Build(Options{Kind: "snowflake", Rows: 1000, Seed: 1})
	if err := m.Check(); err != nil || len(m.Tables) != 8 {
		t.Fatalf("snowflake: %d tables, %v", len(m.Tables), err)
	}
	m, _ = Build(Options{Kind: "loop", Rows: 100, Seed: 1})
	if m.Check() == nil {
		t.Error("loop model passed Check")
	}
	m, _ = Build(Options{Kind: "synkey", Rows: 100, Seed: 1})
	if m.Check() == nil {
		t.Error("synkey model passed Check")
	}
}

func TestBadOptions(t *testing.T) {
	if _, err := Build(Options{Kind: "star"}); err == nil {
		t.Error("zero rows accepted")
	}
	if _, err := Build(Options{Kind: "cube", Rows: 1}); err == nil {
		t.Error("unknown kind accepted")
	}
}

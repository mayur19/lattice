package script

import (
	"strings"
	"testing"
	"testing/fstest"

	"lattice/internal/notimpl"
)

const sample = `
// Customers come from a file.
Customers:
LOAD CustomerID, Name AS Customer, Country
FROM 'data/customers.csv' (csv, header);

/* Orders are typed in. */
[Order Lines]:
LOAD * INLINE [
OrderID, CustomerID, Amount
1, C1, 10
2, C1, 25.5
3, C2, 7
4, C3, 99
] WHERE Amount >= 10 AND NOT (CustomerID = 'C3');

REM this statement is a comment;
Semi: LOAD a, b FROM 'semi.txt' (txt, noheader, delimiter is ';');
`

func files() fstest.MapFS {
	return fstest.MapFS{
		"data/customers.csv": {Data: []byte("CustomerID,Name,Country\nC1,Ann,NL\nC2,\"Bob, Jr\",DE\n")},
		"semi.txt":           {Data: []byte("x;1\ny;2\n")},
	}
}

func TestParseSample(t *testing.T) {
	s, err := Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Loads) != 3 {
		t.Fatalf("got %d loads", len(s.Loads))
	}
	c := s.Loads[0]
	if c.Label != "Customers" || c.File != "data/customers.csv" || len(c.Fields) != 3 || c.Fields[1].As != "Customer" {
		t.Errorf("customers load: %+v", c)
	}
	o := s.Loads[1]
	if o.Label != "Order Lines" || !o.Star || !strings.Contains(o.Inline, "25.5") || o.Where == nil {
		t.Errorf("orders load: %+v", o)
	}
}

func TestRunSample(t *testing.T) {
	m, err := Run(strings.Replace(sample, "Semi: LOAD a, b", "Semi: LOAD @1 AS Code, @2 AS Num", 1), files())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Tables) != 3 {
		t.Fatalf("got %d tables", len(m.Tables))
	}
	ol, _ := m.Table("Order Lines")
	if ol.Rows != 2 {
		t.Errorf("WHERE kept %d rows, want 2 (orders 1 and 2)", ol.Rows)
	}
	cust, _ := m.Field("Customer")
	if cust.Symbols[1].Text != "Bob, Jr" {
		t.Errorf("quoted CSV value: %q", cust.Symbols[1].Text)
	}
	id, _ := m.Field("CustomerID")
	if len(id.Tables) != 2 {
		t.Errorf("CustomerID should associate two tables, got %v", id.Tables)
	}
	num, _ := m.Field("Num")
	if !num.Symbols[0].IsNum {
		t.Error("numbers in files must load as numbers")
	}
}

func TestErrorsHavePositions(t *testing.T) {
	_, err := Parse("T: LOAD a FROM;")
	if err == nil || !strings.Contains(err.Error(), "1:") {
		t.Fatalf("got %v", err)
	}
	_, err = Parse("T: LOAD a FROM 'x' WHERE a ~ 1;")
	if err == nil {
		t.Fatal("bad character accepted")
	}
	_, err = Parse("T: LOAD * INLINE [a\n1")
	if err == nil || !strings.Contains(err.Error(), "INLINE") {
		t.Fatalf("unterminated inline: %v", err)
	}
	_, err = Run("T: LOAD missing FROM 'semi.txt' (noheader, delimiter is ';');", files())
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("unknown source field: %v", err)
	}
}

func TestPendingFeaturesNameTheirTask(t *testing.T) {
	cases := map[string]string{
		"LET v = 1;":                           "LT-221",
		"T: LOAD a RESIDENT X;":                "LT-209",
		"LEFT JOIN (T) LOAD a FROM 'x';":       "LT-210",
		"T: LOAD Upper(a) AS b FROM 'x';":      "LT-205",
		"T: LOAD DISTINCT a FROM 'x';":         "LT-206",
		"Map: MAPPING LOAD a, b FROM 'x';":     "LT-212",
		"T: LOAD a FROM 'x' (snapshot);":       "LT-242",
		"STORE T INTO 'x.lsnap';":              "LT-241",
		"T: LOAD a FROM 'x' WHERE Len(a) > 1;": "LT-205",
	}
	for src, task := range cases {
		_, err := Parse(src)
		if !notimpl.Is(err) || notimpl.TaskOf(err) != task {
			t.Errorf("%q: got %v, want task %s", src, err, task)
		}
	}
}

// Package gen builds seeded synthetic associative models (SPEC §11). Every
// model is fully determined by its kind, row count and seed. No real-world
// data is used: names are synthetic codes.
package gen

import (
	"fmt"
	"math"
	"math/rand"
	"sort"

	"lattice/internal/model"
	"lattice/internal/value"
)

// Kinds lists the generator's model shapes.
var Kinds = []string{"single", "star", "snowflake", "loop", "synkey"}

// Options control generation.
type Options struct {
	Kind string
	Rows int   // fact rows
	Seed int64 // same seed, same model
}

// Build generates a model.
func Build(o Options) (*model.Model, error) {
	if o.Rows <= 0 {
		return nil, fmt.Errorf("gen: rows must be positive")
	}
	g := &builder{m: model.New(), r: rand.New(rand.NewSource(o.Seed)), rows: o.Rows}
	switch o.Kind {
	case "single":
		g.single()
	case "star":
		g.star(false)
	case "snowflake":
		g.star(true)
	case "loop":
		g.loop()
	case "synkey":
		g.synkey()
	default:
		return nil, fmt.Errorf("gen: unknown kind %q (want one of %v)", o.Kind, Kinds)
	}
	return g.m, g.err
}

type builder struct {
	m    *model.Model
	r    *rand.Rand
	rows int
	err  error
}

// col is one generated column: a domain of values and a picker choosing a
// domain index for each row.
type col struct {
	name string
	dom  []value.Value
	pick func(row int) int
}

// size scales a dimension's cardinality with the fact row count.
func (g *builder) size(div, min, max int) int {
	n := g.rows / div
	if n < min {
		n = min
	}
	if n > max {
		n = max
	}
	return n
}

// skewed returns a power-law picker over 0..n-1: index i is chosen with
// weight 1/(i+4)^1.2, so low indices are popular and the tail is long.
func (g *builder) skewed(n int) func(int) int {
	if n <= 1 {
		return func(int) int { return 0 }
	}
	cdf := make([]float64, n)
	total := 0.0
	for i := range cdf {
		total += math.Pow(float64(i+4), -1.2)
		cdf[i] = total
	}
	return func(int) int {
		i := sort.SearchFloat64s(cdf, g.r.Float64()*total)
		if i >= n {
			i = n - 1
		}
		return i
	}
}

func (g *builder) uniform(n int) func(int) int { return func(int) int { return g.r.Intn(n) } }

func identity(r int) int { return r }

func modulo(n int) func(int) int { return func(r int) int { return r % n } }

func codes(prefix string, n int) []value.Value {
	out := make([]value.Value, n)
	for i := range out {
		out[i] = value.Text(fmt.Sprintf("%s%05d", prefix, i))
	}
	return out
}

func numbers(from, n int, scale float64) []value.Value {
	out := make([]value.Value, n)
	for i := range out {
		out[i] = value.Number(float64(from+i) * scale)
	}
	return out
}

func texts(s ...string) []value.Value {
	out := make([]value.Value, len(s))
	for i, t := range s {
		out[i] = value.Text(t)
	}
	return out
}

// table builds a table. Rows are added as symbol ids, so no value is
// formatted per cell.
func (g *builder) table(name string, rows int, cols ...col) {
	if g.err != nil {
		return
	}
	names := make([]string, len(cols))
	for i, c := range cols {
		names[i] = c.name
	}
	b, err := g.m.NewTable(name, names)
	if err != nil {
		g.err = err
		return
	}
	// Domain values are interned on first use, so symbol tables hold only
	// values that occur in some row (SPEC §3.2.1).
	domIDs := make([][]int64, len(cols))
	for i, c := range cols {
		domIDs[i] = make([]int64, len(c.dom))
		for j := range domIDs[i] {
			domIDs[i][j] = -1
		}
	}
	ids := make([]uint32, len(cols))
	for r := 0; r < rows; r++ {
		for i, c := range cols {
			j := c.pick(r)
			if domIDs[i][j] < 0 {
				domIDs[i][j] = int64(b.FieldOf(i).Intern(c.dom[j]))
			}
			ids[i] = uint32(domIDs[i][j])
		}
		b.AddIDs(ids)
	}
	b.Finish()
}

func (g *builder) single() {
	products := g.size(2000, 20, 500)
	g.table("Sales", g.rows,
		col{"Region", codes("R", 8), g.uniform(8)},
		col{"Product", codes("P", products), g.skewed(products)},
		col{"Month", numbers(1, 36, 1), g.uniform(36)},
		col{"Channel", texts("Web", "Store", "Phone"), g.uniform(3)},
		col{"Quantity", numbers(1, 20, 1), g.skewed(20)},
	)
}

// star builds Facts with Dates, Products, Stores and Customers. With
// snowflake set, Products and Stores are normalised into further tables.
// The last 3% of products and customers never appear in Facts, and about
// 1% of fact rows point at customer keys missing from Customers, so
// orphans exist on both sides of an association (SPEC §11.2).
func (g *builder) star(snowflake bool) {
	days := g.size(5000, 60, 1460)
	products := g.size(1000, 30, 20000)
	stores := g.size(20000, 6, 400)
	customers := g.size(40, 50, 250000)
	usedProducts := products * 97 / 100
	usedCustomers := customers * 97 / 100
	dangling := customers/10 + 1

	// CustomerID domain: real keys first, then dangling keys.
	custDom := append(codes("C", customers), codes("Z", dangling)...)
	pz, cz, dz := g.skewed(usedProducts), g.skewed(usedCustomers), g.uniform(dangling)
	g.table("Facts", g.rows,
		col{"DateKey", numbers(0, days, 1), g.uniform(days)},
		col{"ProductID", codes("P", products), pz},
		col{"StoreID", codes("S", stores), g.uniform(stores)},
		col{"CustomerID", custDom, func(r int) int {
			if g.r.Intn(100) == 0 {
				return customers + dz(r)
			}
			return cz(r)
		}},
		col{"Quantity", numbers(1, 12, 1), g.skewed(12)},
		col{"Amount", numbers(0, 4000, 0.25), g.uniform(4000)},
	)
	years := (days + 364) / 365
	g.table("Dates", days,
		col{"DateKey", numbers(0, days, 1), identity},
		col{"Year", numbers(2020, years, 1), func(r int) int { return r / 365 }},
		col{"Month", numbers(1, 12, 1), func(r int) int { return minInt((r%365)/31, 11) }},
		col{"Weekday", texts("Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"), modulo(7)},
	)
	subcats := maxInt(products/40, 4)
	cats := maxInt(subcats/6, 2)
	brands := maxInt(products/15, 3)
	if snowflake {
		g.table("Products", products,
			col{"ProductID", codes("P", products), identity},
			col{"Product", codes("Item", products), identity},
			col{"SubcategoryID", codes("SC", subcats), modulo(subcats)},
		)
		g.table("Subcategories", subcats,
			col{"SubcategoryID", codes("SC", subcats), identity},
			col{"Subcategory", codes("Sub", subcats), identity},
			col{"CategoryID", codes("CA", cats), modulo(cats)},
		)
		g.table("Categories", cats,
			col{"CategoryID", codes("CA", cats), identity},
			col{"Category", codes("Cat", cats), identity},
		)
	} else {
		g.table("Products", products,
			col{"ProductID", codes("P", products), identity},
			col{"Product", codes("Item", products), identity},
			col{"Category", codes("Cat", cats), modulo(cats)},
			col{"Brand", codes("B", brands), g.uniform(brands)},
		)
	}
	regions := maxInt(stores/8, 2)
	if snowflake {
		cities := maxInt(stores/2, 3)
		g.table("Stores", stores,
			col{"StoreID", codes("S", stores), identity},
			col{"Store", codes("Shop", stores), identity},
			col{"CityID", codes("CI", cities), modulo(cities)},
		)
		g.table("Cities", cities,
			col{"CityID", codes("CI", cities), identity},
			col{"City", codes("Town", cities), identity},
			col{"Region", codes("R", regions), modulo(regions)},
		)
	} else {
		g.table("Stores", stores,
			col{"StoreID", codes("S", stores), identity},
			col{"Store", codes("Shop", stores), identity},
			col{"Region", codes("R", regions), modulo(regions)},
		)
	}
	g.table("Customers", customers,
		col{"CustomerID", codes("C", customers), identity},
		col{"Customer", codes("Cust", customers), identity},
		col{"Segment", texts("Retail", "Trade", "Online", "Staff"), g.skewed(4)},
	)
}

// loop builds a model whose association graph has a cycle: Facts–Products
// (ProductID), Facts–Stores (StoreID), Products–Targets (Brand) and
// Stores–Targets (Region). Checking it must report a circular reference.
func (g *builder) loop() {
	products, stores, brands, regions := 40, 12, 6, 4
	g.table("Facts", g.rows,
		col{"ProductID", codes("P", products), g.uniform(products)},
		col{"StoreID", codes("S", stores), g.uniform(stores)},
		col{"Amount", numbers(0, 500, 1), g.uniform(500)},
	)
	g.table("Products", products,
		col{"ProductID", codes("P", products), identity},
		col{"Brand", codes("B", brands), modulo(brands)},
	)
	g.table("Stores", stores,
		col{"StoreID", codes("S", stores), identity},
		col{"Region", codes("R", regions), modulo(regions)},
	)
	g.table("Targets", brands*regions,
		col{"Brand", codes("B", brands), modulo(brands)},
		col{"Region", codes("R", regions), func(r int) int { return r / brands }},
		col{"Target", numbers(1, 9, 100), modulo(9)},
	)
}

// synkey builds two tables sharing two fields (StoreID and DateKey), which
// requires a synthetic key.
func (g *builder) synkey() {
	stores, days := 10, 30
	g.table("Facts", g.rows,
		col{"StoreID", codes("S", stores), g.uniform(stores)},
		col{"DateKey", numbers(0, days, 1), g.uniform(days)},
		col{"Amount", numbers(0, 900, 1), g.uniform(900)},
	)
	g.table("Targets", stores*days/2,
		col{"StoreID", codes("S", stores), modulo(stores)},
		col{"DateKey", numbers(0, days, 1), func(r int) int { return r / stores * 2 }},
		col{"Target", numbers(1000, stores*days/2, 1), identity},
	)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

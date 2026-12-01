package conformance

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"

	"lattice/internal/engine"
	"lattice/internal/gen"
	"lattice/internal/model"
	"lattice/internal/notimpl"
	"lattice/internal/reference"
	"lattice/internal/selection"
)

// Result is the outcome of one case.
type Result struct {
	Suite  string `json:"suite"`
	Case   string `json:"case"`
	Pass   bool   `json:"pass"`
	Task   string `json:"task,omitempty"`   // blocking task when not implemented
	Detail string `json:"detail,omitempty"` // first difference or error
}

// Report summarises a run.
type Report struct {
	Results []Result `json:"results"`
}

// Counts returns passed and total per suite, in suite order.
func (r Report) Counts() (suites []string, pass, total map[string]int) {
	pass, total = map[string]int{}, map[string]int{}
	for _, res := range r.Results {
		if _, ok := total[res.Suite]; !ok {
			suites = append(suites, res.Suite)
		}
		total[res.Suite]++
		if res.Pass {
			pass[res.Suite]++
		}
	}
	return suites, pass, total
}

// Blockers returns how many failing cases each task blocks, largest first.
func (r Report) Blockers() []string {
	n := map[string]int{}
	for _, res := range r.Results {
		if !res.Pass && res.Task != "" {
			n[res.Task]++
		}
	}
	keys := make([]string, 0, len(n))
	for k := range n {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if n[keys[i]] != n[keys[j]] {
			return n[keys[i]] > n[keys[j]]
		}
		return keys[i] < keys[j]
	})
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = fmt.Sprintf("%s (%d)", k, n[k])
	}
	return out
}

func failure(suite, name string, err error) Result {
	return Result{Suite: suite, Case: name, Task: notimpl.TaskOf(err), Detail: err.Error()}
}

// RunFixtures checks a states function against every fixture step. Each
// step is one case.
func RunFixtures(fixtures []*Fixture, suite string, mk func(*model.Model) (selection.StatesFunc, error)) []Result {
	var out []Result
	for _, fx := range fixtures {
		m, err := fx.Model()
		if err != nil {
			out = append(out, failure(suite, fx.Name, err))
			continue
		}
		states, err := mk(m)
		if err != nil {
			for i := range fx.Steps {
				out = append(out, failure(suite, fmt.Sprintf("%s#%d", fx.Name, i+1), err))
			}
			continue
		}
		set := selection.Empty()
		broken := error(nil)
		for i, st := range fx.Steps {
			name := fmt.Sprintf("%s#%d", fx.Name, i+1)
			if broken != nil {
				out = append(out, failure(suite, name, broken))
				continue
			}
			for _, op := range st.Ops {
				set, err = selection.Apply(m, set, op, states)
				if err != nil {
					broken = fmt.Errorf("step %d op %s: %w", i+1, op.Kind, err)
					break
				}
			}
			if broken != nil {
				out = append(out, failure(suite, name, broken))
				continue
			}
			want, err := Expected(m, st)
			if err != nil {
				out = append(out, failure(suite, name, fmt.Errorf("bad fixture: %w", err)))
				continue
			}
			got, err := states(set)
			if err != nil {
				out = append(out, failure(suite, name, err))
				continue
			}
			if d := Diff(m, want, got); d != "" {
				out = append(out, Result{Suite: suite, Case: name, Detail: d})
				continue
			}
			out = append(out, Result{Suite: suite, Case: name, Pass: true})
		}
	}
	return out
}

// RandomPlan describes the randomised differential suite.
type RandomPlan struct {
	Kinds     []string
	Rows      int
	Seeds     int // models per kind
	Sequences int // sequences per model
	Steps     int // operations per sequence
}

// DefaultPlan is the plan used by `make conformance`.
var DefaultPlan = RandomPlan{
	Kinds:     []string{"single", "star", "snowflake"},
	Rows:      300,
	Seeds:     4,
	Sequences: 5,
	Steps:     8,
}

// RunRandom compares the fast engine with the reference on random
// selection sequences. Each sequence is one case and passes only if every
// step matches.
func RunRandom(p RandomPlan) []Result {
	var out []Result
	for _, kind := range p.Kinds {
		for seed := 1; seed <= p.Seeds; seed++ {
			m, err := gen.Build(gen.Options{Kind: kind, Rows: p.Rows, Seed: int64(seed)})
			if err != nil {
				out = append(out, failure("random", fmt.Sprintf("%s/seed%d", kind, seed), err))
				continue
			}
			ref, err := reference.New(m)
			if err != nil {
				out = append(out, failure("random", fmt.Sprintf("%s/seed%d", kind, seed), err))
				continue
			}
			fast := engine.New(m)
			for q := 1; q <= p.Sequences; q++ {
				name := fmt.Sprintf("%s/seed%d/seq%d", kind, seed, q)
				rng := rand.New(rand.NewSource(int64(seed*1000 + q)))
				out = append(out, runSequence(name, m, ref, fast, rng, p.Steps))
			}
		}
	}
	return out
}

func runSequence(name string, m *model.Model, ref *reference.Ref, fast *engine.Engine, rng *rand.Rand, steps int) Result {
	set := selection.Empty()
	var trail []string
	for i := 0; i < steps; i++ {
		op := RandomOp(m, rng)
		trail = append(trail, describe(op))
		next, err := selection.Apply(m, set, op, ref.Func())
		if err != nil {
			return failure("random", name, fmt.Errorf("generating step %d: %w", i+1, err))
		}
		set = next
		want, _ := ref.States(set)
		got, err := fast.States(set)
		if err != nil {
			return failure("random", name, err)
		}
		if d := Diff(m, want, got); d != "" {
			return Result{Suite: "random", Case: name, Detail: fmt.Sprintf("after %s: %s", strings.Join(trail, " | "), d)}
		}
	}
	return Result{Suite: "random", Case: name, Pass: true}
}

// RandomOp draws one operation. Select and toggle pick one to three values,
// favouring low-cardinality fields so that selections stay meaningful.
func RandomOp(m *model.Model, rng *rand.Rand) selection.Op {
	f := m.Fields[rng.Intn(len(m.Fields))]
	if f.Cardinality() > 200 && rng.Intn(3) > 0 {
		f = m.Fields[rng.Intn(len(m.Fields))]
	}
	pick := func() []string {
		n := 1 + rng.Intn(3)
		var vals []string
		for i := 0; i < n; i++ {
			vals = append(vals, f.Symbols[rng.Intn(f.Cardinality())].Text)
		}
		return vals
	}
	switch r := rng.Intn(100); {
	case r < 45:
		return selection.Op{Kind: "select", Field: f.Name, Value: dedupe(pick())}
	case r < 65:
		return selection.Op{Kind: "toggle", Field: f.Name, Value: pick()[:1]}
	case r < 75:
		return selection.Op{Kind: "clear", Field: f.Name}
	case r < 80:
		return selection.Op{Kind: "clear-all"}
	case r < 90:
		return selection.Op{Kind: "select-excluded", Field: f.Name}
	default:
		return selection.Op{Kind: "select-possible", Field: f.Name}
	}
}

func dedupe(v []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range v {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func describe(op selection.Op) string {
	s := op.Kind
	if op.Field != "" {
		s += " " + op.Field
	}
	if len(op.Value) > 0 {
		s += "=" + strings.Join(op.Value, ",")
	}
	return s
}

// RunModelChecks covers loading rules that the fast engine depends on:
// loops must be reported, and two tables sharing several fields must be
// linked through a synthetic key table (SPEC §4.3, §4.4).
func RunModelChecks() []Result {
	var out []Result

	m, err := gen.Build(gen.Options{Kind: "loop", Rows: 200, Seed: 1})
	if err == nil {
		err = m.Check()
	}
	switch {
	case err == nil:
		out = append(out, Result{Suite: "model", Case: "loop/detected", Detail: "loop not reported"})
	case notimpl.Is(err):
		out = append(out, failure("model", "loop/detected", err))
	case strings.Contains(err.Error(), "Facts") && strings.Contains(err.Error(), "Targets"):
		out = append(out, Result{Suite: "model", Case: "loop/detected", Pass: true})
	default:
		out = append(out, Result{Suite: "model", Case: "loop/detected", Detail: err.Error()})
	}

	m, err = gen.Build(gen.Options{Kind: "synkey", Rows: 200, Seed: 1})
	if err == nil {
		err = m.Check()
	}
	if err != nil {
		out = append(out, failure("model", "synkey/structure", err))
		out = append(out, failure("model", "synkey/propagation", err))
		return out
	}
	syn, ok := m.Table("$Syn1")
	if !ok || len(syn.Columns) != 3 {
		out = append(out, Result{Suite: "model", Case: "synkey/structure", Detail: "no $Syn1 table with $Syn1, StoreID and DateKey"})
	} else {
		out = append(out, Result{Suite: "model", Case: "synkey/structure", Pass: true})
	}
	ref, err := reference.New(m)
	if err != nil {
		out = append(out, failure("model", "synkey/propagation", err))
		return out
	}
	out = append(out, runSequence("synkey/propagation", m, ref, engine.New(m), rand.New(rand.NewSource(7)), 10))
	out[len(out)-1].Suite = "model"
	return out
}

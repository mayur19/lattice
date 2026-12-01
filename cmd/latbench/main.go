// Command latbench measures the fast engine against tests/perf/budgets.json
// (SPEC §13). It exits 0 even when budgets fail unless -strict is given.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"sort"
	"time"

	"lattice/internal/engine"
	"lattice/internal/gen"
	"lattice/internal/model"
	"lattice/internal/notimpl"
	"lattice/internal/selection"
)

type budgetFile struct {
	Rows    int `json:"rows"`
	Cores   int `json:"cores"`
	Runs    int `json:"runs"`
	Budgets []struct {
		ID    string         `json:"id"`
		Model string         `json:"model"`
		Ops   []selection.Op `json:"ops"`
		P95   float64        `json:"p95_ms"`
	} `json:"budgets"`
	Memory []struct {
		ID     string  `json:"id"`
		Model  string  `json:"model"`
		Metric string  `json:"metric"`
		Max    float64 `json:"max"`
	} `json:"memory"`
}

func main() {
	path := flag.String("budgets", "tests/perf/budgets.json", "budget file")
	rows := flag.Int("rows", 0, "fact rows (default: the budget file's)")
	runs := flag.Int("runs", 0, "runs per budget (default: the budget file's)")
	strict := flag.Bool("strict", false, "exit 1 if any budget fails")
	flag.Parse()

	b, err := os.ReadFile(*path)
	if err != nil {
		log.Fatal(err)
	}
	var bf budgetFile
	if err := json.Unmarshal(b, &bf); err != nil {
		log.Fatal(err)
	}
	if *rows > 0 {
		bf.Rows = *rows
	}
	if *runs > 0 {
		bf.Runs = *runs
	}
	fmt.Printf("rows %d, runs %d, GOMAXPROCS %d (budgets assume %d cores)\n", bf.Rows, bf.Runs, runtime.GOMAXPROCS(0), bf.Cores)

	models := map[string]*model.Model{}
	heap := map[string]uint64{}
	get := func(kind string) *model.Model {
		if m, ok := models[kind]; ok {
			return m
		}
		runtime.GC()
		var before runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		m, err := gen.Build(gen.Options{Kind: kind, Rows: bf.Rows, Seed: 1})
		if err != nil {
			log.Fatal(err)
		}
		runtime.GC()
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		heap[kind] = after.HeapAlloc - before.HeapAlloc
		fmt.Printf("generated %s in %.1fs\n", kind, time.Since(start).Seconds())
		models[kind] = m
		return m
	}

	failed := 0
	fmt.Printf("\n%-4s %-10s %10s %10s  %s\n", "id", "model", "p95 ms", "budget", "result")
	for _, bud := range bf.Budgets {
		m := get(bud.Model)
		e := engine.New(m)
		p95, err := measure(m, e, bud.Ops, bf.Runs)
		switch {
		case err != nil && notimpl.Is(err):
			fmt.Printf("%-4s %-10s %10s %10.0f  FAIL (%s)\n", bud.ID, bud.Model, "-", bud.P95, notimpl.TaskOf(err))
			failed++
		case err != nil:
			fmt.Printf("%-4s %-10s %10s %10.0f  ERROR %v\n", bud.ID, bud.Model, "-", bud.P95, err)
			failed++
		case p95 > bud.P95:
			fmt.Printf("%-4s %-10s %10.1f %10.0f  FAIL\n", bud.ID, bud.Model, p95, bud.P95)
			failed++
		default:
			fmt.Printf("%-4s %-10s %10.1f %10.0f  pass\n", bud.ID, bud.Model, p95, bud.P95)
		}
	}

	fmt.Println()
	for _, mb := range bf.Memory {
		m := get(mb.Model)
		facts := m.Tables[0].Rows
		var v float64
		switch mb.Metric {
		case "packed_bytes_per_fact_row":
			v = float64(m.Bytes()) / float64(facts)
		case "heap_bytes_per_fact_row":
			v = float64(heap[mb.Model]) / float64(facts)
		default:
			log.Fatalf("unknown metric %s", mb.Metric)
		}
		res := "pass"
		if v > mb.Max {
			res = "FAIL"
			failed++
		}
		fmt.Printf("%-4s %-28s %8.2f  max %6.2f  %s\n", mb.ID, mb.Metric, v, mb.Max, res)
	}
	fmt.Printf("\n%d of %d budgets met\n", len(bf.Budgets)+len(bf.Memory)-failed, len(bf.Budgets)+len(bf.Memory))
	if *strict && failed > 0 {
		os.Exit(1)
	}
}

// measure applies all ops but the last, then times applying the last op
// and computing every state, runs times. It returns the 95th percentile.
func measure(m *model.Model, e *engine.Engine, ops []selection.Op, runs int) (float64, error) {
	set := selection.Empty()
	var err error
	for _, op := range ops[:len(ops)-1] {
		if set, err = selection.Apply(m, set, op, e.Func()); err != nil {
			return 0, err
		}
	}
	if _, err := e.States(set); err != nil {
		return 0, err
	}
	last := ops[len(ops)-1]
	times := make([]float64, 0, runs)
	for i := 0; i < runs; i++ {
		start := time.Now()
		next, err := selection.Apply(m, set, last, e.Func())
		if err != nil {
			return 0, err
		}
		if _, err := e.States(next); err != nil {
			return 0, err
		}
		times = append(times, float64(time.Since(start).Microseconds())/1000)
	}
	sort.Float64s(times)
	idx := (len(times)*95+99)/100 - 1
	if idx < 0 {
		idx = 0
	}
	return times[idx], nil
}

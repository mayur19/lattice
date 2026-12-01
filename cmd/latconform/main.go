// Command latconform runs the conformance suites (SPEC §12) and prints a
// pass/total summary. Failures are expected while the engine is incomplete,
// so it exits 0 unless -strict is given.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"lattice/internal/conformance"
	"lattice/internal/engine"
	"lattice/internal/model"
	"lattice/internal/selection"
)

func main() {
	dir := flag.String("fixtures", "tests/fixtures", "fixture directory")
	verbose := flag.Bool("v", false, "list every failing case")
	asJSON := flag.Bool("json", false, "print the full report as JSON")
	strict := flag.Bool("strict", false, "exit 1 if any case fails")
	flag.Parse()

	fx, err := conformance.LoadFixtures(*dir)
	if err != nil {
		log.Fatal(err)
	}
	var rep conformance.Report
	rep.Results = append(rep.Results, conformance.RunFixtures(fx, "fixtures", func(m *model.Model) (selection.StatesFunc, error) {
		return engine.New(m).Func(), nil
	})...)
	rep.Results = append(rep.Results, conformance.RunRandom(conformance.DefaultPlan)...)
	rep.Results = append(rep.Results, conformance.RunModelChecks()...)

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		return
	}
	suites, pass, total := rep.Counts()
	allPass, allTotal := 0, 0
	for _, s := range suites {
		fmt.Printf("%-10s %4d / %-4d\n", s, pass[s], total[s])
		allPass += pass[s]
		allTotal += total[s]
	}
	fmt.Printf("%-10s %4d / %-4d\n", "total", allPass, allTotal)
	if b := rep.Blockers(); len(b) > 0 {
		fmt.Printf("blocking tasks: %s\n", strings.Join(b, ", "))
	}
	if *verbose {
		for _, r := range rep.Results {
			if !r.Pass {
				fmt.Printf("FAIL %s/%s: %s\n", r.Suite, r.Case, r.Detail)
			}
		}
	}
	if *strict && allPass != allTotal {
		os.Exit(1)
	}
}

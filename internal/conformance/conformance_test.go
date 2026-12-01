package conformance

import (
	"path/filepath"
	"runtime"
	"testing"

	"lattice/internal/model"
	"lattice/internal/reference"
	"lattice/internal/selection"
)

func fixtureDir(t *testing.T) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "tests", "fixtures")
}

func refFunc(m *model.Model) (selection.StatesFunc, error) {
	r, err := reference.New(m)
	if err != nil {
		return nil, err
	}
	return r.Func(), nil
}

// The reference implementation must match every hand-verified step. If
// this fails, either the fixture or the reference is wrong; both are
// defects.
func TestReferenceMatchesFixtures(t *testing.T) {
	fx, err := LoadFixtures(fixtureDir(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(fx) < 6 {
		t.Fatalf("found %d fixtures, want at least 6", len(fx))
	}
	steps := 0
	for _, r := range RunFixtures(fx, "fixtures", refFunc) {
		steps++
		if !r.Pass {
			t.Errorf("%s: %s", r.Case, r.Detail)
		}
	}
	if steps < 25 {
		t.Errorf("only %d fixture steps", steps)
	}
}

// The differential harness itself must run end to end; whether the fast
// engine passes is reported by cmd/latconform, not enforced here.
func TestRandomHarnessRuns(t *testing.T) {
	res := RunRandom(RandomPlan{Kinds: []string{"single", "star"}, Rows: 120, Seeds: 1, Sequences: 2, Steps: 5})
	if len(res) != 4 {
		t.Fatalf("got %d results, want 4", len(res))
	}
	for _, r := range res {
		if r.Case[:6] == "single" && !r.Pass {
			t.Errorf("single-table sequences should pass today: %s", r.Detail)
		}
	}
}

func TestModelChecksRun(t *testing.T) {
	if n := len(RunModelChecks()); n != 3 {
		t.Fatalf("got %d model checks, want 3", n)
	}
}

package engine

import (
	"math/rand"
	"testing"

	"lattice/internal/gen"
	"lattice/internal/notimpl"
	"lattice/internal/reference"
	"lattice/internal/selection"
)

func TestSingleTableMatchesReference(t *testing.T) {
	m, err := gen.Build(gen.Options{Kind: "single", Rows: 400, Seed: 3})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := reference.New(m)
	if err != nil {
		t.Fatal(err)
	}
	e := New(m)
	rng := rand.New(rand.NewSource(9))
	set := selection.Empty()
	for i := 0; i < 40; i++ {
		f := m.Fields[rng.Intn(len(m.Fields))]
		set = set.Toggle(f.Index, uint32(rng.Intn(f.Cardinality())))
		if i%11 == 10 {
			set = selection.Empty()
		}
		want, _ := ref.States(set)
		got, err := e.States(set)
		if err != nil {
			t.Fatal(err)
		}
		for fi := range want {
			for id := range want[fi] {
				if want[fi][id] != got[fi][id] {
					t.Fatalf("step %d field %s value %d: want %s got %s", i, m.Fields[fi].Name, id, want[fi][id], got[fi][id])
				}
			}
		}
	}
}

func TestMultiTableIsPending(t *testing.T) {
	m, _ := gen.Build(gen.Options{Kind: "star", Rows: 200, Seed: 1})
	e := New(m)
	if _, err := e.States(selection.Empty()); err != nil {
		t.Fatalf("no selection must work on any model: %v", err)
	}
	f, _ := m.Field("Segment")
	_, err := e.States(selection.Empty().Select(f.Index, []uint32{0}))
	if notimpl.TaskOf(err) != "LT-401" {
		t.Fatalf("got %v, want LT-401", err)
	}
}

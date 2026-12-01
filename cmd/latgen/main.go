// Command latgen writes a generated model as CSV files plus a load script
// that reads them back.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"lattice/internal/gen"
	"lattice/internal/model"
)

func main() {
	kind := flag.String("kind", "star", "model kind: "+strings.Join(gen.Kinds, ", "))
	rows := flag.Int("rows", 100000, "fact rows")
	seed := flag.Int64("seed", 1, "seed")
	out := flag.String("out", "data/star", "output directory")
	flag.Parse()

	m, err := gen.Build(gen.Options{Kind: *kind, Rows: *rows, Seed: *seed})
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}
	var lsc strings.Builder
	fmt.Fprintf(&lsc, "// Generated model: kind %s, %d fact rows, seed %d.\n", *kind, *rows, *seed)
	for _, t := range m.Tables {
		file := t.Name + ".csv"
		if err := writeCSV(filepath.Join(*out, file), m, t); err != nil {
			log.Fatal(err)
		}
		fmt.Fprintf(&lsc, "\n[%s]:\nLOAD * FROM '%s' (csv, header);\n", t.Name, file)
	}
	if err := os.WriteFile(filepath.Join(*out, "load.lsc"), []byte(lsc.String()), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wrote %d tables and load.lsc to %s\n", len(m.Tables), *out)
}

func writeCSV(path string, m *model.Model, t *model.Table) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	head := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		head[i] = m.Fields[c.Field].Name
	}
	if err := w.Write(head); err != nil {
		f.Close()
		return err
	}
	rec := make([]string, len(t.Columns))
	for r := 0; r < t.Rows; r++ {
		for i, c := range t.Columns {
			rec[i] = m.Fields[c.Field].Symbols[c.Ptrs.Get(r)].Text
		}
		if err := w.Write(rec); err != nil {
			f.Close()
			return err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

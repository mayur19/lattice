// Command lattice loads a model from a load script or the generator and
// serves the web UI.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"lattice/internal/api"
	"lattice/internal/engine"
	"lattice/internal/gen"
	"lattice/internal/model"
	"lattice/internal/reference"
	"lattice/internal/script"
	"lattice/internal/selection"
)

func main() {
	var (
		scriptPath = flag.String("script", "", "load script to run (files are read relative to its directory)")
		kind       = flag.String("gen", "", "generate a model instead: single, star, snowflake")
		rows       = flag.Int("rows", 100000, "fact rows for -gen")
		seed       = flag.Int64("seed", 1, "seed for -gen")
		addr       = flag.String("addr", "127.0.0.1:8080", "listen address")
		web        = flag.String("web", "web", "directory with the built web UI (index.html, dist/)")
		useRef     = flag.Bool("reference", false, "answer with the slow reference implementation (small models only)")
	)
	flag.Parse()
	logger := log.New(os.Stderr, "lattice: ", log.LstdFlags)

	m, err := load(*scriptPath, *kind, *rows, *seed)
	if err != nil {
		logger.Fatal(err)
	}
	var states selection.StatesFunc = engine.New(m).Func()
	if *useRef {
		r, err := reference.New(m)
		if err != nil {
			logger.Fatal(err)
		}
		states = r.Func()
	}
	for _, t := range m.Tables {
		logger.Printf("table %s: %d rows, %d fields", t.Name, t.Rows, len(t.Columns))
	}
	srv := &http.Server{
		Addr:              *addr,
		Handler:           api.New(m, states, *web, logger).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	logger.Printf("serving on http://%s", *addr)
	logger.Fatal(srv.ListenAndServe())
}

func load(scriptPath, kind string, rows int, seed int64) (*model.Model, error) {
	switch {
	case scriptPath != "" && kind != "":
		return nil, fmt.Errorf("use either -script or -gen, not both")
	case scriptPath != "":
		src, err := os.ReadFile(scriptPath)
		if err != nil {
			return nil, err
		}
		return script.Run(string(src), os.DirFS(filepath.Dir(scriptPath)))
	case kind != "":
		return gen.Build(gen.Options{Kind: kind, Rows: rows, Seed: seed})
	}
	return nil, fmt.Errorf("nothing to load: pass -script FILE or -gen KIND")
}

# Lattice build targets. The engine needs only the Go standard library;
# the web UI needs Node and TypeScript (`make web` installs it once).
#
# CGO is disabled because nothing needs it, and some macOS toolchains
# produce test binaries that fail to start with it enabled.

GO      ?= go
BIN     ?= bin
ROWS    ?= 100000
KIND    ?= star
export CGO_ENABLED = 0

.PHONY: all build test vet fmt fmt-check check conformance conformance-v conformance-json \
        bench bench-small gen web serve serve-ref clean

all: check

build:
	$(GO) build -o $(BIN)/lattice ./cmd/lattice
	$(GO) build -o $(BIN)/latgen ./cmd/latgen
	$(GO) build -o $(BIN)/latconform ./cmd/latconform
	$(GO) build -o $(BIN)/latbench ./cmd/latbench

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w cmd internal

fmt-check:
	@out=$$(gofmt -l cmd internal); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

check: fmt-check vet test

# Conformance suites: hand-verified fixtures, randomised comparison with
# the reference implementation, and model loading checks. Failures are
# expected until the engine is complete; the command exits 0.
conformance:
	$(GO) run ./cmd/latconform

conformance-v:
	$(GO) run ./cmd/latconform -v

conformance-json:
	$(GO) run ./cmd/latconform -json

# Performance budgets on 10 million generated fact rows (tests/perf/budgets.json).
bench:
	$(GO) run ./cmd/latbench

bench-small:
	$(GO) run ./cmd/latbench -rows 1000000 -runs 3

gen:
	$(GO) run ./cmd/latgen -kind $(KIND) -rows $(ROWS) -out data/$(KIND)

web:
	cd web && npm install && npm run build

serve: web
	$(GO) run ./cmd/lattice -gen single -rows $(ROWS)

serve-ref: web
	$(GO) run ./cmd/lattice -gen star -rows 2000 -reference

clean:
	rm -rf $(BIN) data web/dist

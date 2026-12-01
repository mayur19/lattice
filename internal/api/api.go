// Package api serves selection state over HTTP for the web UI (SPEC §10).
package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sort"
	"sync"

	"lattice/internal/model"
	"lattice/internal/notimpl"
	"lattice/internal/selection"
	"lattice/internal/value"
)

// maxValues caps how many values of one field a response lists. Paging
// and search are task LT-701.
const maxValues = 500

// Server holds one model and one shared selection.
type Server struct {
	m      *model.Model
	states selection.StatesFunc
	web    string
	logger *log.Logger

	mu  sync.Mutex
	set selection.Set
}

// New returns a server. webDir holds the built UI; empty disables it.
func New(m *model.Model, states selection.StatesFunc, webDir string, logger *log.Logger) *Server {
	return &Server{m: m, states: states, web: webDir, logger: logger, set: selection.Empty()}
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/model", s.handleModel)
	mux.HandleFunc("/api/fields", s.handleFields)
	mux.HandleFunc("/api/select", s.handleSelect)
	for path, task := range map[string]string{
		"/api/bookmarks": "LT-611",
		"/api/states":    "LT-621",
		"/api/chart":     "LT-501",
		"/api/search":    "LT-701",
	} {
		task := task
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotImplemented, notimpl.New(task, r.URL.Path).Error())
		})
	}
	if s.web != "" {
		mux.Handle("/", http.FileServer(http.Dir(s.web)))
	}
	return mux
}

type tableInfo struct {
	Name   string   `json:"name"`
	Rows   int      `json:"rows"`
	Fields []string `json:"fields"`
}

func (s *Server) handleModel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}
	out := []tableInfo{}
	for _, t := range s.m.Tables {
		ti := tableInfo{Name: t.Name, Rows: t.Rows}
		for _, c := range t.Columns {
			ti.Fields = append(ti.Fields, s.m.Fields[c.Field].Name)
		}
		out = append(out, ti)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tables": out})
}

type valueState struct {
	Text  string `json:"text"`
	State string `json:"state"`
}

type fieldState struct {
	Name     string       `json:"name"`
	Distinct int          `json:"distinct"`
	Selected bool         `json:"selected"`
	Values   []valueState `json:"values"`
}

// fields renders the current states, values in display order.
func (s *Server) fields() ([]fieldState, error) {
	s.mu.Lock()
	set := s.set
	s.mu.Unlock()
	st, err := s.states(set)
	if err != nil {
		return nil, err
	}
	out := make([]fieldState, 0, len(s.m.Fields))
	for _, f := range s.m.Fields {
		ids := make([]int, f.Cardinality())
		for i := range ids {
			ids[i] = i
		}
		sort.Slice(ids, func(a, b int) bool { return value.Less(f.Symbols[ids[a]], f.Symbols[ids[b]]) })
		if len(ids) > maxValues {
			ids = ids[:maxValues]
		}
		fs := fieldState{Name: f.Name, Distinct: f.Cardinality(), Selected: set.Has(f.Index)}
		for _, id := range ids {
			fs.Values = append(fs.Values, valueState{Text: f.Symbols[id].Text, State: st[f.Index][id].String()})
		}
		out = append(out, fs)
	}
	return out, nil
}

func (s *Server) handleFields(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}
	fs, err := s.fields()
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"fields": fs})
}

// handleSelect applies one operation (SPEC §10.3) and returns the new
// states. On error the selection is left as it was.
func (s *Server) handleSelect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "use POST")
		return
	}
	var op selection.Op
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&op); err != nil {
		writeError(w, http.StatusBadRequest, "bad request body: "+err.Error())
		return
	}
	s.mu.Lock()
	next, err := selection.Apply(s.m, s.set, op, s.states)
	if err == nil {
		_, err = s.states(next)
	}
	if err == nil {
		s.set = next
	}
	s.mu.Unlock()
	if err != nil {
		s.fail(w, err)
		return
	}
	s.handleFields(w, &http.Request{Method: http.MethodGet})
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	var ni *notimpl.Error
	if errors.As(err, &ni) {
		writeError(w, http.StatusNotImplemented, err.Error())
		return
	}
	if s.logger != nil {
		s.logger.Printf("request failed: %v", err)
	}
	writeError(w, http.StatusBadRequest, err.Error())
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

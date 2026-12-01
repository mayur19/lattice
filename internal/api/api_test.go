package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"lattice/internal/engine"
	"lattice/internal/gen"
	"lattice/internal/reference"
)

func TestSelectRoundTrip(t *testing.T) {
	m, _ := gen.Build(gen.Options{Kind: "single", Rows: 200, Seed: 1})
	ts := httptest.NewServer(New(m, engine.New(m).Func(), "", nil).Handler())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/select", "application/json",
		strings.NewReader(`{"op":"select","field":"Channel","values":["Web"]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var body struct {
		Fields []fieldState `json:"fields"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	for _, f := range body.Fields {
		if f.Name != "Channel" {
			continue
		}
		for _, v := range f.Values {
			want := "alternative"
			if v.Text == "Web" {
				want = "selected"
			}
			if v.State != want {
				t.Errorf("Channel=%s is %s, want %s", v.Text, v.State, want)
			}
		}
		return
	}
	t.Fatal("Channel missing")
}

func TestPendingAndErrors(t *testing.T) {
	m, _ := gen.Build(gen.Options{Kind: "star", Rows: 200, Seed: 1})
	ts := httptest.NewServer(New(m, engine.New(m).Func(), "", nil).Handler())
	defer ts.Close()
	resp, _ := http.Post(ts.URL+"/api/select", "application/json", strings.NewReader(`{"op":"select","field":"Segment","values":["Retail"]}`))
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotImplemented {
		t.Errorf("cross-table selection: status %d, want 501", resp.StatusCode)
	}
	resp, _ = http.Post(ts.URL+"/api/select", "application/json", strings.NewReader(`{"op":"select","field":"Nope"}`))
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("unknown field: status %d", resp.StatusCode)
	}
	resp, _ = http.Get(ts.URL + "/api/bookmarks")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotImplemented {
		t.Errorf("bookmarks: status %d", resp.StatusCode)
	}

	r, _ := reference.New(m)
	ts2 := httptest.NewServer(New(m, r.Func(), "", nil).Handler())
	defer ts2.Close()
	resp, _ = http.Post(ts2.URL+"/api/select", "application/json", strings.NewReader(`{"op":"select","field":"Segment","values":["Retail"]}`))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("reference mode: status %d", resp.StatusCode)
	}
}

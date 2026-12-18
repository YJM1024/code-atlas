package raa

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStrictNavigationInputs(t *testing.T) {
	for _, name := range []string{"/dir/x", "../x", "src/../other", "src/x.env/.ssh/y", "src/key/.env.local", "src/x/blocked/a.go", "src/secret/X.go"} {
		if Allowed(name, []string{"src"}, []string{"src/x/blocked"}) {
			t.Fatalf("accepted %s", name)
		}
	}
	if !Allowed("src/alpha/a.go", []string{"src"}, nil) {
		t.Fatal("lost scoped file")
	}
	var r record
	if e := json.Unmarshal([]byte(`[3,6,"call","Execute"]`), &r); e != nil || r.First != 3 || r.Last != 6 || r.Kind != "call" || r.Name != "Execute" {
		t.Fatal(r, e)
	}
}

func TestNavigationReceipts(t *testing.T) {
	py := os.Getenv("ATLAS_SDK_TEST_PYTHON")
	if py == "" {
		t.Skip("install the offline parser dependencies for this test")
	}
	file, err := filepath.Abs("../../scripts/sdk/syntax.py")
	if err != nil {
		t.Fatal(err)
	}
	dir, req := newRepo(t)
	var log bytes.Buffer
	w, err := Open(context.Background(), dir, req, &log, "")
	if err != nil {
		t.Fatal(err)
	}
	// Substitute neutral input blobs only within the in-memory parser fixture.
	w.cache["src/a.go"] = strings.Split("package a\nfunc Apply(n int) int {\n    out := Execute(n)\n    return out\n}\nfunc Execute(n int) int {return n}\n", "\n")
	w.cache["src/b.go"] = []string{"package b", "var endpoint = \"/api/check\"", "var setting = defaultTimeout"}
	nav := w.Navigate(py, file, "")
	if err := nav.Prepare(); err != nil {
		t.Fatal(err)
	}
	for _, q := range []struct{ action, query, expect string }{
		{"find_symbol", "Execute", "a.go:6-6 def Execute"},
		{"find_callers", "Execute", "a.go:3-3 call Apply -> Execute"},
		{"find_implementations", "Apply", "a.go:2-5"},
		{"trace_return", "Apply", "a.go:4-4 exit"},
		{"trace_dataflow", "out", "assign"},
		{"resolve_endpoint", "/api/check", "b.go:2"},
		{"resolve_config", "defaultTimeout", "b.go:3"},
		{"inspect_diff", "", "baseline unavailable"},
		{"find_symbol", "Answer", "no_candidate"},
		{"find_callers", "[", "invalid_pattern"},
	} {
		log.Reset()
		s, e := nav.Call(Input{Action: q.action, Query: q.query})
		if e != nil || !strings.Contains(s, q.expect) {
			t.Fatal(q, s, e)
		}
		var ev Event
		if json.Unmarshal(log.Bytes(), &ev) != nil || w.ValidateRead(ev) {
			t.Fatal("navigation produced evidence")
		}
	}
	log.Reset()
	_, err = nav.Call(Input{Action: "read", File: "src/a.go", Start: 2, End: 5})
	if err != nil {
		t.Fatal(err)
	}
	var ev Event
	if json.Unmarshal(log.Bytes(), &ev) != nil || !w.ValidateRead(ev) {
		t.Fatal("receipt failed")
	}
	ev.End--
	if w.ValidateRead(ev) {
		t.Fatal("tampered range")
	}
}

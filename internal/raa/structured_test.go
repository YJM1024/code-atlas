package raa

import (
	"codeatlas/internal/semantic"
	"context"
	"strings"
	"testing"
)

func TestStructuredScope(t *testing.T) {
	w := &Workspace{Req: Request{Allow: []string{"src"}}, ctx: context.Background(), ids: map[string]string{"src/a.go": "a", "src/b.go": "b"}}
	n := w.Navigate("", "", "")
	n.Graph = semantic.Build("test", "commit", []*semantic.Unit{
		semantic.Parse("src/a.go", "package test\nfunc Caller(){Receive()}"),
		semantic.Parse("src/b.go", "package test\nfunc Receive(){}")})
	q := Input{Action: "find_callers", Query: "Receive", File: "src/a.go"}
	hits := strings.Join(n.structured(q), " ")
	if !strings.Contains(hits, "src/b.go:2") || !strings.Contains(hits, "src/a.go:2") {
		t.Fatal(hits)
	}
	for _, name := range []string{"src/a.go", "src/b.go"} {
		w.Req.Deny = []string{name}
		if len(n.structured(q)) != 0 {
			t.Fatal("unauthorized relation")
		}
	}
	w.Req.Deny = nil
	delete(w.ids, "src/b.go")
	if len(n.structured(q)) != 0 {
		t.Fatal("stale target")
	}
}

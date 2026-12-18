package semantic

import (
	"strings"
	"testing"
)

// Fresh offline investigation fixture. Keep the question separate from the
// index and require a physical source check for every semantic assertion.
const investigationCaller = `package demo
func Ship(enabled bool, n int, p Port) int {
 if !enabled { return n }
 moved := n + 2
 delivered := p.Push(moved)
 return delivered
}`
const investigationPeer = `package demo
type Port struct{}
func (Port) Push(units int) int {
 if units < 0 { panic("stopped") }
 return units
}`

func TestInvestigation(t *testing.T) {
	a, b := Parse("a.go", investigationCaller), Parse("b.go", investigationPeer)
	idx := Build("workspace", "snapshot", []*Unit{a, b})
	if a.Partial || b.Partial || idx.Truncated {
		t.Fatal("unexpected degradation")
	}
	data := idx.Query([]string{"Ship"}, 16)
	for _, kind := range []string{"call", "argument", "result", "return", "condition", "assign", "skip"} {
		if len(matches(data, kind, "", 0, 0)) == 0 {
			t.Errorf("16-edge query lost %s", kind)
		}
	}
	all := idx.Query(nil, 256)
	for _, w := range []struct {
		k    string
		l, r int
	}{
		{"call", 5, 3}, {"argument", 5, 3}, {"result", 3, 5}, {"return", 6, 6},
		{"condition", 3, 3}, {"condition", 4, 4}, {"panic", 4, 4}, {"skip", 3, 3}, {"skip", 4, 4},
	} {
		if n := len(matches(all, w.k, "resolved", w.l, w.r)); n != 1 {
			t.Errorf("%+v got %d", w, n)
		}
	}
	args := matches(all, "argument", "resolved", 5, 3)
	if len(args) != 1 || !strings.Contains(args[0].From, "#moved@") || !strings.Contains(args[0].To, ".units@") {
		t.Fatal("wrong formal binding", args)
	}
	// Independent bounded line checks, not values extracted from cached ASTs.
	for _, read := range []struct {
		body     string
		line     int
		contains string
	}{
		{investigationCaller, 3, "!enabled"}, {investigationCaller, 4, "n + 2"}, {investigationCaller, 5, "Push(moved)"}, {investigationCaller, 6, "return delivered"},
		{investigationPeer, 3, "units int"}, {investigationPeer, 4, "units < 0"}, {investigationPeer, 5, "return units"},
	} {
		if !strings.Contains(strings.Split(read.body, "\n")[read.line-1], read.contains) {
			t.Fatal("source mismatch", read.line)
		}
	}
	symbols, edges := idx.Stats()
	t.Logf("M36 simulation local batch S01 files=2 full=2 symbols=%d edges=%d first_query=%d physical_checks=7", symbols, edges, len(data))
	for _, e := range all {
		switch e.Kind {
		case "call", "argument", "result", "condition", "skip", "assign", "return", "panic":
			t.Logf("%s %s:%d -> %s:%d %s", e.Kind, e.File, e.Line, e.TargetFile, e.TargetLine, e.Status)
		}
	}
	noPeer := Build("workspace", "without", []*Unit{a})
	if len(matches(noPeer.Query([]string{"Ship"}, 16), "call", "unresolved", 5, 0)) != 1 {
		t.Fatal("missing peer treated as known")
	}
}

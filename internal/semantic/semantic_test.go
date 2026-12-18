package semantic

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// The fixtures are parsed as data, never compiled or executed.
const entry = `package probe
// Fake() and W.Drop(x) must not be indexed.
func Entry(v int, a A, b B, h Handler) int {
 if v == 0 { return 7 }
 copy := v
 if copy < 0 { panic("private-literal") }
 n := a.Drop(copy)
 if n > 0 {
  n := b.Drop(v)
  return n
 }
 return h.Drop(n)
}`
const defs = `package probe
type A struct{}
type B struct{}
type Handler interface { Drop(int) int }
func (a A) Drop(value int) int { return value }
func (b B) Drop(other int) int { return other }`

func sample() *Index {
	return Build("workspace", "commit", []*Unit{Parse("sub/a.go", entry), Parse("sub/b.go", defs)})
}
func matches(es []Edge, kind, status string, line, target int) []Edge {
	var found []Edge
	for _, e := range es {
		if e.Kind == kind && (status == "" || e.Status == status) && (line == 0 || e.Line == line) && (target == 0 || e.TargetLine == target) {
			found = append(found, e)
		}
	}
	return found
}
func TestScopeBindingFlow(t *testing.T) {
	idx := sample()
	edges := idx.Query([]string{"Entry"}, 128)
	for _, e := range edges {
		if strings.Contains(fmt.Sprint(e), "private-literal") || e.Line == 2 && e.File == "sub/a.go" {
			t.Fatalf("leak: %v", e)
		}
	}
	for _, want := range []struct {
		kind, status        string
		line, target, count int
	}{
		{"call", "resolved", 7, 5, 1}, {"call", "resolved", 9, 6, 1}, {"call", "candidate", 12, 0, 2},
		{"call", "resolved", 12, 0, 0}, {"argument", "resolved", 7, 5, 1}, {"argument", "resolved", 9, 6, 1},
		{"skip", "", 4, 0, 1}, {"skip", "", 6, 0, 1}, {"panic", "", 6, 0, 1}, {"condition", "", 8, 0, 1},
	} {
		if got := matches(edges, want.kind, want.status, want.line, want.target); len(got) != want.count {
			t.Errorf("%+v got %v", want, got)
		}
	}
	inner, outer := matches(edges, "return", "", 10, 0), matches(edges, "argument", "candidate", 12, 0)
	if len(inner) != 1 || len(outer) != 2 || inner[0].From == outer[0].From {
		t.Fatal("shadowed binding collapsed", inner, outer)
	}
	if len(idx.Query([]string{"Fake"}, 128)) != 0 || len(idx.Query([]string{"Entry"}, 2)) != 2 {
		t.Fatal("hint filtering or budget")
	}
	if t.Failed() {
		for _, e := range edges {
			t.Logf("%+v", e)
		}
	}
}
func TestPartial(t *testing.T) {
	for _, p := range []struct{ file, source string }{{"x.rb", "def f; end"}, {"x.go", "package p; func Broken("}} {
		if !Parse(p.file, p.source).Partial {
			t.Fatal("missing degradation", p.file)
		}
	}
}
func TestConcurrentBuild(t *testing.T) {
	a, b := Parse("sub/a.go", entry), Parse("sub/b.go", defs)
	expected := sample().Query(nil, 256)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			i := Build("workspace", "commit", []*Unit{b, a})
			if !reflect.DeepEqual(expected, i.Query(nil, 256)) {
				t.Error("non-deterministic build")
			}
		}()
	}
	wg.Wait()
}

func TestTypeAndScopeCounterexamples(t *testing.T) {
	for _, c := range []struct {
		title, src string
		want       string
	}{
		{"missing receiver", "func Start(v Missing) { v.Send() }\nfunc Send(){}", "unresolved"},
		{"missing signature type", "func Start(){ Send(nil) }\nfunc Send(v Missing) {}", "candidate"},
		{"function variable", "func Start(Send func()) { Send() }\nfunc Send() {}", "unresolved"},
		{"duplicate declaration", "func Start() { Send() }\nfunc Send() {}\nfunc Send() {}", "candidate"},
		{"import without importer", "import \"hidden/module\"\nfunc Start() { module.Send() }\nfunc Send() {}", "unresolved"},
		{"wrong argument", "func Start() { Send(true) }\nfunc Send(n int) {}", "candidate"},
		{"pointer method", "type S struct{}\nfunc Start(s S) { s.Send() }\nfunc (s *S) Send() {}", "resolved"},
		{"method expression", "type S struct{}\nfunc Start(s S) { S.Send(s) }\nfunc (s S) Send() {}", "resolved"},
	} {
		t.Run(c.title, func(t *testing.T) {
			i := Build("r", "c", []*Unit{Parse("p.go", "package p\n"+c.src), Parse("other/p.go", "package p\nfunc Send(){}")})
			edges := matches(i.Query([]string{"Start"}, 64), "call", "", 0, 0)
			n := 1
			if c.title == "duplicate declaration" {
				n = 2
			}
			if len(edges) != n || len(matches(edges, "call", c.want, 0, 0)) != n || edges[0].TargetFile == "other/p.go" {
				t.Errorf("want %s got %v", c.want, edges)
			}
		})
	}
}
func TestMutuallyExclusiveFlow(t *testing.T) {
	u := Parse("guard.go", `package sample
func split(n int) (int, int) { return n, n }
func choose(a, b int, gate bool) int {
 x, y := split(a)
 if gate {
  x = y
 } else {
  x = b
 }
 return x
}`)
	edges := Build("r", "c", []*Unit{u}).Query([]string{"choose"}, 128)
	if len(matches(edges, "result", "resolved", 2, 4)) != 2 {
		t.Fatal("tuple result")
	}
	for _, arm := range []struct {
		kind   string
		source int
	}{{"choice.then", 6}, {"choice.else", 8}} {
		part := matches(edges, arm.kind, "candidate", arm.source, 5)
		if len(part) != 1 {
			t.Fatal("lost arm", arm, edges)
		}
		if ret := matches(edges, "return", "", 10, 0); len(ret) != 1 || ret[0].From != part[0].To || ret[0].Status != "candidate" {
			t.Fatal("overstated merged value", ret)
		}
	}
}
func TestSwitchScope(t *testing.T) {
	sample := Parse("x.go", `package sample
func Run(v int) int {
 switch v {
 case 1: return step(v)
 case 2: panic("never saved")
 default: return 0
 }
}
func step(x int) int { return x }`)
	es := Build("r", "1", []*Unit{sample}).Query([]string{"Run"}, 128)
	if len(matches(es, "case", "", 0, 0)) != 3 || len(matches(es, "call", "resolved", 4, 9)) != 1 || len(matches(es, "panic", "", 5, 0)) != 1 {
		t.Fatal("lost exit", es)
	}
}
func TestPhysicalLinesAndRevocation(t *testing.T) {
	u := Parse("x.go", "package sample\n//line leak.go:100\nfunc Call(){ Launch() }")
	def := Parse("y.go", "package sample\nfunc Launch(){}")
	a := Build("r", "1", []*Unit{u, def})
	b := Build("r", "2", []*Unit{u})
	x := matches(a.Query(nil, 128), "call", "resolved", 3, 2)
	y := matches(b.Query(nil, 128), "call", "unresolved", 3, 0)
	if len(x) != 1 || len(y) != 1 || x[0].File != "x.go" || x[0].From == y[0].From || y[0].TargetFile != "" {
		t.Fatal(x, y)
	}
	x[0].File = "mutated"
	if len(matches(a.Query(nil, 128), "call", "resolved", 3, 2)) != 1 {
		t.Fatal("mutable index")
	}
}

func TestBuildConstraintsAndRelinking(t *testing.T) {
	caller := Parse("call.go", "package p\nfunc Select() int {return Pick()}")
	a := Parse("on.go", "//go:build active\n\npackage p\nfunc Pick() int {return 1}")
	b := Parse("off.go", "//go:build !active\n\npackage p\nfunc Pick() int {return 0}")
	plain := Parse("plain.go", "package p\nfunc Pick() int {return 3}")
	for j, s := range []struct {
		units []*Unit
		want  string
		n     int
	}{
		{[]*Unit{caller}, "unresolved", 1},
		{[]*Unit{caller, a}, "candidate", 1},
		{[]*Unit{caller, a, b}, "candidate", 2},
		{[]*Unit{caller, plain}, "resolved", 1},
		{[]*Unit{caller}, "unresolved", 1},
	} {
		i := Build("r", fmt.Sprint(j), s.units)
		es := matches(i.Query([]string{"Select"}, 32), "call", "", 2, 0)
		if len(es) != s.n || len(matches(es, "call", s.want, 2, 0)) != s.n {
			t.Errorf("step=%d want %d %s got %v", j, s.n, s.want, es)
		}
		if len(es) == 2 && es[0].TargetFile == es[1].TargetFile {
			t.Error("aliased distinct configurations")
		}
	}
}
func TestLimitsAndNoLiteral(t *testing.T) {
	for _, p := range []string{"../outside.go", "x.py", "ignored.go"} {
		if !Parse(p, strings.Repeat("a", 1<<20+1)).Partial {
			t.Fatal("unbounded parse")
		}
	}
	u := Parse("fixture.go", "package p\nconst x=\"should-be-removed\"\nfunc run(){ panic(\"secret-text\") }")
	i := Build("r", "token", []*Unit{u})
	if len(i.Query([]string{"secret-text", "should-be-removed"}, 32)) != 0 {
		t.Fatal("cached literals")
	}
	if len(i.Query(nil, 0)) != 0 || len(i.Query(nil, -1)) != 0 {
		t.Fatal("bad limit")
	}
}

func TestForwardedTuple(t *testing.T) {
	u := Parse("relay.go", `package relay
func separate() (int, string) {return 1, ""}
func finish(x int, y string){}
func start(){ finish(separate()) }`)
	edges := Build("r", "c", []*Unit{u}).Query([]string{"start"}, 128)
	args := matches(edges, "argument", "resolved", 4, 3)
	if len(args) != 2 || args[0].From == args[1].From || args[0].To == args[1].To {
		t.Fatal("tuple arguments collapsed", args)
	}
}

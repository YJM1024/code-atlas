package semantic

import (
	"strconv"
	"strings"
	"testing"
)

func flowFixture(t *testing.T, body string) []Edge {
	t.Helper()
	unit := Parse("context.go", "package p\n"+body)
	idx := Build("repo", "rev", []*Unit{unit})
	if unit.Partial || idx.Truncated {
		t.Fatal("incomplete fixture")
	}
	return idx.Query(nil, 1024)
}

// Check both sides: each input must have a resolved path to exactly its
// corresponding result, including through a nested call with a single site.
func TestRepeatedTupleContexts(t *testing.T) {
	es := flowFixture(t, `func Run(p,q,r,s int) (int,int,int,int) {
 a,b:=relay(p,q); c,d:=relay(r,s)
 return a,b,c,d
}
func relay(x,y int) (int,int) {return ((swap(x,y)))}
func swap(u,v int) (int,int) {return v,u}`)
	for arg, result := range map[string]int{"p": 1, "q": 0, "r": 3, "s": 2} {
		seen := make(map[string]bool)
		for _, e := range es {
			if e.Kind == "argument" && strings.Contains(e.From, "."+arg+"@") {
				seen[e.From] = true
			}
		}
		for changed := true; changed; {
			changed = false
			for _, e := range es {
				if !seen[e.From] || seen[e.To] || e.Status != "resolved" {
					continue
				}
				switch e.Kind {
				case "argument", "return", "exit", "result", "assign":
					seen[e.To], changed = true, true
				}
			}
		}
		got := 0
		for node := range seen {
			if strings.Contains(node, ".Run@") && strings.Contains(node, "#result") {
				got++
				if !strings.HasSuffix(node, "#result"+strconv.Itoa(result)) {
					t.Errorf("%s unexpectedly reached %s", arg, node)
				}
			}
		}
		if got != 1 {
			t.Errorf("%s reached %d result slots: %v", arg, got, seen)
		}
	}
}

func TestParenthesizedMethodTuple(t *testing.T) {
	es := flowFixture(t, `type Sink struct{}
func (Sink) Store(n int, ok bool){}
func pack(s Sink) (Sink,int,bool) {return s, 1, true}
func Save(s Sink) { (Sink.Store)(((pack(s)))) }`)
	args := matches(es, "argument", "resolved", 5, 3)
	recv := matches(es, "receiver", "resolved", 5, 3)
	if len(args) != 2 || len(recv) != 1 || !strings.HasSuffix(recv[0].From, "#value0") ||
		!strings.HasSuffix(args[0].From, "#value1") || !strings.HasSuffix(args[1].From, "#value2") {
		t.Fatal(args, recv)
	}
}

func TestBlockingAndSurvivingSelect(t *testing.T) {
	es := flowFixture(t, `func Wait() int {
 select {}
 return 0
}
func Read(c chan int, done chan bool) int {
 n:=0
 select {
 case <-done: (panic)("stop")
 case n = <-c:
 }
 return n
}`)
	if len(matches(es, "return", "", 4, 0)) != 0 || len(matches(es, "skip", "", 0, 0)) != 0 ||
		len(matches(es, "control", "resolved", 10, 12)) == 0 || len(matches(es, "return", "resolved", 12, 0)) != 1 {
		t.Fatal(es)
	}
}

func TestTypeSwitchSurvivor(t *testing.T) {
	es := flowFixture(t, `func Check(x any) int {
 switch v:=x.(type) {
 case int: return v
 case string: return len(v)
 default: _ = v
 }
 return 0
}`)
	if len(matches(es, "assign", "unresolved", 3, 0)) != 0 ||
		len(matches(es, "condition", "resolved", 2, 3)) != 1 ||
		len(matches(es, "control", "resolved", 6, 8)) == 0 {
		t.Fatal(es)
	}
	for _, line := range []int{4, 5, 6} {
		edges := matches(es, "assign", "resolved", 2, line)
		if len(edges) != 1 || !strings.Contains(edges[0].To, ".v@") {
			t.Errorf("wrong case variable at %d: %v", line, edges)
		}
	}
}

func TestRecursiveContextsAreBounded(t *testing.T) {
	unit := Parse("recursive.go", "package p\nfunc Rec(k int) int { if k==0{return k};return Rec(k-1) }")
	idx := Build("repo", "rev", []*Unit{unit})
	if _, edges := idx.Stats(); !idx.Truncated || edges > 128 || edges == 0 {
		t.Fatal("recursion must stop at a visible boundary", idx.Truncated, edges)
	}
}

// A package declaration is shared, even when it is forwarded to another
// function or used as a receiver. A shadowing parameter is not shared.
func TestSharedObjectContexts(t *testing.T) {
	es := flowFixture(t, `type Counter int
var base Counter = 2
const offset = 1
func (c Counter) Value() int {return int(c)}
func ID(base Counter) Counter {return base}
func read(n Counter) (int,Counter) {return base.Value()+int(ID(base))+offset, ID(n)}
func Run(x,y Counter) (int,Counter,int,Counter) {
 a,b:=read(x)
 c,d:=read(y)
 return a,b,c,d
}`)
	for ident, want := range map[string]string{"base": "02", "offset": "02", "x": "1", "y": "3"} {
		seen := map[string]bool{}
		for _, e := range es {
			if e.Kind == "declare" && strings.Contains(e.From, "."+ident+"@") && e.Line != 6 {
				seen[e.From] = true
			}
		}
		if len(seen) != 1 {
			t.Fatalf("%s declarations %v", ident, seen)
		}
		for _, e := range es {
			if seen[strings.Split(e.From, "#ctx")[0]] && strings.Contains(e.From, "#ctx") {
				t.Errorf("context-local copy of %s: %v", ident, e)
			}
		}
		for changed := true; changed; {
			changed = false
			for _, e := range es {
				if e.Status != "resolved" || !seen[e.From] || seen[e.To] {
					continue
				}
				switch e.Kind {
				case "return", "exit", "result", "assign", "operand", "argument", "receiver", "convert":
					seen[e.To] = true
					changed = true
				}
			}
		}
		got := ""
		for j := 0; j < 4; j++ {
			for node := range seen {
				if strings.Contains(node, ".Run@") && strings.HasSuffix(node, "#result"+strconv.Itoa(j)) {
					got += strconv.Itoa(j)
				}
			}
		}
		if got != want {
			t.Errorf("%s reached results %s, want %s", ident, got, want)
		}
	}
}

func TestSharedWritesKeepLocalVersions(t *testing.T) {
	es := flowFixture(t, `var state int
func set(v int) int {
 state = v
 return state
}
func Run(a,b int) (int,int) {return set(a),set(b)}`)
	decl := matches(es, "declare", "resolved", 2, 2)
	if len(decl) != 1 {
		t.Fatal(decl)
	}
	global := decl[0].To
	writes := map[string]bool{}
	for _, e := range es {
		if e.Kind == "assign" && e.To == global && strings.Contains(e.From, "#ctx") && e.Status == "resolved" {
			writes[e.From] = true
		}
	}
	if len(writes) != 2 {
		t.Fatalf("missing per-call writes to %s: %v", global, writes)
	}
	for _, e := range matches(es, "return", "resolved", 5, 0) {
		if strings.Contains(e.To, "#ctx") {
			if !writes[e.From] {
				t.Fatalf("read discarded local version: %v", e)
			}
			delete(writes, e.From)
		}
	}
	if len(writes) != 0 {
		t.Fatal("missing readback", writes)
	}
}

func TestClosureUsesEnclosingInvocation(t *testing.T) {
	es := flowFixture(t, `var shared int
func outer(x int) int {
 saved:=x
 _=func() int { return saved+shared }
 return saved
}
func Run(a,b int)(int,int){return outer(a),outer(b)}`)
	seen := map[string]bool{}
	for _, e := range matches(es, "assign", "resolved", 3, 4) {
		if strings.Contains(e.To, "#ctx") {
			seen[e.To] = true
		}
	}
	if len(seen) != 2 {
		t.Fatal("bad outer assignments", seen)
	}
	globals := 0
	for _, e := range matches(es, "operand", "candidate", 0, 5) {
		if !strings.Contains(e.To, "#ctx") {
			continue
		}
		if strings.Contains(e.From, ".shared@") && !strings.Contains(e.From, "#ctx") {
			globals++
		} else if seen[e.From] && strings.HasSuffix(e.To, e.From[strings.Index(e.From, "#ctx"):]) {
			delete(seen, e.From)
		} else {
			t.Errorf("capture identity detached from scope: %v", e)
		}
	}
	if globals != 2 || len(seen) != 0 {
		t.Fatal("closure lost references", globals, seen)
	}
}

package semantic

import (
	"go/ast"
	"go/token"
	"reflect"
	"strings"
	"testing"
)

func TestImplicitVariablesAtSameLine(t *testing.T) {
	unit := Parse("same.go", `package p
func Pick(input any, value int) {
 switch value := input.(type) {case int: _ = value; case string, bool: _ = value; default: _ = value}
 _ = value
}`)
	declared, read := map[string]int{}, map[string]int{}
	for _, e := range Build("r", "v", []*Unit{unit}).Query(nil, 128) {
		if !strings.Contains(e.To, ".value@") {
			continue
		}
		switch e.Kind {
		case "declare":
			declared[e.To]++
		case "use":
			read[e.To]++
		}
	}
	if len(declared) != 4 || !reflect.DeepEqual(declared, read) {
		t.Fatalf("outer variable and three case scopes: declarations %v, reads %v", declared, read)
	}
}

func TestInitializerRoutesEachResultOnce(t *testing.T) {
	unit := Parse("init.go", `package p
func Split() (int, bool) { return 1, true }
var head, ok = Split()
var fallback int
var _, _ = Split()
func Later() { _, _ = Split() }`)
	idx := Build("r", "v", []*Unit{unit})
	edges := idx.Query(nil, 256)
	if idx.Truncated || len(matches(edges, "call", "resolved", 0, 2)) != 3 ||
		len(matches(edges, "call", "", 4, 0)) != 0 {
		t.Fatal("missing or repeated initializer", edges)
	}
	assigned := matches(edges, "assign", "resolved", 3, 3)
	if len(assigned) != 2 || assigned[0].From == assigned[1].From ||
		!strings.Contains(assigned[0].To, ".head@") || !strings.Contains(assigned[1].To, ".ok@") {
		t.Fatal("tuple initializer", assigned)
	}
	if len(matches(edges, "assign", "", 5, 0)) != 0 {
		t.Fatal("blank sink assigned")
	}
}

func TestArrayDimensionIdentityAcrossUnits(t *testing.T) {
	def := Parse("def.go", "package p\nfunc Take(x [0x10]int) {}")
	call := Parse("call.go", `package p
const other = 17
func Run(v [other]int) {
 Take([16]int{1,2,3})
 Take([17]int{})
 Take(v)
}`)
	a := Build("r", "c", []*Unit{call, def}).Query(nil, 128)
	b := Build("r", "c", []*Unit{def, call}).Query(nil, 128)
	if !reflect.DeepEqual(a, b) || len(matches(a, "call", "resolved", 4, 2)) != 1 ||
		len(matches(a, "call", "candidate", 5, 2)) != 1 || len(matches(a, "call", "candidate", 6, 2)) != 1 {
		t.Fatal("dimension identity", matches(a, "call", "", 0, 0))
	}
	for _, unit := range []*Unit{call, def} {
		ast.Inspect(unit.tree, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.INT && lit.Value != "1" {
				t.Errorf("cached integer payload %q", lit.Value)
			}
			return true
		})
	}
}

func TestConditionalAliasOnlyAffectsItsReceiver(t *testing.T) {
	common := Parse("common.go", `package p
type A struct{}
type B struct{}
func (A) Push(){}
func (B) Push(){}
type Link = Local
func Run(x Link, y A) {
 x.Push()
 y.Push()
}`)
	for _, tc := range []struct {
		name  string
		units []*Unit
		want  string
		n     int
	}{
		{"ordinary", []*Unit{Parse("default.go", "package p; type Local = A")}, "resolved", 1},
		{"single-tag", []*Unit{Parse("tag.go", "//go:build feature\n\npackage p; type Local = A")}, "candidate", 1},
		{"several-platforms", []*Unit{Parse("alt_linux.go", "package p; type Local = A"), Parse("alt_windows.go", "package p; type Local = B")}, "candidate", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			es := Build("r", "c", append(tc.units, common)).Query(nil, 128)
			if len(matches(es, "call", tc.want, 8, 0)) != tc.n ||
				len(matches(es, "call", "", 8, 0)) != tc.n || len(matches(es, "call", "resolved", 9, 4)) != 1 {
				t.Fatal("conditional target leaked into direct binding", matches(es, "call", "", 0, 0))
			}
		})
	}
}

func TestInterfacePromotionRequiresCompleteMethodSet(t *testing.T) {
	unit := Parse("promotion.go", `package p
type Port interface { Push(); Key() }
type Source struct{}
func (*Source) Push(){}
type Keyed struct{}
func (Keyed) Key(){}
type First struct{ Source; Keyed }
type Second struct{ *Source; Keyed }
type Unrelated struct{}
func (Unrelated) Push(){}
type Ambiguous struct{ Source; Unrelated; Keyed }
func Run(p Port, x First) {
 p.Push()
 x.Push()
}`)
	es := Build("r", "c", []*Unit{unit}).Query(nil, 128)
	if len(matches(es, "call", "", 13, 0)) != 1 || len(matches(es, "call", "candidate", 13, 4)) != 1 ||
		len(matches(es, "call", "resolved", 14, 4)) != 1 {
		t.Fatal("missing, duplicate or ambiguous promoted method", matches(es, "call", "", 0, 0))
	}
}

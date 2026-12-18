package raa

import (
	"codeatlas/internal/semantic"
	"context"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestProjectedIdentityKeepsScopeAndBudget(t *testing.T) {
	const short = "scope/X@f.go:4:7"
	if projectedIdentity(short) != short {
		t.Fatal("short identities should remain readable")
	}
	prefix := strings.Repeat("長", 100)
	a, b := projectedIdentity(prefix+"#value0"), projectedIdentity(prefix+"#value1")
	if !utf8.ValidString(a) || utf8.RuneCountInString(a) > 96 || a == b || a != projectedIdentity(prefix+"#value0") {
		t.Fatal("projection must be stable, bounded and slot-specific", a, b)
	}
	name := strings.Repeat("Long", 30)
	w := &Workspace{Req: Request{Allow: []string{"src"}}, ctx: context.Background(), ids: map[string]string{"src/a.go": "a"}}
	nav := w.Navigate("", "", "")
	nav.Graph = semantic.Build("r", "c", []*semantic.Unit{
		semantic.Parse("src/a.go", "package p; func Run() { {"+name+":=1; _="+name+"}; {"+name+":=2; _="+name+"} }"),
	})
	input := Input{Action: "find_symbol", Query: name}
	distinct := map[string]bool{}
	for _, hit := range nav.structured(input) {
		if strings.Contains(hit, " declare ") {
			distinct[hit] = true
		}
	}
	if len(distinct) != 2 {
		t.Fatal("same-line scopes collapsed", distinct)
	}
	w.Req.Deny = []string{"src/a.go"}
	if len(nav.structured(input)) != 0 {
		t.Fatal("projection disclosed a denied identity")
	}
}

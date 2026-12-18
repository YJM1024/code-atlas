package analysis

import (
	"strings"
	"testing"
)

func TestObservationScopes(t *testing.T) {
	src := Source{Repo: "project/a", Entry: "fn"}
	src.add(Step{Kind: "entry", Line: 1, End: 1})
	outer := src.add(Step{Kind: "if", Line: 1, End: 1, Detail: "条件 ready"})
	guard := src.add(Step{Parent: outer, Kind: "if", Line: 2, End: 2, Detail: "条件 active"})
	src.add(Step{Kind: "throw", Parent: guard, Line: 3, End: 3, Detail: "抛出错误"})
	src.add(Step{Kind: "call", Parent: guard, Line: 3, End: 3, Detail: "重复子表达式"})
	src.add(Step{Kind: "return", Line: 4, End: 4, Detail: "返回 value"})
	text := observationText(src, "fallback")
	if !strings.Contains(text, "条件 ready 时 → 条件 active 时 → 抛出错误") || !strings.Contains(text, "独立出口") || !strings.Contains(text, "返回 value") || strings.Contains(text, "重复子表达式") {
		t.Fatal(text)
	}
}

package app

import (
	"codeatlas/internal/analysis"
	"codeatlas/internal/resource"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHistoricalRevocationAndFreshPlan(t *testing.T) {
	s := startTest(t, fake())
	create(t, s)
	advance(t, s, 4)
	env := Sample()
	env.Repos = env.Repos[1:]
	must(t, s, Action{Op: "environment", Env: &env})
	sc := s.State(0).Scenarios[0]
	if _, err := s.Apply(context.Background(), Action{Op: "run", Scenario: sc.ID, Revision: sc.Revision, RequestID: "old"}, "cli", false); err == nil {
		t.Fatal("运行未采用计划修订")
	}
	original := Sample()
	original.Revision = 2
	must(t, s, Action{Op: "environment", Env: &original})
	must(t, s, Action{Op: "rollback", Stage: 3, Reason: "恢复输入"})
	f := produce(t, s)
	sc = s.State(0).Scenarios[0]
	if validTarget(sc, f, "conclusion:C99/row:404/col:missing") || validTarget(sc, f, "conclusion:C1/row:404") || validTarget(sc, f, "source:S1/step:404") {
		t.Fatal("选区没有校验")
	}
	if !validTarget(sc, f, "source:S1/step:1") {
		t.Fatal("步骤无法定位")
	}
	env.Revision = 3
	must(t, s, Action{Op: "environment", Env: &env})
	alias := Sample()
	alias.ID = "alias"
	alias.Revision = 0
	alias.Repos = alias.Repos[:1]
	alias.Repos[0].ID = "other/orders"
	must(t, s, Action{Op: "environment", Env: &alias})
	for _, target := range []string{"gh/orders", "other/orders"} {
		st := must(t, s, Action{Op: "deny", Target: target}).State
		if !slices.Contains(st.Denied, "gh/orders") || len(st.Scenarios[0].Facts[0].Result.Sources) != 0 {
			t.Fatal("历史来源撤权失败")
		}
		must(t, s, Action{Op: "allow", Target: target})
	}
}
func TestMinorAndUnsupportedClaim(t *testing.T) {
	if !(Version{1, 9}).less(Version{1, 10}) || (Version{2, 0}).less(Version{1, 20}) {
		t.Fatal("版本不能作字符串比较")
	}
	old := Fact{Entities: map[string]EntityRevision{"C": {Version: Version{2, 1}, References: map[string]Version{"E": {2, 10}}}}}
	current := map[string]EntityRevision{"C": {Version: Version{2, 2}, References: map[string]Version{"E": {2, 9}}}, "E": {Version: Version{2, 9}}}
	if monotone(current, []Fact{old, {}}) == nil {
		t.Fatal("间断降版")
	}
	s := startTest(t, fake())
	create(t, s)
	f := produce(t, s)
	f.Result.Columns = []analysis.Column{{ID: "delivery", Title: "发起配送", Evidence: []string{"E1"}}}
	f.Result.Rows[0].Cells = map[string]string{"delivery": "否"}
	f.Result.Sources[0].Steps[0].File = "DefaultPaymentService.java"
	assignVersions(f, nil)
	if !strings.Contains(strings.Join(validateFact(*f, nil), ""), "分析快照") {
		t.Fatal("支付判断被当作配送依据")
	}
	f.Result.SummaryEvidence = ""
	if !strings.Contains(strings.Join(validateFact(*f, nil), ""), "概述") {
		t.Fatal("无依据的概述被接受")
	}
}

func TestExternalInputAndTimer(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ATLAS_INPUTS", root)
	write := func(contents string) {
		if err := os.WriteFile(filepath.Join(root, "sockshop.json"), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"inputs":{"limit":"50"},"services":[]}`)
	s := startTest(t, fake())
	create(t, s)
	f := produce(t, s)
	must(t, s, Action{Op: "approve", Digest: f.Digest})
	write(`{"inputs":{"limit":"40"},"services":[]}`)
	must(t, s, Action{Op: "monitor", Interval: 1})
	st := await(t, s, func(st State) bool { return len(st.Checks) > 0 && st.Scenarios[0].Stage == 6 })
	sc := st.Scenarios[0]
	if st.Checks[0].Run == "" || len(st.Checks[0].Changes) == 0 || f.Env.Inputs["limit"] != "50" || sc.fact(sc.Candidate).Env.Inputs["limit"] != "40" || sc.Baseline != f.ID {
		t.Fatalf("检查或分析顺序错误 %+v", st.Checks[0])
	}
	d := sc.fact(sc.Candidate).Digest
	must(t, s, Action{Op: "monitor", Interval: 0})
	write(`{"inputs":{"limit":"35"},"services":[]}`)
	sc = s.State(0).Scenarios[0]
	if _, err := s.Apply(context.Background(), Action{Op: "approve", Scenario: sc.ID, Revision: sc.Revision, Digest: d, RequestID: "newer"}, "cli", true); err == nil {
		t.Fatal("环境输入变化仍批准")
	}
}
func TestPublicPaymentOnly(t *testing.T) {
	if os.Getenv("ATLAS_MIRRORS") == "" {
		t.Skip("requires public checkouts")
	}
	ctx := context.Background()
	specs := Sample().Repos[1:2]
	rs, err := resource.Acquire(ctx, t.TempDir(), specs)
	if err != nil {
		t.Fatal(err)
	}
	defer resource.Release(rs)
	for _, limit := range []string{"50", "90"} {
		start := time.Now()
		result, err := analysis.Analyze(ctx, analysis.Request{Repos: rs, Entry: "gh/payment", Inputs: map[string]string{"limit": limit}, Hints: []string{"authorize"}, Question: "支付授权条件和拒绝后的记录"})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Sources) == 0 || len(result.Rows) == 0 {
			t.Fatal(result.Unknowns)
		}
		for _, src := range result.Sources {
			if src.Repo != rs[0].ID {
				t.Fatal("范围外仓库")
			}
		}
		if !strings.Contains(strings.ToLower(hashableText(result)), "authoriz") {
			t.Fatal("未定位授权入口")
		}
		b, _ := json.Marshal(result.Metrics)
		t.Logf("限额 %s · %s · %s · %s", limit, time.Since(start), result.Summary, b)
	}
}

func hashableText(v any) string { b, _ := json.Marshal(v); return string(b) }

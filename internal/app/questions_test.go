package app

import (
	"codeatlas/internal/analysis"
	"context"
	"sync/atomic"
	"testing"
)

func TestSharedRootsAndSelectiveReuse(t *testing.T) {
	var calls atomic.Int32
	api := fake()
	var budgets atomic.Int32
	api.StaticBuild = "pinned-binary"
	api.Analyze = func(ctx context.Context, r analysis.Request) (analysis.Result, error) {
		calls.Add(1)
		budgets.Add(int32(r.MaxTasks))
		return fake().Analyze(ctx, r)
	}
	s := startTest(t, api)
	d := design()
	d.MaxTasks = 11
	d.Questions = []Question{{ID: "next", Entry: d.Entry, Group: d.Group + "/出口", Question: "异常如何处理？"}}
	must(t, s, Action{Op: "create", EnvID: "sockshop", Name: "双问题", Design: &d})
	first := produce(t, s)
	if len(first.Issues) > 0 || len(first.Conclusions) != 2 || len(rootsOf(first.Requirements)) != 1 || calls.Load() != 2 || budgets.Load() != 11 {
		t.Fatal(first.Issues, calls.Load(), budgets.Load())
	}
	sc := s.State(0).Scenarios[0]
	if !validTarget(sc, first, "conclusion:C-next/row:row-1/col:amount") || !validTarget(sc, first, "source:next~S1/step:1") {
		t.Fatal("附加问题选区失效")
	}
	bad := clone(*first)
	bad.Conclusions[1].Result.Columns[0].Evidence = []string{"E1"}
	assignVersions(&bad, nil)
	if len(validateFact(bad, nil)) == 0 {
		t.Fatal("问题间串用证据")
	}
	must(t, s, Action{Op: "approve", Digest: first.Digest})
	must(t, s, Action{Op: "change", Reason: "修订第二问"})
	d.Questions[0].Question = "退出时如何处理？"
	must(t, s, Action{Op: "advance", Design: &d})
	second := produce(t, s)
	if len(second.Issues) != 0 || calls.Load() != 3 || second.Conclusions[0].ReusedFrom != first.ID || second.Conclusions[1].ReusedFrom != "" || second.Versions["conclusion:C1"] != 1 || second.Versions["conclusion:C-next"] != 2 {
		t.Fatalf("%v %d %v", second.Issues, calls.Load(), second.Versions)
	}
	must(t, s, Action{Op: "approve", Digest: second.Digest})
	must(t, s, Action{Op: "change", Reason: "条件变化"})
	d.Inputs = map[string]string{"mode": "new"}
	must(t, s, Action{Op: "advance", Design: &d})
	third := produce(t, s)
	if len(third.Issues) != 0 || calls.Load() != 5 {
		t.Fatal("改变输入后静默复用", third.Issues, calls.Load())
	}
	if st := must(t, s, Action{Op: "deny", Target: "gh/orders"}).State; len(st.Scenarios[0].Facts[0].Conclusions) != 0 {
		t.Fatal("撤权仍显示其他结论")
	}
}

func TestQuestionBoundary(t *testing.T) {
	d := design()
	e := Sample()
	d.Questions = []Question{{ID: "q1", Entry: d.Entry, Question: "重复身份"}}
	if validateDesign(d, &e) == nil {
		t.Fatal("问题身份冲突")
	}
	d.Questions[0].ID = "other"
	d.MaxTasks = 1
	if validateDesign(d, &e) == nil {
		t.Fatal("任务预算不足")
	}
	d.MaxTasks = 3
	d.Inputs = map[string]string{"key": "1"}
	e.Inputs = map[string]string{"key": "2"}
	if _, err := startTest(t, fake()).analyze(context.Background(), e, d, false, nil); err == nil {
		t.Fatal("输入冲突")
	}
}

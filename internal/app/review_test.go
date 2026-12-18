package app

import (
	"codeatlas/internal/analysis"
	"context"
	"testing"
)

func TestModelApprovalReview(t *testing.T) {
	api := fake()
	api.Analyze = func(ctx context.Context, req analysis.Request) (analysis.Result, error) {
		r, err := fake().Analyze(ctx, req)
		r.ReviewRequired = true
		return r, err
	}
	s := startTest(t, api)
	create(t, s)
	f := produce(t, s)
	if len(f.ReviewItems) != 2 || len(f.Issues) > 0 {
		t.Fatal(f.Issues)
	}
	first, second := f.ReviewItems[0], f.ReviewItems[1]
	if len(second.Evidence) != 1 || second.Evidence[0] != "E1" || first.Claim != "C1" {
		t.Fatal("清单未绑定选区与证据")
	}
	sc := s.State(0).Scenarios[0]
	for _, ids := range [][]string{nil, {first.ID}, {first.ID, first.ID}, {first.ID, "other"}} {
		_, err := s.Apply(context.Background(), Action{Op: "approve", RequestID: id("wrong-"), Scenario: sc.ID, Revision: sc.Revision, Digest: f.Digest, Reviewed: ids}, "cli", true)
		if err == nil {
			t.Fatal("未完成复核即可发布")
		}
	}
	if s.State(0).Scenarios[0].Baseline != "" {
		t.Fatal("错误确认改动基线")
	}
	approved := must(t, s, Action{Op: "approve", Digest: f.Digest, Reviewed: []string{second.ID, first.ID}}).State.Scenarios[0]
	if len(approved.Approvals[0].Reviewed) != 2 || approved.Baseline != f.ID {
		t.Fatal("未记录人工决定")
	}
	must(t, s, Action{Op: "change", Reason: "改变需求"})
	next := produce(t, s)
	if checkReview(*next, approved.Approvals[0].Reviewed) == nil {
		t.Fatal("历史确认可重放到新候选")
	}
	st := must(t, s, Action{Op: "deny", Target: "gh/orders"}).State
	if len(st.Scenarios[0].Facts[0].ReviewItems) != 0 {
		t.Fatal("撤权后可通过确认项读取判断")
	}
}

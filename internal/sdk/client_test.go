package sdk

import (
	"codeatlas/internal/resource"
	"context"
	"errors"
	"math"
	"testing"
)

func TestBudgetsAndUsage(t *testing.T) {
	c := Client{MaxCost: .08}
	l, e := c.limits(Task{MaxCost: .04})
	if e != nil || l.cost != .04 || l.turns != 10 || l.tools != 32 {
		t.Fatal(l, e)
	}
	c.MaxTools = 64
	l, e = c.limits(Task{MaxCost: .09})
	if e != nil || l.cost != .08 || l.turns != 14 {
		t.Fatal(l, e)
	}
	for _, bad := range []Client{{MaxTools: -1}, {MaxTools: 65}, {MaxBytes: 300000}, {MaxCost: -1}, {MaxCost: math.Inf(1)}, {Seconds: -1}} {
		if _, e := bad.limits(Task{}); !errors.Is(e, ErrBudget) {
			t.Fatal(bad, e)
		}
	}
	for _, bad := range []Usage{{}, {Input: 1, Cached: 2}, {Input: 20, Cached: 17, Write: 5}, {Input: 10, Reasoning: 5, Output: 4}} {
		if _, e := charge(bad); e == nil {
			t.Fatal("accepted inconsistent usage")
		}
	}
	v, err := charge(Usage{Input: 1000, Cached: 250, Write: 500, Output: 50, Reasoning: 20})
	if err != nil || v != .002275 {
		t.Fatal(v, err)
	}
}
func TestCheckEvidence(t *testing.T) {
	r := Report{Sources: map[string]Receipt{"r1": {File: "file.go", Start: 3, End: 5}}}
	for _, v := range []string{`{}`, `{"findings":[{"text":"x","refs":["r1"]}]}`,
		`{"findings":[{"text":"x","refs":["r2"]}],"externalCalls":[],"configurationRefs":[],"discoveredTargets":[],"unresolvedItems":[]}`,
		`{"findings":[{"text":"x","refs":[]}],"externalCalls":[],"configurationRefs":[],"discoveredTargets":[],"unresolvedItems":[]}`,
		`{"findings":[],"externalCalls":[],"configurationRefs":[],"discoveredTargets":["unverified"],"unresolvedItems":[]}`,
		`{"findings":[],"externalCalls":[],"configurationRefs":[],"discoveredTargets":[],"unresolvedItems":["missing"],"privileged":true}`} {
		if e := checkAnswer([]byte(v), &r); !errors.Is(e, ErrInvalid) {
			t.Fatal(v, e)
		}
	}
	if e := checkAnswer([]byte(`{"findings":[{"text":"ok","refs":["r1"]}],"externalCalls":[],"configurationRefs":[],"discoveredTargets":[],"unresolvedItems":[]}`), &r); e != nil {
		t.Fatal(e)
	}
	if len(r.Findings) != 1 {
		t.Fatal("missing fact")
	}
}
func TestClosedOrDeniedHandle(t *testing.T) {
	c := Client{Worker: "/empty/worker", Python: "/empty/python"}
	for _, v := range []struct {
		ctx  context.Context
		want string
	}{
		{context.Background(), "unavailable"},
		{resource.WithPermission(context.Background(), func(string) bool { return false }), "denied"},
	} {
		r, e := c.Analyze(v.ctx, resource.Repo{ID: "a/b"}, Task{Question: "?"}, nil)
		if Code(e) != v.want || r.Cost != nil || len(r.Sources) > 0 {
			t.Fatal(r, e)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, e := c.Analyze(ctx, resource.Repo{}, Task{Question: "?"}, nil)
	if Code(e) != "cancelled" {
		t.Fatal(e)
	}
}

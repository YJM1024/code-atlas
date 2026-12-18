package analysis

import (
	"codeatlas/internal/intel"
	"codeatlas/internal/resource"
	"codeatlas/internal/sdk"
	"context"
	"testing"
)

func TestQuestionIndependentPreparation(t *testing.T) {
	r := checkout(t, "demo", "test.go", "package p\nfunc Gate(x int) int {if x>1 {return x}; return 1}\nfunc Call() int { return Gate(3) }\n")
	cache := new(intel.Cache)
	req := Request{Entry: "demo", Repos: []resource.Repo{r}, Cache: cache, Question: "Gate", Hints: []string{"Gate"}}
	req.SDK = &SDKOptions{MaxCost: .30, MaxTools: 16, Analyzer: sdkFunc(func(ctx context.Context, repo resource.Repo, task sdk.Task, emit func(sdk.Event)) (sdk.Report, error) {
		if task.Graph == nil || len(task.Graph.Query([]string{"Gate"}, 16)) == 0 {
			t.Fatal("semantic API not wired")
		}
		a := sdkSample(repo)
		a.Sources = map[string]sdk.Receipt{"r1": {File: "test.go", Start: 1, End: 3, Hash: readDigest("r1", "test.go", 1, []string{"package p", "func Gate(x int) int {if x>1 {return x}; return 1}", "func Call() int { return Gate(3) }"})}}
		return a, nil
	})}
	for i := 0; i < 2; i++ {
		out, e := Analyze(context.Background(), req)
		if e != nil || out.Insight == nil || out.Insight.Indexes[0].Reused != i || len(out.Insight.Relations) == 0 {
			t.Fatalf("%v %+v", e, out.Insight)
		}
		req.Question = "Call"
	}
	req.SDK.Deny = map[string][]string{"demo": {"test.go"}}
	req.SDK.Analyzer = sdkFunc(func(ctx context.Context, repo resource.Repo, task sdk.Task, emit func(sdk.Event)) (sdk.Report, error) {
		if len(task.Graph.Query(nil, 8)) != 0 {
			t.Fatal("reused denied file")
		}
		return sdk.Report{}, resource.ErrDenied
	})
	out, e := Analyze(context.Background(), req)
	if e == nil || out.Insight != nil {
		t.Fatal("exposed unsuccessful analysis")
	}
}

func TestEvidenceReviewPropagates(t *testing.T) {
	req := sdkFixture(t)
	req.SDK.Analyzer = sdkFunc(func(_ context.Context, repo resource.Repo, _ sdk.Task, _ func(sdk.Event)) (sdk.Report, error) {
		result := sdkSample(repo)
		if repo.ID == "api" {
			result.Findings[0].Text = "n <= 0 时返回 false"
		}
		return result, nil
	})
	out, err := Analyze(context.Background(), req)
	if err != nil || out.Insight == nil || len(out.Unknowns) == 0 || !out.ReviewRequired {
		t.Fatal("missing review", err)
	}
	for _, check := range out.Insight.Checks {
		if check.Repo == "api" && check.Code == "predicate" && check.State == "blocked" && check.Evidence != "" {
			return
		}
	}
	t.Fatal("missing evidence-scoped blocker", out.Insight.Checks)
}

func TestParseFailureRequiresReread(t *testing.T) {
	for _, test := range []struct {
		body     string
		degraded bool
	}{
		{"package p\nfunc Ok() {}", false},
		{"package p\nfunc Broken(", true},
	} {
		x := newIndex(resource.Repo{ID: "sample", URL: "local", Commit: "v1"})
		x.original = map[string]string{"input.go": test.body}
		x.addFile("input.go", test.body)
		if err := x.prepare(context.Background(), AnalysisRequest{}); err != nil {
			t.Fatal(err)
		}
		view := explain(Request{Repos: []resource.Repo{x.repo}}, map[string]*index{x.repo.ID: x})
		if (view.Indexes[0].Partial > 0) != test.degraded || (len(view.Checks) > 0) != test.degraded {
			t.Fatalf("%+v", view)
		}
	}
}

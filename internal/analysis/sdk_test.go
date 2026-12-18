package analysis

import (
	"codeatlas/internal/resource"
	"codeatlas/internal/sdk"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type sdkFunc func(context.Context, resource.Repo, sdk.Task, func(sdk.Event)) (sdk.Report, error)

func (f sdkFunc) Analyze(c context.Context, r resource.Repo, in sdk.Task, emit func(sdk.Event)) (sdk.Report, error) {
	return f(c, r, in, emit)
}

func sdkFixture(t *testing.T) Request {
	a := checkout(t, "app", "index.ts", `function lookup(n: number) {
 const row = axios.post("https://internal/inspect",n)
 if (row == null) { throw new Error("missing") }
 return row
}`)
	b := checkout(t, "api", "server.py", `@app.post("/inspect")
def inspect(n):
    if n < 0:
        raise ValueError()
    return n`)
	c := checkout(t, "other", "other.py", `def unrelated():
    return 0`)
	return Request{Entry: a.ID, Repos: []resource.Repo{a, b, c}, Question: "分析输入及异常处理", Hints: []string{"lookup"}, Inputs: map[string]string{"n": "0"}, MaxTasks: 4, SDK: &SDKOptions{MaxCost: 0.35, MaxTaskCost: 0.20, MaxTools: 16}}
}

func sdkSample(r resource.Repo) sdk.Report {
	file := "index.ts"
	if r.ID == "api" {
		file = "server.py"
	}
	raw, _ := os.ReadFile(filepath.Join(r.Dir, file))
	cost := 0.12
	return sdk.Report{Calls: 1, Bytes: 60, Tokens: 120, Cost: &cost, Turns: 2, Sources: map[string]sdk.Receipt{"r1": {File: file, Start: 1, End: 5, Hash: readDigest("r1", file, 1, strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n"))}}, Findings: []sdk.Finding{{Text: "已检查 n 值与异常处理", Refs: []string{"r1"}}}}
}

func TestSDKDispatch(t *testing.T) {
	req := sdkFixture(t)
	for _, start := range []string{"app", "api"} {
		req.Entry = start
		var calls []string
		var stages []string
		req.Progress = func(p TaskReport) error {
			stages = append(stages, p.Stage)
			if strings.Contains(p.Operation, "payload") {
				t.Fatal("raw communication leaked", p)
			}
			return nil
		}
		req.SDK.Analyzer = sdkFunc(func(ctx context.Context, r resource.Repo, in sdk.Task, emit func(sdk.Event)) (sdk.Report, error) {
			if in.Question != req.Question || in.Inputs["n"] != "0" || in.MaxCost <= 0 || in.MaxCost > 0.20 {
				t.Fatal(in)
			}
			if len(calls) == 0 && in.Context != "" {
				t.Fatal("first task must not inherit context", in)
			}
			if len(calls) == 1 && (!strings.Contains(in.Context, "HTTP POST /inspect") || !strings.Contains(in.Context, "已检查 n") || !strings.Contains(in.Context, "r1") || len(in.Hints) == 0) {
				t.Fatal("missing parent context", in)
			}
			calls = append(calls, r.ID)
			emit(sdk.Event{Action: "read", Calls: 1, Bytes: 60})
			emit(sdk.Event{Action: "payload"})
			report := sdkSample(r)
			report.DiscoveredTargets = []string{"other", "not-in-scope"}
			return report, nil
		})
		out, err := Analyze(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		validate(t, out)
		if len(calls) != 2 || calls[0] != start || slices.Contains(calls, "other") || len(out.TaskReports) != 2 || !out.ReviewRequired || len(out.Unknowns) != 0 || out.Metrics.Tokens == nil || *out.Metrics.Tokens != 240 || out.Metrics.Cost == nil || *out.Metrics.Cost != 0.24 {
			t.Fatal(calls, out.Metrics, out.Unknowns)
		}
		if !slices.Contains(stages, "queued") || !slices.Contains(stages, "verifying") || stages[len(stages)-1] != "done" {
			t.Fatal(stages)
		}
		last := out.Evidence[len(out.Evidence)-1]
		if len(last.Links) != 2 || !strings.Contains(last.Links[1].Detail, "返回候选") || last.Links[1].To != last.Links[0].From || len(last.Sources) != 2 || strings.Contains(last.Detail, "已检查 n") {
			t.Fatal(last)
		}
		for _, src := range out.Sources {
			if len(src.Steps) != 1 || src.Steps[0].ReadID != "r1" || len(src.Steps[0].Digest) != 64 {
				t.Fatal(src)
			}
			if src.Repo == "app" && !strings.HasPrefix(last.Links[0].From, src.ID+"/") {
				t.Fatal("reversed protocol", last)
			}
		}
	}
}

func TestSDKFailureBoundaries(t *testing.T) {
	req := sdkFixture(t)
	for _, tc := range []struct {
		name, code string
		mutate     func(*sdk.Report)
	}{
		{"missing receipt", "invalid_output", func(r *sdk.Report) { r.Findings[0].Refs = []string{"R99"} }},
		{"unsafe path", "invalid_output", func(r *sdk.Report) { s := r.Sources["r1"]; s.File = "../x"; r.Sources["r1"] = s }},
		{"unverified digest", "invalid_output", func(r *sdk.Report) { s := r.Sources["r1"]; s.Hash = ""; r.Sources["r1"] = s }},
		{"well-formed forged digest", "invalid_output", func(r *sdk.Report) { s := r.Sources["r1"]; s.Hash = strings.Repeat("f", 64); r.Sources["r1"] = s }},
		{"invalid range", "invalid_output", func(r *sdk.Report) { s := r.Sources["r1"]; s.End = 6; r.Sources["r1"] = s }},
		{"tool ceiling", "budget", func(r *sdk.Report) { r.Calls = 17 }},
		{"cost ceiling", "budget", func(r *sdk.Report) { *r.Cost = 0.25 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req.SDK.Analyzer = sdkFunc(func(_ context.Context, r resource.Repo, _ sdk.Task, _ func(sdk.Event)) (sdk.Report, error) {
				out := sdkSample(r)
				tc.mutate(&out)
				return out, nil
			})
			out, err := Analyze(context.Background(), req)
			if err == nil || len(out.Rows) > 0 || len(out.Sources) > 0 || len(out.TaskReports) != 1 || out.TaskReports[0].Code != tc.code {
				t.Fatal(err, out)
			}
		})
	}
	req.SDK.Analyzer = sdkFunc(func(_ context.Context, r resource.Repo, _ sdk.Task, _ func(sdk.Event)) (sdk.Report, error) {
		return sdkSample(r), nil
	})
	req.MaxTasks = 1
	out, err := Analyze(context.Background(), req)
	if err == nil || len(out.Rows) > 0 || len(out.TaskReports) != 2 || out.TaskReports[1].Stage != "blocked" {
		t.Fatal(err, out)
	}
}

func TestSDKCancellationAndRevocation(t *testing.T) {
	req := sdkFixture(t)
	for _, revoke := range []bool{true, false} {
		allow := true
		ctx, cancel := context.WithCancel(resource.WithPermission(context.Background(), func(string) bool { return allow }))
		req.SDK.Analyzer = sdkFunc(func(_ context.Context, r resource.Repo, _ sdk.Task, emit func(sdk.Event)) (sdk.Report, error) {
			if revoke {
				allow = false
			} else {
				cancel()
			}
			emit(sdk.Event{Action: "read"})
			return sdkSample(r), nil
		})
		out, err := Analyze(ctx, req)
		cancel()
		if len(out.Sources) != 0 || revoke && !errors.Is(err, resource.ErrDenied) || !revoke && !errors.Is(err, context.Canceled) {
			t.Fatal(err, out)
		}
	}
}

func TestSDKScopeAppliedToEvidenceAndDispatch(t *testing.T) {
	req := sdkFixture(t)
	req.SDK.Analyzer = sdkFunc(func(_ context.Context, r resource.Repo, _ sdk.Task, _ func(sdk.Event)) (sdk.Report, error) {
		return sdkSample(r), nil
	})
	req.SDK.Deny = map[string][]string{"api": {"server.py"}}
	out, err := Analyze(context.Background(), req)
	if err != nil || len(out.TaskReports) != 1 || out.TaskReports[0].Repo != "app" {
		t.Fatal("unauthorized destination indexed", err, out.TaskReports)
	}
	req.SDK.Allow = map[string][]string{"app": {"src/"}}
	out, err = Analyze(context.Background(), req)
	if err == nil || len(out.Rows) > 0 || len(out.Sources) > 0 {
		t.Fatal("unauthorized receipt was accepted", out)
	}
}

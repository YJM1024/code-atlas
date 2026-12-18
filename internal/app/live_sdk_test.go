package app

import (
	"codeatlas/internal/analysis"
	"codeatlas/internal/resource"
	"codeatlas/internal/sdk"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Opt-in only. Never use an operator's repositories or existing Atlas data.
// With the flag set this runs a billable two-repository analysis against generated code.
func TestLiveSDKCandidate(t *testing.T) {
	if os.Getenv("ATLAS_LIVE_SDK_TRIAL") != "1" {
		t.Skip("explicit live trial not enabled")
	}
	key := os.Getenv("OPENAI_API_KEY")
	python := os.Getenv("ATLAS_SDK_TEST_PYTHON")
	if key == "" || !filepath.IsAbs(python) {
		t.Fatal("missing live trial configuration")
	}
	t.Setenv("OPENAI_API_KEY", "")
	worker, e := filepath.Abs("../../scripts/sdk/worker.py")
	if e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	t.Setenv("ATLAS_MIRRORS", root)
	env := Environment{ID: "isolated", Name: "isolated", Repos: []resource.Repo{
		sdkMirror(t, root, "frontend", "numbers.ts", "function submit(n: number) {\n const answer = axios.post('/triple',n)\n return answer\n}\n"),
		sdkMirror(t, root, "backend", "numbers.py", "@app.post('/triple')\ndef triple(n):\n    if n < 0:\n        return -1\n    return n * 3\n"),
	}}
	t.Setenv("OPENAI_API_KEY", key)
	client := &sdk.Client{Worker: worker, Python: python, MaxTools: 16, MaxBytes: 48000, MaxCost: .15}
	api := APIs{SDK: &analysis.SDKOptions{Analyzer: client, MaxCost: .3, MaxTaskCost: .15, MaxTools: 16},
		Acquire: resource.Acquire, Release: resource.Release, Changes: resource.Changes, Analyze: analysis.Analyze}
	store, err := Open(filepath.Join(t.TempDir(), "data"), api)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	must(t, store, Action{Op: "environment", Env: &env})
	d := Design{Question: "submit 如何把数值交给另一个服务？分别说明负数和非负数的静态返回值，保留无法确认的部分。", Entry: env.Repos[0].ID, Hints: []string{"submit"}, MaxTasks: 3}
	must(t, store, Action{Op: "create", Name: "isolated", EnvID: env.ID, Design: &d})
	advance(t, store, 4)
	must(t, store, Action{Op: "run"})
	until := time.Now().Add(4 * time.Minute)
	for time.Now().Before(until) {
		state := store.State(0)
		s := state.Scenarios[0]
		if s.Run.Status == "failed" {
			t.Fatalf("failed: %s", s.Run.Message)
		}
		if s.Stage == 6 {
			f := s.fact(s.Candidate)
			if f == nil || f.Result.Metrics.Cost == nil || f.Result.Metrics.Tokens == nil {
				t.Fatal("missing candidate or meter")
			}
			links := 0
			for _, ev := range f.Result.Evidence {
				links += len(ev.Links)
			}
			t.Logf("stage=%d tasks=%d sources=%d evidence=%d links=%d review=%d issues=%d tokens=%d usd=%.7f", s.Stage, len(f.Run.TaskReports), len(f.Result.Sources), len(f.Result.Evidence), links, len(f.ReviewItems), len(f.Issues), *f.Result.Metrics.Tokens, *f.Result.Metrics.Cost)
			if len(f.Run.TaskReports) != 2 || len(f.Result.Sources) != 2 || links == 0 || !f.Result.ReviewRequired || len(f.ReviewItems) == 0 {
				t.Fatal("incomplete review chain")
			}
			if s.Baseline != "" {
				t.Fatal("candidate was published")
			}
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("live candidate timed out")
}

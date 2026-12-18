package app

import (
	"codeatlas/internal/analysis"
	"codeatlas/internal/resource"
	"codeatlas/internal/sdk"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSDKRunProgressAndRetry(t *testing.T) {
	api := fake()
	api.StaticBuild = "stale-cache-key"
	api.SDK = &analysis.SDKOptions{MaxCost: 0.5, MaxTaskCost: 0.2}
	var n atomic.Int32
	api.Analyze = func(ctx context.Context, request analysis.Request) (analysis.Result, error) {
		attempt := n.Add(1)
		if request.SDK == nil || request.Progress == nil || request.QuestionID != "q1" {
			return analysis.Result{}, errors.New("missing SDK configuration")
		}
		expected := []float64{0.5, 0.3, 0.2}
		if math.Abs(request.SDK.MaxCost-expected[attempt-1]) > 1e-8 {
			return analysis.Result{}, errors.New("failed attempt cost not applied")
		}
		p := analysis.TaskReport{ID: "q1-t1", QuestionID: request.QuestionID, Stage: "running", Operation: "read", Calls: 1, MaxCalls: 16, Repo: request.Entry, BudgetUSD: 0.2}
		if err := request.Progress(p); err != nil {
			return analysis.Result{}, err
		}
		if attempt == 1 {
			<-ctx.Done()
			return analysis.Result{}, ctx.Err()
		}
		cost := 0.1
		p.Cost = &cost
		if attempt == 2 {
			p.Code = "provider"
			p.Stage = "failed"
			if err := request.Progress(p); err != nil {
				return analysis.Result{}, err
			}
			return analysis.Result{}, errors.New("provider")
		}
		p.Stage = "done"
		if err := request.Progress(p); err != nil {
			return analysis.Result{}, err
		}
		result, err := fake().Analyze(ctx, request)
		result.TaskReports = []analysis.TaskReport{p}
		result.ReviewRequired = true
		return result, err
	}
	store := startTest(t, api)
	create(t, store)
	advance(t, store, 4)
	must(t, store, Action{Op: "run"})
	st := await(t, store, func(s State) bool { return len(s.Scenarios[0].Run.TaskReports) > 0 })
	if st.AnalysisMode != "sdk" || store.api.StaticBuild != "" || st.Scenarios[0].Run.TaskReports[0].Operation != "read" {
		t.Fatal("SDK mode/observation missing")
	}
	must(t, store, Action{Op: "pause"})
	must(t, store, Action{Op: "resume"})
	await(t, store, func(s State) bool { return s.Scenarios[0].Run.Status == "failed" })
	must(t, store, Action{Op: "retry"})
	fact := candidate(t, store)
	if len(fact.ReviewItems) == 0 || fact.Conclusions[0].InputKey != "" || len(fact.Issues) > 0 || fact.Run.TaskReports[0].Stage != "done" {
		t.Fatal(fact.Issues, fact.ReviewItems)
	}
	sc := store.State(0).Scenarios[0]
	if len(sc.Attempts) != 2 || sc.Attempts[0].TaskReports[0].Stage != "cancelled" || sc.Attempts[1].TaskReports[0].Stage != "failed" || sc.Run.Attempt != 3 {
		t.Fatal(sc.Attempts)
	}
	hidden := must(t, store, Action{Op: "deny", Target: design().Entry}).State.Scenarios[0]
	if len(hidden.Run.TaskReports) > 0 || len(hidden.Attempts[1].TaskReports) > 0 || len(hidden.Facts[0].Run.TaskReports) > 0 {
		t.Fatal("revoked reports exposed")
	}
}

func sdkMirror(t *testing.T, root, name, file, body string) resource.Repo {
	t.Helper()
	dir := t.TempDir()
	url := "https://github.com/fixtures/" + name
	mirror := filepath.Join(root, name)
	git := func(cwd string, args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", cwd}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(err, string(raw))
		}
		return strings.TrimSpace(string(raw))
	}
	git(dir, "init", "--quiet")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, file)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	git(dir, "add", file)
	git(dir, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--quiet", "-m", "fixture")
	git(dir, "clone", "--bare", dir, mirror)
	git(mirror, "remote", "set-url", "origin", url)
	return resource.Repo{ID: "test/" + name, Ref: git(dir, "rev-parse", "HEAD"), URL: url}
}

// Exercises real checkout, subprocess, SDK transport, read receipts, workflow,
// review, and replay. The test worker uses only stdin/stdout and no network.
func TestSDKWorkerWorkflow(t *testing.T) {
	python := os.Getenv("ATLAS_SDK_TEST_PYTHON")
	rich := python != ""
	if !rich {
		var err error
		python, err = exec.LookPath("python3")
		if err != nil {
			t.Skip("Python unavailable")
		}
	}
	root := t.TempDir()
	t.Setenv("ATLAS_MIRRORS", root)
	t.Setenv("OPENAI_API_KEY", "unused-fake-test-value")
	worker := filepath.Join(root, "fixture.py")
	if rich {
		src, err := os.ReadFile("../../scripts/sdk/syntax.py")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "syntax.py"), src, 0600); err != nil {
			t.Fatal(err)
		}
	}
	const script = `import json,sys
goal=json.loads(input())["goal"]
def ask(**payload):
    print(json.dumps(payload),flush=True)
    return json.loads(input())
ask(kind="permit")
ask(kind="usage",model="gpt-6.2-sol",usage={"input":200,"output":130})
file="front.ts" if goal["repo"]=="test/client" else "api.py"
if file=="api.py":
    assert "HTTP POST /probe" in goal["task"]["context"]
reply=ask(kind="tool",tool={"action":"read","file":file,"start":1,"end":10})
assert "probe" in reply["body"]
print(json.dumps({"kind":"answer","answer":{"findings":[{"text":"本次核实静态入口","refs":["r1"]}],"externalCalls":[],"configurationRefs":[],"discoveredTargets":[],"unresolvedItems":[]}}),flush=True)
`
	if err := os.WriteFile(worker, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	client := &sdk.Client{Worker: worker, Python: python, TextOnly: !rich, MaxTools: 16, MaxCost: 0.20}
	store := startTest(t, APIs{SDK: &analysis.SDKOptions{Analyzer: client, MaxCost: .4, MaxTaskCost: .2, MaxTools: 16}, Acquire: resource.Acquire, Release: resource.Release, Changes: resource.Changes, Analyze: analysis.Analyze})
	env := Environment{ID: "worker", Name: "worker", Repos: []resource.Repo{
		sdkMirror(t, root, "client", "front.ts", "function probe(v:number) {return axios.post('/probe',v)}\n"),
		sdkMirror(t, root, "server", "api.py", "@app.post('/probe')\ndef check(v):\n    return v\n"),
	}}
	must(t, store, Action{Op: "environment", Env: &env})
	d := Design{Question: "追踪 probe", Entry: env.Repos[0].ID, Hints: []string{"probe"}, MaxTasks: 3}
	must(t, store, Action{Op: "create", Name: "local", EnvID: env.ID, Design: &d})
	fact := produce(t, store)
	if len(fact.Issues) > 0 || len(fact.ReviewItems) == 0 || len(fact.Run.TaskReports) != 2 || len(fact.Result.Sources) != 2 || fact.Result.Metrics.Tokens == nil || *fact.Result.Metrics.Tokens != 660 {
		t.Fatal(fact.Issues, fact.Run.TaskReports, fact.Result.Metrics)
	}
	if fact.Result.Metrics.Cost == nil || math.Abs(*fact.Result.Metrics.Cost-0.0034) > 1e-9 {
		t.Fatal("cost was not aggregated")
	}
	if raw, _ := json.Marshal(fact); strings.Contains(string(raw), "return axios") || strings.Contains(string(raw), root) || strings.Contains(string(raw), "unused-fake") {
		t.Fatal("worker raw input leaked")
	}
}

func TestSDKWorkerTimeout(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python unavailable")
	}
	root := t.TempDir()
	t.Setenv("ATLAS_MIRRORS", root)
	t.Setenv("OPENAI_API_KEY", "unused-fake-test-value")
	worker := filepath.Join(root, "silent.py")
	if err := os.WriteFile(worker, []byte("import time\ninput()\nprint('{\"kind\":\"permit\"}', flush=True)\ninput()\ntime.sleep(30)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	repo := sdkMirror(t, root, "timeout", "main.go", "package demo\n")
	ctx := context.Background()
	repos, err := resource.Acquire(ctx, t.TempDir(), []resource.Repo{repo})
	if err != nil {
		t.Fatal(err)
	}
	defer resource.Release(repos)
	client := &sdk.Client{Worker: worker, Python: python, TextOnly: true, Seconds: 1}
	r, err := client.Analyze(ctx, repos[0], sdk.Task{Question: "检查入口"}, nil)
	if sdk.Code(err) != "timeout" || r.Cost != nil || len(r.Sources)+len(r.Findings) != 0 {
		t.Fatalf("timed out worker returned usable results or a known cost: %+v %v", r, err)
	}
}

func TestSDKUnindexedEvidence(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ATLAS_MIRRORS", root)
	t.Setenv("OPENAI_API_KEY", "unused-fake-test-value")
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python unavailable")
	}
	worker := filepath.Join(root, "fixture.py")
	const script = `import json
cfg=json.loads(input())
for message in [{"kind":"permit"},{"kind":"usage","model":"gpt-6.2-sol","usage":{"input":200,"output":130}},{"kind":"tool","tool":{"action":"read","file":"tests/check.kt","start":1,"end":2}}]:
    print(json.dumps(message),flush=True)
    result=json.loads(input())
assert "fun sample" in result["body"]
print(json.dumps({"kind":"answer","answer":{"findings":[{"text":"函数包含指定判断","refs":["r1"]}],"externalCalls":[],"configurationRefs":[],"discoveredTargets":[],"unresolvedItems":[]}}),flush=True)
`
	if err := os.WriteFile(worker, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	client := &sdk.Client{Worker: worker, Python: python, TextOnly: true, MaxTools: 16, MaxCost: 0.2}
	store := startTest(t, APIs{SDK: &analysis.SDKOptions{Analyzer: client, MaxCost: .4, MaxTaskCost: .2, MaxTools: 16}, Acquire: resource.Acquire, Release: resource.Release, Changes: resource.Changes, Analyze: analysis.Analyze})
	env := Environment{ID: "evidence", Name: "evidence", Repos: []resource.Repo{sdkMirror(t, root, "kt", "tests/check.kt", "fun sample(value: Int): Boolean {\n return value > 2 }\n")}}
	must(t, store, Action{Op: "environment", Env: &env})
	d := Design{Question: "检查函数", Entry: env.Repos[0].ID, Hints: []string{"sample"}, MaxTasks: 1}
	must(t, store, Action{Op: "create", Name: "local", EnvID: env.ID, Design: &d})
	fact := produce(t, store)
	if len(fact.Issues) > 0 || len(fact.Result.Sources) != 1 || fact.Result.Sources[0].Steps[0].File != "tests/check.kt" || fact.Result.Sources[0].Steps[0].End != 2 || fact.Result.Metrics.Files != 0 {
		t.Fatal(fact.Issues, fact.Result)
	}
}

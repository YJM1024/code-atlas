package app

import (
	"codeatlas/internal/analysis"
	"codeatlas/internal/resource"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Use private clones. The first HEAD and the config move while the second
// repository is unavailable and the service is stopped.
func TestPartialAcquisitionAcrossRestart(t *testing.T) {
	original := os.Getenv("ATLAS_MIRRORS")
	if original == "" {
		t.Skip("requires public checkouts")
	}
	root := t.TempDir()
	t.Setenv("ATLAS_MIRRORS", root)
	t.Setenv("ATLAS_INPUTS", root)
	env := Sample()
	env.Revision = 0
	env.Catalog = true
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	copyRepo := func(repo resource.Repo) {
		name := filepath.Base(repo.ID)
		dir := filepath.Join(root, name)
		git("clone", "--no-checkout", "--local", "--no-hardlinks", filepath.Join(original, name), dir)
		git("-C", dir, "remote", "set-url", "origin", repo.URL)
	}
	copyRepo(env.Repos[0])
	update := func(commit, config string) {
		git("-C", filepath.Join(root, "orders"), "update-ref", "--no-deref", "HEAD", commit)
		if err := os.WriteFile(filepath.Join(root, "sockshop.json"), []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const prior = "fa64bbeae71d67906aa23ce634a88cb508dd154c"
	update(prior, `{"inputs":{"limit":"50"},"services":[{"service_id":"payment","repository_id":"gh/payment"}]}`)
	env.Repos[0].Ref = "HEAD"
	data := filepath.Join(root, "workspace")
	api := APIs{Acquire: resource.Acquire, Release: resource.Release, Changes: resource.Changes, Analyze: analysis.Analyze}
	open := func() *Store {
		s, err := Open(data, api)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	must(t, s, Action{Op: "environment", Env: &env})
	create(t, s)
	advance(t, s, 4)
	id := must(t, s, Action{Op: "run"}).ID
	first := await(t, s, func(st State) bool { return st.Scenarios[0].Run.Status != "running" }).Scenarios[0].Run
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if first.Status != "failed" || !strings.Contains(first.Message, "gh/payment") || first.Env.Repos[0].Commit != prior || first.Env.InputDigest == "" {
		t.Fatalf("未固定部分输入 %s %+v", first.Message, first.Env)
	}
	update(Sample().Repos[0].Ref, `{"inputs":{"limit":"90"},"services":[]}`)
	for _, repo := range env.Repos[1:] {
		copyRepo(repo)
	}
	s = open()
	defer s.Close()
	must(t, s, Action{Op: "retry"})
	f := candidate(t, s)
	if f.Run.ID != id || f.Run.Attempt != 2 || f.Env.Repos[0].Commit != prior || f.Env.InputDigest != first.Env.InputDigest || len(f.Env.Services) != 1 || f.Env.Inputs["limit"] != "50" {
		t.Fatal("同运行重试更换了提交、配置或目录")
	}
	sc := s.State(0).Scenarios[0]
	if _, err := s.Apply(context.Background(), Action{Op: "approve", Scenario: sc.ID, Revision: sc.Revision, RequestID: "obsolete", Digest: f.Digest}, "web", true); err == nil {
		t.Fatal("过时输入获批")
	}
	t.Log("首次 orders 已固定，payment 不可用。重启后 HEAD、配置与目录变化，尝试 2 仍锁定旧输入，过时审批被拒绝。")
}

func TestPauseMonitoredAnalysis(t *testing.T) {
	api := fake()
	var calls atomic.Int32
	api.Changes = func(context.Context, string, []resource.Repo, []resource.Repo) ([]string, error) {
		return []string{"源码变化"}, nil
	}
	api.Analyze = func(ctx context.Context, r analysis.Request) (analysis.Result, error) {
		if calls.Add(1) == 1 {
			return fake().Analyze(ctx, r)
		}
		<-ctx.Done()
		return analysis.Result{}, ctx.Err()
	}
	dir := filepath.Join(t.TempDir(), "monitored")
	s, err := Open(dir, api)
	if err != nil {
		t.Fatal(err)
	}
	create(t, s)
	f := produce(t, s)
	must(t, s, Action{Op: "approve", Digest: f.Digest})
	cid := must(t, s, Action{Op: "check"}).ID
	st := await(t, s, func(st State) bool { return st.check(cid).Status == "analyzing" })
	run := st.check(cid).Run
	if st = must(t, s, Action{Op: "pause"}).State; st.check(cid).Status != "paused" {
		t.Fatal(st.check(cid))
	}
	must(t, s, Action{Op: "resume"})
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir, fake())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.State(0).check(cid).Status != "paused" {
		t.Fatal("检查未反映中断状态")
	}
	must(t, s, Action{Op: "resume"})
	next := candidate(t, s)
	if next.Run.ID != run || next.Run.Attempt != 3 || next.Base != f.ID || s.State(0).check(cid).Status != "review" {
		t.Fatal("恢复后关联不正确")
	}
}

func TestActualConfigChange(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ATLAS_INPUTS", root)
	set := func(body string) {
		if err := os.WriteFile(filepath.Join(root, "sockshop.json"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	set(`{"inputs":{"limit":"50"},"services":[]}`)
	s := publicStore(t)
	create(t, s)
	f := produce(t, s)
	if len(f.Issues) != 0 {
		t.Fatal(f.Issues, f.Result.Unknowns)
	}
	must(t, s, Action{Op: "approve", Digest: f.Digest})
	set(`{"inputs":{"limit":"90"},"services":[]}`)
	cid := must(t, s, Action{Op: "check"}).ID
	st := await(t, s, func(st State) bool { return st.check(cid).Status == "review" || st.check(cid).Status == "failed" })
	sc := st.Scenarios[0]
	c := st.check(cid)
	if c.Status != "review" || c.Run == "" || sc.Baseline != f.ID || len(c.Changes) == 0 {
		t.Fatalf("%+v", c)
	}
	next := sc.fact(c.Fact)
	if len(next.Issues) != 0 || f.Env.Inputs["limit"] != "50" || next.Env.Inputs["limit"] != "90" {
		t.Fatal(next.Issues)
	}
	if next.Env.InputDigest == f.Env.InputDigest || next.Run.ID == f.Run.ID || next.Design.Question != f.Design.Question {
		t.Fatal("环境变化未使用新输入生成独立候选")
	}
}
func TestMovingRefRequiresNewAnalysis(t *testing.T) {
	api := fake()
	acquire := api.Acquire
	current := Sample().Repos[0].Ref
	api.Acquire = func(ctx context.Context, root string, repos []resource.Repo) ([]resource.Repo, error) {
		rs, err := acquire(ctx, root, repos)
		for i := range rs {
			if rs[i].Ref == "main" {
				rs[i].Commit = current
			}
		}
		return rs, err
	}
	s := startTest(t, api)
	env := Sample()
	env.Repos[0].Ref = "main"
	must(t, s, Action{Op: "environment", Env: &env})
	create(t, s)
	f := produce(t, s)
	st := s.State(0).Scenarios[0]
	act := Action{Op: "approve", Scenario: st.ID, Revision: st.Revision, RequestID: "moving", Digest: f.Digest}
	current = strings.Repeat("c", 40)
	if _, err := s.Apply(context.Background(), act, "cli", true); err == nil || !strings.Contains(err.Error(), "目标已移动") {
		t.Fatalf("旧目标批准 %v", err)
	}
	if s.State(0).Scenarios[0].Baseline != "" {
		t.Fatal("生效基线错误")
	}
	must(t, s, Action{Op: "rollback", Stage: 5, Reason: "重新分析已移动的分支"})
	next := candidate(t, s)
	must(t, s, Action{Op: "approve", Digest: next.Digest})
}

func publicStore(t *testing.T) *Store {
	t.Helper()
	if os.Getenv("ATLAS_MIRRORS") == "" {
		t.Skip("requires public checkouts")
	}
	s := startTest(t, APIs{Acquire: resource.Acquire, Release: resource.Release, Changes: resource.Changes, Analyze: analysis.Analyze})
	env := Sample()
	for _, v := range [][2]string{{"users", "64ec6f0af6e9269e7cc55b284a906d80555b61be"}, {"carts", "313b94aec6c6a5cf955208b3b810a911ad2764e6"}} {
		env.Repos = append(env.Repos, resource.Repo{ID: "gh/" + v[0], URL: "https://github.com/helidon-sockshop/" + v[0], Ref: v[1]})
	}
	must(t, s, Action{Op: "environment", Env: &env})
	return s
}

func TestRealEvidenceFailures(t *testing.T) {
	s := publicStore(t)
	create(t, s)
	f := produce(t, s)
	if len(f.Issues) != 0 {
		t.Fatal(f.Issues, f.Result.Unknowns)
	}
	for _, tc := range []struct {
		name, problem string
		alter         func(*analysis.Result)
	}{
		{"来源冒充证据", "不可直接引用", func(r *analysis.Result) { r.Columns[0].Evidence = []string{r.Sources[0].ID} }},
		{"悬空步骤", "连接不在", func(r *analysis.Result) {
			r.Evidence[0].Links = []analysis.Link{{From: "absent/step1", To: "absent/step2", Detail: "不存在的关系"}}
		}},
		{"虚构时间", "来源提交时间", func(r *analysis.Result) { r.Sources[0].Time = "2099-12-15T10:00:00Z" }},
		{"假定落库", "分析快照", func(r *analysis.Result) { r.Summary = "已实际配送和落库" }},
		{"空白值", "缺少值", func(r *analysis.Result) { r.Rows[0].Cells[r.Columns[0].ID] = "" }},
		{"未绑定引用", "概述必须", func(r *analysis.Result) { r.SummaryEvidence = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := clone(*f)
			tc.alter(&bad.Result)
			if tc.problem != "分析快照" {
				bad.Conclusions[0].Result = bad.Result
			}
			assignVersions(&bad, nil)
			if issues := validateFact(bad, nil); !strings.Contains(strings.Join(issues, " "), tc.problem) {
				t.Fatal(issues)
			}
		})
	}
}
func TestRESTThroughWorkflow(t *testing.T) {
	s := publicStore(t)
	env := s.State(0).Envs[0]
	d := Design{Question: "HTTP 路由与调用方列表", Hints: []string{"getAddress"}, Entry: "gh/users", Group: "协议/接口", MaxTasks: 12}
	must(t, s, Action{Op: "create", EnvID: env.ID, Name: "接口", Design: &d})
	f := produce(t, s)
	t.Log(f.Result.Summary, f.Result.Metrics)
	if len(f.Result.Tasks) < 2 || len(f.Result.Rows) == 0 || !strings.Contains(hashableText(f.Result.Evidence), "GET") {
		t.Fatal("跨仓 HTTP 路径缺失", f.Issues)
	}
	if len(f.Result.Unknowns) > 0 {
		if len(f.Issues) == 0 {
			t.Fatal("覆盖不完整仍放行")
		}
		sc := s.State(0).Scenarios[0]
		if _, err := s.Apply(context.Background(), Action{Op: "approve", Scenario: sc.ID, Revision: sc.Revision, RequestID: "partial", Digest: f.Digest}, "web", true); err == nil {
			t.Fatal("未解路径获得发布")
		}
		return
	}
	must(t, s, Action{Op: "approve", Digest: f.Digest})
}

package app

import (
	"bytes"
	"codeatlas/internal/analysis"
	"codeatlas/internal/resource"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func design() Design {
	return Design{Question: "拒绝的支付如何处理", Entry: "gh/payment", Hints: []string{"authorize"}, Group: "购物/支付", MaxTasks: 12}
}
func fake() APIs {
	return APIs{
		Acquire: func(ctx context.Context, _ string, rs []resource.Repo) ([]resource.Repo, error) {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			for i := range rs {
				rs[i].Commit = rs[i].Ref
				rs[i].Time = "2021-07-02T20:20:59Z"
			}
			return rs, nil
		},
		Release: func([]resource.Repo) {},
		Changes: func(context.Context, string, []resource.Repo, []resource.Repo) ([]string, error) { return nil, nil },
		Analyze: func(ctx context.Context, in analysis.Request) (analysis.Result, error) {
			repo := in.Repos[0]
			return analysis.Result{Summary: "仅测试合成流程", SummaryEvidence: "E1", Engine: "test", Columns: []analysis.Column{{ID: "amount", Title: "金额", Evidence: []string{"E1"}}}, Rows: []analysis.Row{{ID: "row-1", Cells: map[string]string{"amount": "80"}}}, Evidence: []analysis.Evidence{{ID: "E1", Title: "条件", Detail: "金额条件", Sources: []string{"S1"}}}, Sources: []analysis.Source{{ID: "S1", Entry: "authorize", URL: repo.URL, Repo: repo.ID, Commit: repo.Commit, Time: repo.Time, Steps: []analysis.Step{{ID: "1", File: "main.go", Line: 1, End: 2, Kind: "return", Detail: "影响出口"}}}}}, nil
		},
	}
}
func startTest(t *testing.T, api APIs) *Store {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "workspace")
	s, err := Open(dir, api)
	if err != nil {
		t.Fatal(err)
	}
	seed(t, s)
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}
func must(t *testing.T, s *Store, a Action) Reply {
	t.Helper()
	st := s.State(0)
	if len(st.Scenarios) > 0 && a.Scenario == "" {
		a.Scenario = st.Scenarios[0].ID
		a.Revision = st.Scenarios[0].Revision
	}
	if a.RequestID == "" {
		a.RequestID = id("client-")
	}
	out, err := s.Apply(context.Background(), a, "web", true)
	if err != nil {
		t.Fatalf("%s: %v", a.Op, err)
	}
	return out
}
func seed(t *testing.T, s *Store) {
	t.Helper()
	st := s.State(0)
	if st.env("sockshop") == nil {
		e := Sample()
		e.Revision = 0
		must(t, s, Action{Op: "environment", Env: &e})
	}
}
func create(t *testing.T, s *Store) {
	seed(t, s)
	t.Helper()
	d := design()
	must(t, s, Action{Op: "create", EnvID: "sockshop", Name: "限额", Design: &d})
}
func advance(t *testing.T, s *Store, step int) {
	t.Helper()
	for s.State(0).Scenarios[0].Stage < step {
		must(t, s, Action{Op: "advance"})
	}
}
func await(t *testing.T, s *Store, cond func(State) bool) State {
	t.Helper()
	for i := 0; i < 3000; i++ {
		st := s.State(0)
		if cond(st) {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	b, _ := json.Marshal(s.State(0))
	t.Fatalf("未到达期望状态: %.1200s", b)
	return State{}
}
func candidate(t *testing.T, s *Store) *Fact {
	t.Helper()
	st := await(t, s, func(st State) bool { return st.Scenarios[0].Stage == 6 || st.Scenarios[0].Run.Status == "failed" })
	sc := st.Scenarios[0]
	if sc.Stage != 6 {
		t.Fatal(sc.Run.Message)
	}
	return sc.fact(sc.Candidate)
}
func produce(t *testing.T, s *Store) *Fact {
	t.Helper()
	advance(t, s, 4)
	must(t, s, Action{Op: "run"})
	return candidate(t, s)
}
func TestSingleLine(t *testing.T) {
	s := startTest(t, fake())
	create(t, s)
	advance(t, s, 4)
	old := hash(s.State(0).Scenarios[0].Nodes)
	must(t, s, Action{Op: "rollback", Stage: 2, Reason: "试点"})
	advance(t, s, 4)
	must(t, s, Action{Op: "run"})
	// The production completion may race the requested return. The stage 5
	// path is deterministic with an analyzer that waits for cancellation.
	sc := s.State(0).Scenarios[0]
	if old != hash(sc.Nodes[:4]) || sc.Version != 2 || sc.Nodes[4].Stage != 2 {
		t.Fatal("回滚修改了旧历史")
	}
}
func TestDoubleRollback(t *testing.T) {
	a := fake()
	a.Analyze = func(c context.Context, _ analysis.Request) (analysis.Result, error) {
		<-c.Done()
		return analysis.Result{}, c.Err()
	}
	s := startTest(t, a)
	create(t, s)
	advance(t, s, 4)
	must(t, s, Action{Op: "rollback", Stage: 2, Reason: "调整表格"})
	d := design()
	d.Question = "修改后的需求"
	must(t, s, Action{Op: "advance", Design: &d})
	advance(t, s, 4)
	must(t, s, Action{Op: "run"})
	sc := must(t, s, Action{Op: "rollback", Stage: 1, Reason: "重新讨论"}).State.Scenarios[0]
	if sc.Stage != 1 || len(sc.Nodes) != 9 || sc.Version != 3 || sc.Nodes[2].Design.Question == sc.Nodes[5].Design.Question || len(sc.Published) > 0 || sc.Versions[2] != "abandoned" {
		t.Fatalf("%+v", sc)
	}
}
func TestPublishReplayAndComments(t *testing.T) {
	s := startTest(t, fake())
	create(t, s)
	f := produce(t, s)
	a := Action{Op: "approve", RequestID: "publish", Scenario: s.State(0).Scenarios[0].ID, Revision: s.State(0).Scenarios[0].Revision, Digest: f.Digest}
	if _, err := s.Apply(context.Background(), a, "cli", false); err != errDenied {
		t.Fatal(err)
	}
	tampered := a
	tampered.Digest = "wrong"
	if _, err := s.Apply(context.Background(), tampered, "cli", true); err == nil {
		t.Fatal("错误摘要通过")
	}
	must(t, s, a)
	rep, err := s.Apply(context.Background(), a, "cli", true)
	if err != nil || !rep.Replay || len(rep.State.Scenarios[0].Published) != 1 {
		t.Fatal(err)
	}
	if _, err = s.Apply(context.Background(), tampered, "cli", true); err != errConflict {
		t.Fatal(err)
	}
	must(t, s, Action{Op: "comment", Target: "conclusion:C1/row:row-1", Fact: f.ID, Text: "请核对"})
	must(t, s, Action{Op: "change", Reason: "追加需求"})
	next := produce(t, s)
	if next.Base != f.ID || next.ID == f.ID || next.Versions["source:S1"] != 1 {
		t.Fatal("版本混淆")
	}
	sc := s.State(0).Scenarios[0]
	if sc.Comments[0].Fact != f.ID || sc.Baseline != f.ID {
		t.Fatal("旧评论或基线丢失")
	}
	must(t, s, Action{Op: "rollback", Stage: 3, Reason: "退回"})
	sc = s.State(0).Scenarios[0]
	a.RequestID = "stale"
	a.Digest = next.Digest
	a.Revision = sc.Revision
	if _, err = s.Apply(context.Background(), a, "web", true); err == nil {
		t.Fatal("旧票仍生效")
	}
}
func TestPermissionAndPreview(t *testing.T) {
	s := startTest(t, fake())
	create(t, s)
	advance(t, s, 2)
	d := design()
	d.Question = "PILOT-SECRET"
	before := hash(s.State(0))
	preview := must(t, s, Action{Op: "preview", Design: &d})
	if preview.Preview == nil || hash(s.State(0)) != before {
		t.Fatal("试点污染正式数据")
	}
	data, err := os.ReadFile(filepath.Join(s.root, "state.json"))
	if err != nil || bytes.Contains(data, []byte("PILOT-SECRET")) {
		t.Fatal(err)
	}
	f := produce(t, s)
	st := must(t, s, Action{Op: "deny", Target: "gh/orders"}).State
	if len(st.Scenarios[0].Facts[0].Result.Sources) > 0 {
		t.Fatal("撤权后旧缓存仍可见")
	}
	if _, err = s.Apply(context.Background(), Action{Op: "approve", Scenario: st.Scenarios[0].ID, Revision: st.Scenarios[0].Revision, RequestID: "x", Digest: f.Digest}, "web", true); err == nil {
		t.Fatal("撤权后仍获批")
	}
}
func TestTreeAndCitationRejections(t *testing.T) {
	for _, nodes := range [][]Requirement{
		{{ID: "R1", Title: "x", Children: []string{"R1"}}},
		{{ID: "R1", Title: "x", Children: []string{"R2"}, Conclusions: []string{"C1"}}},
		{{ID: "R1", Title: "x"}},
	} {
		if validateTree([]string{"R1"}, nil, nodes) == nil {
			t.Fatal(nodes)
		}
	}
	if validateTree([]string{"R1"}, []string{"C1"}, requirements(design())) == nil {
		t.Fatal("混挂场景")
	}
	s := startTest(t, fake())
	create(t, s)
	f := produce(t, s)
	for _, mutate := range []func(*Fact){
		func(f *Fact) { f.Result.Columns[0].Evidence = []string{"S1"} },
		func(f *Fact) { f.Result.Sources[0].Commit = "unbound" },
		func(f *Fact) {
			f.Result.Evidence[0].Links = []analysis.Link{{From: "S1/1", To: "S2/nope", Detail: "无效连接"}}
		},
		func(f *Fact) { f.Result.Sources[0].Steps = nil },
		func(f *Fact) { f.Result.Columns[0].Evidence = nil },
	} {
		bad := clone(*f)
		mutate(&bad)
		bad.Conclusions[0].Result = bad.Result
		assignVersions(&bad, nil)
		if len(validateFact(bad, nil)) == 0 {
			t.Fatal("错误候选通过")
		}
	}
	b := clone(*f)
	b.Result.Summary = "v2"
	b.Conclusions[0].Result = b.Result
	assignVersions(&b, []Fact{*f})
	c := clone(b)
	c.Result.Evidence[0].Detail = "v2"
	c.Conclusions[0].Result = c.Result
	assignVersions(&c, []Fact{*f, b})
	if b.Versions["evidence:E1"] != 1 || c.Versions["evidence:E1"] != 2 || c.Versions["conclusion:C1"] != 3 {
		t.Fatal(c.Versions)
	}
	bad := clone(c)
	bad.Versions["conclusion:C1"] = 4
	bad.Refs["requirement:R-q1"]["conclusion:C1"] = 4
	bad.Refs["conclusion:C1"]["evidence:E1"] = 1
	bad.Versions["evidence:E1"] = 1
	if err := validateReferences(bad, []Fact{*f, b, c, {}}); err == nil || !strings.Contains(err.Error(), "回退") {
		t.Fatal(err)
	}
}
func TestCheckBeforeAnalyzeAndRecovery(t *testing.T) {
	api := fake()
	var fail, change atomic.Bool
	var calls atomic.Int32
	api.Changes = func(context.Context, string, []resource.Repo, []resource.Repo) ([]string, error) {
		if fail.Load() {
			return nil, invalid("读取不完整")
		}
		if change.Load() {
			return []string{"修订变化"}, nil
		}
		return nil, nil
	}
	api.Analyze = func(ctx context.Context, r analysis.Request) (analysis.Result, error) {
		n := calls.Add(1)
		if n == 2 {
			return analysis.Result{}, invalid("临时失败")
		}
		return fake().Analyze(ctx, r)
	}
	s := startTest(t, api)
	create(t, s)
	f := produce(t, s)
	must(t, s, Action{Op: "approve", Digest: f.Digest})
	check := func(status string) *Check {
		r := must(t, s, Action{Op: "check"})
		return await(t, s, func(st State) bool { return st.check(r.ID).Status == status }).check(r.ID)
	}
	check("unchanged")
	fail.Store(true)
	check("failed")
	if calls.Load() != 1 {
		t.Fatal("检查失败仍分析")
	}
	fail.Store(false)
	change.Store(true)
	c := check("failed")
	if c.Run == "" || len(c.Changes) == 0 {
		t.Fatal(c)
	}
	must(t, s, Action{Op: "retry"})
	next := candidate(t, s)
	if next.Base != f.ID || next.Run.Attempt != 2 || s.State(0).check(c.ID).Status != "review" {
		t.Fatal(next)
	}
	must(t, s, Action{Op: "approve", Digest: next.Digest})
}
func TestConcurrencyAndLock(t *testing.T) {
	s := startTest(t, fake())
	if other, e := Open(s.root, fake()); e == nil {
		other.Close()
		t.Fatal("允许重复打开")
	}
	create(t, s)
	sc := s.State(0).Scenarios[0]
	var wg sync.WaitGroup
	var count atomic.Int32
	for i := range 12 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := s.Apply(context.Background(), Action{Op: "advance", RequestID: fmt.Sprint(i), Scenario: sc.ID, Revision: 1}, "cli", false)
			if err == nil {
				count.Add(1)
			} else if err != errConflict {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatal(count.Load())
	}
}
func TestRestart(t *testing.T) {
	a := fake()
	a.Analyze = func(c context.Context, _ analysis.Request) (analysis.Result, error) {
		<-c.Done()
		return analysis.Result{}, c.Err()
	}
	root := filepath.Join(t.TempDir(), "local")
	s, err := Open(root, a)
	if err != nil {
		t.Fatal(err)
	}
	create(t, s)
	advance(t, s, 4)
	must(t, s, Action{Op: "run"})
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(root, fake())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.State(0).Scenarios[0].Run.Status != "paused" {
		t.Fatal("未恢复中断状态")
	}
	must(t, s, Action{Op: "resume"})
	f := candidate(t, s)
	if f.Run.Attempt != 2 {
		t.Fatal("运行身份未复用")
	}
}
func TestHTTPEntry(t *testing.T) {
	s := startTest(t, fake())
	h := s.Handler(t.TempDir(), "token")
	call := func(actor, token string, a *Action) (int, []byte) {
		var req *http.Request
		if a == nil {
			req = httptest.NewRequest(http.MethodGet, "http://localhost/api/state", nil)
		} else {
			b, _ := json.Marshal(a)
			req = httptest.NewRequest(http.MethodPost, "http://localhost/api/action", bytes.NewReader(b))
		}
		req.Header.Set("X-Atlas-Client", actor)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		data, _ := io.ReadAll(w.Result().Body)
		return w.Code, data
	}
	if c, _ := call("web", "bad", nil); c != 401 {
		t.Fatal(c)
	}
	d := design()
	a := Action{Op: "create", RequestID: "req", EnvID: "sockshop", Name: "HTTP", Design: &d}
	if c, b := call("web", "token", &a); c != 200 {
		t.Fatal(c, string(b))
	}
	if c, b := call("cli", "token", nil); c != 200 || !bytes.Contains(b, []byte("HTTP")) {
		t.Fatal(c, string(b))
	}
}

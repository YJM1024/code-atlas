package analysis

import (
	"codeatlas/internal/resource"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func repo(t *testing.T, path, id, url string) resource.Repo {
	t.Helper()
	b, err := exec.Command("git", "-C", path, "show", "-s", "--format=%H %cI", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	meta := strings.Fields(string(b))
	return resource.Repo{ID: id, URL: url, Commit: meta[0], Time: meta[1], Dir: path}
}
func sock(t *testing.T) Request {
	t.Helper()
	dir := os.Getenv("ATLAS_TEST_REPOS")
	if dir == "" {
		t.Skip("set ATLAS_TEST_REPOS to the directory containing fixed public checkouts")
	}
	req := Request{Entry: "gh/orders", Question: "限额变化下授权和配送及保存行为"}
	for _, name := range []string{"orders", "payment", "shipping"} {
		req.Repos = append(req.Repos, repo(t, filepath.Join(dir, name), "gh/"+name, "https://github.com/helidon-sockshop/"+name))
	}
	return req
}
func TestPublic(t *testing.T) {
	req := sock(t)
	req.Catalog = true
	req.CatalogData = []byte(`[{"service_id":"payment","repository_id":"gh/payment","endpoints":[{"protocol":"grpc","service":"PaymentGrpc","method":"authorize"}]}]`)
	for _, id := range []string{"gh/orders", "gh/payment"} {
		req.Entry = id
		r, err := Analyze(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		t.Log(r.Tasks, len(r.Rows), r.Metrics)
		validate(t, r)
		if len(r.Tasks) < 3 || !contains(r, "amount <= paymentLimit") || !contains(r, "payment.limit") || !contains(r, "!payment.isAuthorised") || !contains(r, "shipOrder") {
			for _, term := range []string{"amount <= paymentLimit", "payment.limit", "!payment.isAuthorised", "shipOrder"} {
				if !contains(r, term) {
					t.Error("missing cross-repository path", term)
				}
			}
		}
		req.Catalog = false
	}
}
func TestPublicREST(t *testing.T) {
	req := sock(t)
	req.Repos = req.Repos[:1]
	req.Question = "HTTP 路由与调用方列表"
	for _, name := range []string{"users", "carts"} {
		req.Repos = append(req.Repos, repo(t, filepath.Join(os.Getenv("ATLAS_TEST_REPOS"), name), "gh/"+name, "https://github.com/helidon-sockshop/"+name))
	}
	for _, id := range []string{"gh/users", "gh/orders", "gh/carts"} {
		req.Entry = id
		r, err := Analyze(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		t.Log(id, r.Summary, r.Tasks, r.Metrics)
		validate(t, r)
		if len(r.Tasks) < 3 || !contains(r, "HTTP GET") {
			t.Errorf("%+v %v", r.Coverage, r.Unknowns)
			for _, s := range r.Sources {
				t.Log(s.Entry)
			}
		}
	}
}
func TestPublicThrift(t *testing.T) {
	dir := os.Getenv("ATLAS_THRIFT")
	if dir == "" {
		t.Skip("set ATLAS_THRIFT to an Apache Thrift checkout")
	}
	req := Request{Repos: []resource.Repo{repo(t, dir, "gh/thrift", "https://github.com/apache/thrift")}, Question: "Thrift IDL and dispatch", Hints: []string{"calculate"}}
	r, err := Analyze(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(r.Summary, r.Metrics)
	for _, s := range r.Sources {
		if strings.Contains(s.Entry, ".calculate") && strings.HasPrefix(s.Entry, "函数") && slices.ContainsFunc(s.Steps, func(st Step) bool { return st.Kind == "throw" }) {
			found := map[string]bool{}
			for _, step := range s.Steps {
				found[step.Kind] = true
				t.Log(step.File, step.Line, step.Kind)
			}
			if found["throw"] && found["return"] && contains(r, "Thrift 双向方法") && found["case"] {
				return
			}
		}
	}
	t.Fatal("缺少真实服务处理和异常出口")
}

func TestPilotSmoke(t *testing.T) {
	path := os.Getenv("ATLAS_PILOT_INDEX")
	if path == "" {
		t.Skip("set ATLAS_PILOT_INDEX to a fixed local mirror manifest")
	}
	t.Setenv("ATLAS_MIRRORS", filepath.Dir(path))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var groups map[string][]resource.Repo
	if err := json.Unmarshal(raw, &groups); err != nil {
		t.Fatal(err)
	}
	for name, group := range groups {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repos, err := resource.Acquire(ctx, t.TempDir(), group)
			if err != nil {
				t.Fatal(err)
			}
			defer resource.Release(repos)
			r, err := Analyze(ctx, Request{Repos: repos, Entry: repos[0].ID, Question: "列出可定位入口的条件、调用与返回"})
			if err != nil {
				t.Fatal(err)
			}
			validate(t, r)
			t.Log("repos", len(repos), "sources", len(r.Sources), "tasks", len(r.Tasks), "unknowns", len(r.Unknowns), "metrics", r.Metrics)
		})
	}
}

func TestFocused(t *testing.T) {
	r := sock(t)
	r.Entry = "gh/payment"
	r.Hints = []string{"authorize"}
	out, err := Analyze(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(out.Tasks, out.Unknowns)
	validate(t, out)
	if len(out.Unknowns) > 0 || len(out.Tasks) != 3 || !contains(out, "payment.limit") || !contains(out, "shipOrder") || !contains(out, "saveOrder") || !contains(out, "正常返回值") {
		t.Error("incorrect forward continuation")
	}
}

func TestRouteFocus(t *testing.T) {
	req := sock(t)
	req.Entry = "gh/users"
	req.Hints = []string{"getAddress"}
	for _, name := range []string{"users", "carts"} {
		req.Repos = append(req.Repos, repo(t, filepath.Join(os.Getenv("ATLAS_TEST_REPOS"), name), "gh/"+name, "https://github.com/helidon-sockshop/"+name))
	}
	out, err := Analyze(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(out.Tasks, len(out.Sources), out.Unknowns)
	validate(t, out)
	if len(out.Unknowns) > 0 || !contains(out, "HTTP GET /addresses/{}") || !contains(out, "getAddress") || len(out.Tasks) < 2 {
		t.Error("route path or continuation missing")
	}
}

func TestPublicInputCoverage(t *testing.T) {
	path := os.Getenv("ATLAS_PILOT_INDEX")
	cases := os.Getenv("ATLAS_PUBLIC_INPUTS")
	if path == "" || cases == "" {
		t.Skip("requires local fixed mirrors and public inputs")
	}
	t.Setenv("ATLAS_MIRRORS", filepath.Dir(path))
	var groups map[string][]resource.Repo
	var inputs []struct {
		ID, System, Entry, Question string
		Hints                       []string
	}
	for p, target := range map[string]any{path: &groups, cases: &inputs} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, target); err != nil {
			t.Fatal(err)
		}
	}
	covered, unknown, count, weak := 0, 0, 0, 0
	ctx := context.Background()
	for k, group := range groups {
		t.Run(k, func(t *testing.T) {
			repos, err := resource.Acquire(ctx, t.TempDir(), group)
			if err != nil {
				t.Fatal(err)
			}
			defer resource.Release(repos)
			idx := map[string]*index{}
			var m Metrics
			for _, repo := range repos {
				idx[repo.ID], err = (AgentCodeAnalyzer{}).scan(ctx, AnalysisRequest{Repository: repo, Budget: 8192}, &m)
				if err != nil {
					t.Fatal(err)
				}
			}
			for _, q := range inputs {
				if idx[q.Entry] == nil {
					continue
				}
				count++
				var out Result
				err := dispatch(ctx, Request{Repos: repos, Entry: q.Entry, Question: q.Question, Hints: q.Hints, MaxDepth: 8, MaxTasks: 32}, idx, &out)
				if err != nil {
					t.Fatal(err)
				}
				validate(t, out)
				if len(out.Unknowns) > 0 {
					unknown++
				}
				if slices.ContainsFunc(out.Sources, func(s Source) bool { return s.Repo != q.Entry }) {
					covered++
					if slices.ContainsFunc(out.Tasks, func(task string) bool { return strings.Contains(task, "共享符号补查") }) {
						weak++
					}
				}
				t.Log(q.ID, len(out.Sources), len(out.Tasks), out.Unknowns)
			}
		})
	}
	if count != len(inputs) {
		t.Fatal("inputs not exercised", count, len(inputs))
	}
	t.Log("inputs", count, "cross-repository inspections including weak signals", covered, "only weak", weak, "with gaps", unknown)
}

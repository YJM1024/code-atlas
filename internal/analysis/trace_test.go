package analysis

import (
	"codeatlas/internal/resource"
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestLanguagePaths(t *testing.T) {
	cases := map[string]string{
		"main.go": `package p
func check(n int) int {
 if n < 0 { return 0 }
 return n
}`,
		"compute.c":    `int check(int n) { if (n < 0) return 0; return n; }`,
		"compute.cc":   `int Worker::check(int n) const { if(n < 0){return 0;} return n; }`,
		"compute.java": `class Worker { public int check(int n) { if(n < 0) return 0; return n; } }`,
		"result.rb":    "def check(n)\n if n < 0\n return 0\n end\n return n\nend",
		"result.ts":    `const check = (n: number) => { if (n < 0) return 0; return n; }`,
		"result.js":    `function check(n) { if(n < 0) return 0; return n; }`,
		"result.py":    "def check(n):\n if n < 0:\n  return 0\n return n",
	}
	for name, code := range cases {
		t.Run(name, func(t *testing.T) {
			for _, op := range []string{"<", "<="} {
				rewritten := strings.Replace(code, "<", op, 1)
				withCall := fixture("scope", name, strings.Replace(rewritten, "return n", "return normalize(n)", 1))
				if len(withCall.funcs) != 1 || len(withCall.funcs[0].calls) != 1 || withCall.funcs[0].calls[0].name != "normalize" {
					t.Fatal("missing call", name)
				}
				x := fixture("scope", name, rewritten)
				if len(x.funcs) != 1 || x.funcs[0].name != "check" {
					t.Fatal(x.funcs)
				}
				steps := x.funcs[0].src.Steps
				if len(steps) != 5 || steps[1].Kind != "if" || !strings.Contains(steps[1].Detail, "n "+op+" 0") || steps[2].Kind != "return" || steps[2].Parent != steps[1].ID || steps[3].Kind != "return" || steps[3].Parent != steps[0].ID {
					t.Fatal(steps)
				}
			}
		})
	}
}
func TestCrossLanguageContinuation(t *testing.T) {
	a := checkout(t, "app", "front.ts", `function launch(n: number) {
 const reply = axios.post("https://service/submit",n);
 if (reply == null) {throw new Error("missing");}
 return reply;
}`)
	b := checkout(t, "service", "server.py", `@app.post("/submit")
def submit(n):
    if n < 0:
        raise ValueError()
    call = requests.get("https://store/result")
    return call`)
	c := checkout(t, "store", "api.go", `package p
func initRoutes(){ g:=router.Group("/"); g.GET("/result", result) }
func result() int { return 1 }`)
	for _, entry := range []string{a.ID, c.ID} {
		req := Request{Repos: []resource.Repo{a, b, c}, Entry: entry}
		r, err := Analyze(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		validate(t, r)
		if len(r.Tasks) != 3 || len(r.Unknowns) != 0 || !contains(r, "n < 0") || !contains(r, "抛出 new Error") {
			t.Fatal(r.Tasks, r.Unknowns, r.Summary)
		}
		kinds := map[string]string{}
		repos := map[string]string{}
		for _, s := range r.Sources {
			for _, st := range s.Steps {
				kinds[s.ID+"/"+st.ID] = st.Kind
				repos[s.ID+"/"+st.ID] = s.Repo
			}
		}
		returns := 0
		for _, l := range r.Evidence[len(r.Evidence)-1].Links {
			if repos[l.From] != repos[l.To] && kinds[l.From] == "return" && kinds[l.To] == "resume" {
				returns++
			}
		}
		if returns != 2 {
			t.Fatalf("expected two cross-repository returns, got %d", returns)
		}
		req.MaxDepth = 1
		partial, err := Analyze(context.Background(), req)
		if err != nil || len(partial.Unknowns) == 0 || len(partial.Tasks) != 2 {
			t.Fatal(err, partial.Tasks, partial.Unknowns)
		}
	}
}
func TestLiteralAndCommentIsolation(t *testing.T) {
	for name, source := range map[string]string{
		"noise.ts": "// axios.get('/bogus')\nconst sample = \"axios.get('/bogus')\"",
		"noise.py": "# requests.get('/bogus')\n\"\"\"requests.get('/bogus')\"\"\"",
		"noise.go": "package p\n/* http.Get(\"/bogus\") */",
	} {
		if x := fixture("scope", name, source); len(x.bindings) > 0 || len(x.funcs) > 0 {
			t.Fatal(name, x.bindings)
		}
	}
}
func TestContractDiscovery(t *testing.T) {
	x := newIndex(resource.Repo{ID: "a"})
	x.addFile("api.proto", `service Counter { rpc Read (Input) returns (Output); }`)
	x.addFile("server.go", `package p
type server struct { UnimplementedCounterServer }
func (s server) Read(ctx Context) int {return 1}`)
	x.addFile("client.go", `package p
func call(){ remote := pb.NewCounterClient(conn); reply := remote.Read(ctx) }`)
	if err := x.protocols(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(x.bindings) != 2 || x.bindings[0].Lookup != x.bindings[1].Lookup || x.bindings[0].caller == x.bindings[1].caller {
		t.Fatal(x.bindings)
	}
	y := fixture("s", "schema.graphql", "type Query {\n list(page: Int): [Node]\n}")
	z := fixture("c", "operation.gql", "query Inspect { alias: list(page: 1) { id } }")
	if len(y.bindings) != 1 || len(z.bindings) != 1 || y.bindings[0].Lookup != z.bindings[0].Lookup || !z.bindings[0].caller {
		t.Fatal(y.bindings, z.bindings)
	}
}

type draftModel struct{ mutate func(*TurnResponse) }

func (draftModel) Name() string { return "offline-test" }
func (draftModel) Select(context.Context, Observation) ([]string, error) {
	return nil, errors.New("unexpected ranking")
}
func (m draftModel) Turn(ctx context.Context, req TurnRequest) (TurnResponse, error) {
	n := 4
	id := strings.Fields(req.Observations[0].Data)[0]
	if id != "e1" || strings.Contains(req.Observations[0].Data, "E-S-") {
		return TurnResponse{}, errors.New("missing short references")
	}
	if req.Round == 1 {
		return TurnResponse{Tokens: &n, Calls: []ToolCall{{Tool: "trace", Query: id}, {Tool: "links", Query: id}}}, nil
	}
	if len(req.Observations) != 3 || req.Observations[1].Data == "" || req.Observations[2].Data == "" {
		return TurnResponse{}, errors.New("missing observations")
	}
	r := TurnResponse{Tokens: &n, Answer: &Answer{Summary: "存在条件分支", SummaryEvidence: id, Columns: []Column{{ID: "outcome", Title: "出口"}}, Rows: []Row{{ID: "row", Cells: map[string]string{"outcome": "异常"}, Evidence: map[string][]string{"outcome": {id}}}}}}
	if m.mutate != nil {
		m.mutate(&r)
	}
	return r, nil
}
func TestModelReview(t *testing.T) {
	body, err := os.ReadFile("testdata/routes.py")
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Repos: []resource.Repo{checkout(t, "app", "routes.py", string(body))}, Hints: []string{"inspect_sample"}, Model: draftModel{}}
	r, err := Analyze(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	validate(t, r)
	if r.Metrics.Tokens == nil || *r.Metrics.Tokens != 8 || r.Metrics.Cost != nil || !r.ReviewRequired || r.Summary != "存在条件分支" || r.SummaryEvidence != r.Evidence[0].ID || len(r.Evidence) != len(r.Sources)+1 || !slices.ContainsFunc(r.Coverage, func(s string) bool { return strings.Contains(s, "人工核对") }) {
		t.Fatal(r.Summary, r.Metrics)
	}
	for _, alter := range []func(*TurnResponse){
		func(r *TurnResponse) { r.Answer.Summary = "一句带条件的结论" },
		func(r *TurnResponse) { r.Answer.Rows[0].Cells["outcome"] = "具体判断" },
		func(r *TurnResponse) { r.Answer.Summary = "index >= 0 时抛出异常" },
		func(r *TurnResponse) { r.Answer.Summary = "index 大于 0 时抛出异常" },
		func(r *TurnResponse) { r.Answer.Rows[0].Cells["outcome"] = "返回 555" },
		func(r *TurnResponse) { r.Answer.SummaryEvidence = "unseen" },
		func(r *TurnResponse) { r.Answer.Rows[0].Evidence = nil },
		func(r *TurnResponse) { r.Answer.Rows[0].ID = "x/y" },
		func(r *TurnResponse) { r.Answer = nil; r.Calls = []ToolCall{{Tool: "read", Query: "../outside"}} },
	} {
		req.Model = draftModel{alter}
		if retained, err := Analyze(context.Background(), req); err != nil || len(retained.Unknowns) == 0 || retained.SummaryEvidence != "E-scope" || retained.ReviewRequired {
			t.Fatal("unverified model output was not quarantined", err)
		}
	}
}

func TestExplicitSiteInputs(t *testing.T) {
	for _, tc := range []struct{ expr, want string }{
		{"(n > 0 && n <= upper)", "为真"},
		{"n > 0 and n < upper", "为假"},
		{"(n > 0 && n <= missing)", ""},
		{"(n * 2 > 0)", ""},
		{"n > 0 || n < upper", ""},
	} {
		got := compareAt(Step{Kind: "if", Detail: "条件 " + tc.expr}, map[string]string{"n": "4.5", "upper": "4.5"})
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Fatal(tc, got)
		}
	}
}

func TestConfiguration(t *testing.T) {
	x := newIndex(resource.Repo{ID: "cfg"})
	x.addFile("settings.java", `class Option {
  Option(@ConfigProperty(name="api.depth", defaultValue="7") int depth){ this.depth = depth; }
  int calculate(int i){if(i>depth) return depth; return i;}
 }`)
	x.addFile("local.yml", "api:\n  depth: 12\n  other: 77\n")
	x.addFile("other.properties", "api.depth=some-private-setting")
	if err := x.protocols(context.Background()); err != nil {
		t.Fatal(err)
	}
	g := newGraph()
	g.local(x)
	if len(x.configs) != 3 || len(g.related[x.configs[0].ID]) < 3 || !strings.Contains(x.configs[1].Steps[0].Detail, "12") || strings.Contains(x.configs[2].Steps[0].Detail, "some-private") {
		t.Fatal(x.configs, g.related)
	}
}

func TestWeakSymbolIsNotCall(t *testing.T) {
	a := checkout(t, "primary", "work.js", `const updateResourceMetadata = async function(input) { return input; }`)
	b := checkout(t, "possible", "other.py", "def update_resource_metadata(x):\n    return x\n")
	c := checkout(t, "unrelated", "other.go", "package x\nfunc read() { return }\n")
	r, err := Analyze(context.Background(), Request{Repos: []resource.Repo{a, b, c}, Hints: []string{"updateResourceMetadata"}})
	if err != nil {
		t.Fatal(err)
	}
	validate(t, r)
	if len(r.Tasks) != 2 || !strings.Contains(r.Summary, "未核实跨仓调用") || !strings.Contains(r.Summary, "候选 0 对") || !strings.Contains(r.Rows[0].Cells["peers"], "仅共享符号") {
		t.Fatal(r.Tasks, r.Summary, r.Rows)
	}
}

func TestClippedPathsStayUnknown(t *testing.T) {
	code := "function expand(){" + strings.Repeat("work();", 1100) + "}"
	r, err := Analyze(context.Background(), Request{Repos: []resource.Repo{checkout(t, "scope", "run.js", code)}, Hints: []string{"expand"}})
	if err != nil || len(r.Unknowns) == 0 {
		t.Fatal(err, r.Unknowns)
	}
}

func TestModelRevocation(t *testing.T) {
	allow := true
	ctx := resource.WithPermission(context.Background(), func(id string) bool { return allow })
	body, err := os.ReadFile("testdata/routes.py")
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Repos: []resource.Repo{checkout(t, "app", "routes.py", string(body))}, Hints: []string{"inspect_sample"}, Model: draftModel{func(r *TurnResponse) { allow = false }}}
	out, err := Analyze(ctx, req)
	if !errors.Is(err, resource.ErrDenied) || len(out.Sources) != 0 {
		t.Fatal("permission failure incorrectly degraded", err)
	}
}

func TestModelNumericScope(t *testing.T) {
	evidence := tools{primary: map[string]Source{
		"e": {Steps: []Step{
			{Kind: "if", Detail: "条件 (count <= 12 && active != disabled)", Line: 83},
			{Kind: "return", Detail: "返回 count+1"},
			{Kind: "return", Detail: "返回 false"},
		}},
		"other": {Steps: []Step{{Kind: "if", Detail: "条件 (count >= 12)"}, {Kind: "return", Detail: "返回 90"}}},
	}}
	for _, text := range []string{"count <= 12 时返回 count + 1", "12 >= count", "count 不超过 12", "返回 false", "active != disabled"} {
		if !evidence.supported(text, []string{"e"}) {
			t.Errorf("rejecting supported form %q", text)
		}
	}
	for _, text := range []string{"count >= 12", "count 小于 12", "count > 83", "另一路返回 90", "返回 count - 1", "返回 true", "active == disabled", "count > 12", "0.12", "具体判断", "..."} {
		if evidence.supported(text, []string{"e"}) {
			t.Errorf("accepting unsupported form %q", text)
		}
	}
}

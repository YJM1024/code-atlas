package analysis

import (
	"context"
	"errors"
	"strings"
	"testing"

	"codeatlas/internal/resource"
	"codeatlas/internal/sdk"
)

func contractSimulation(t *testing.T, inputs ...file) (*sdkRun, Source) {
	t.Helper()
	r := &sdkRun{indexes: map[string]*index{}, graph: newGraph(), out: &Result{}}
	for i, f := range inputs {
		id := "sim/" + string(rune('a'+i))
		x := fixture(id, f.name, f.body)
		r.req.Repos = append(r.req.Repos, x.repo)
		r.indexes[id] = x
		r.graph.local(x)
	}
	return r, Source{ID: "read", Repo: "sim/a", Commit: r.indexes["sim/a"].repo.Commit, Steps: []Step{{Kind: "read", ID: "s", ReadID: "r1", File: inputs[0].name, Line: 1, End: strings.Count(inputs[0].body, "\n") + 1}}}
}

func simulatedRoutes(ctx context.Context, r *sdkRun, s Source) ([]routePoint, error) {
	var points []routePoint
	_, err := r.contractRoutes(ctx, sdkJob{repo: s.Repo, chain: []string{s.Repo}}, s, func(repo, entry, dir string, hints []string, p routePoint, priority int) { points = append(points, p) })
	return points, err
}

func TestContractSimulation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		a, b    file
		line    int
		reverse bool
	}{
		{"http", file{"call.ts", `fetch("/v2/reports",{method:"POST"})`}, file{"srv.py", "@app.post('/v2/reports')\ndef put(): pass"}, 1, false},
		{"graphql", file{"call.gql", "query Read { viewer { hidden }\n alias: entries(first: 2) { id } }"}, file{"spec.graphql", "type Query {\n entries(first:Int): [Entry!]!\n}"}, 2, false},
		{"message", file{"consumer.ts", `bus.subscribe("news.v3",handle)`}, file{"pub.py", `producer.publish('news.v3', body)`}, 1, true},
		{"config", file{"cfg.go", `value := os.Getenv("STORE_API_V2")`}, file{"env.properties", "other=1\nSTORE_API_V2=private-value"}, 2, false},
		{"generated", file{"client.go", `err := c.cc.Invoke(ctx, "/work.v2.Ledger/Append", in, out)`}, file{"service.go", "func setup(){ pb.RegisterLedgerServer(s, service) }\nvar Ledger_ServiceDesc = grpc.ServiceDesc{ServiceName:\"work.v2.Ledger\", Methods: []grpc.MethodDesc{{MethodName:\"Append\", Handler:_Ledger_Append_Handler}}}"}, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, s := contractSimulation(t, tc.a, tc.b)
			// Simulate an absent legacy graph: supplemental matching still needs concrete endpoints.
			r.graph.nodes = nil
			got, err := simulatedRoutes(context.Background(), r, s)
			if err != nil || len(got) != 1 || got[0].weak || got[0].dest.Line != tc.line || got[0].reverse != tc.reverse || got[0].from != "read/s" || strings.Contains(got[0].via, "private-value") {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
}

func TestContractIncompatible(t *testing.T) {
	for _, pair := range [][2]file{
		{{"c.ts", `fetch("/v2/box",{method:"PUT"})`}, {"s.ts", `router.post("/v2/box",save)`}},
		{{"c.gql", "query Read { box { text } }"}, {"s.gql", "type Query { text: String } type Mutation { box: Box }"}},
		{{"a.ts", `bus.publish("news.v3",m)`}, {"b.ts", `bus.subscribe("news.v1",f)`}},
		{{"a.ts", `bus.publish("news.v3",m)`}, {"b.ts", `bus.publish("news.v3",m)`}},
		{{"a.go", `os.Getenv("STORE_API_V2")`}, {"b.go", `func STORE_API_V2() {}`}},
		{{"a.go", `c.cc.Invoke(ctx,"/work.v2.Ledger/Append", in,out)`}, {"b.go", `func Append() {}; pb.RegisterLedgerServer(s,service)`}},
		{{"c.ts", `// fetch("/v2/box")`}, {"s.ts", `router.get("/v2/box",save)`}},
	} {
		r, s := contractSimulation(t, pair[0], pair[1])
		if got, err := simulatedRoutes(context.Background(), r, s); err != nil || len(got) > 0 {
			t.Errorf("%v: %v %v", pair, got, err)
		}
	}
}

func TestContractReadScope(t *testing.T) {
	r, s := contractSimulation(t, file{"ui.ts", "const x=1\nfetch('/v2/box')"}, file{"a.ts", `router.get("/v2/box",a)`}, file{"b.ts", `router.get("/v2/box",b)`})
	ctx := context.Background()
	s.Steps[0].End = 1
	if got, _ := simulatedRoutes(ctx, r, s); len(got) > 0 {
		t.Fatal("unread")
	}
	s.Steps[0].End = 2
	if got, _ := simulatedRoutes(ctx, r, s); len(got) != 2 || len(r.out.Unknowns) == 0 {
		t.Fatal("ambiguity lost", got)
	}
	denied := resource.WithPermission(ctx, func(id string) bool { return id != "sim/b" })
	if got, err := simulatedRoutes(denied, r, s); !errors.Is(err, resource.ErrDenied) || len(got) > 0 {
		t.Fatal("revocation", got, err)
	}
}

func TestContractDispatchAndReadback(t *testing.T) {
	for _, sample := range []struct{ a, b file }{
		{file{"a.ts", `bus.publish("jobs.v2",m)`}, file{"b.ts", `bus.subscribe("jobs.v2",worker)`}},
		{file{"a.gql", "mutation Change { edit { value } }"}, file{"b.graphql", "type Mutation {\n edit: Number\n}"}},
	} {
		r, source := contractSimulation(t, sample.a, sample.b)
		r.seen = map[string]bool{}
		r.req.MaxDepth = 2
		err := r.discover(context.Background(), sdkJob{repo: source.Repo, chain: []string{source.Repo}}, sdk.Report{}, source)
		if err != nil || len(r.queue) != 1 || len(r.queue[0].routes) != 1 || r.queue[0].routes[0].weak {
			t.Fatalf("duplicate or weak job: %+v %v", r.queue, err)
		}
		job := r.queue[0]
		dest := job.routes[0].dest
		peer := Source{ID: "peer", Repo: job.repo, Steps: []Step{{File: dest.File, Kind: "read", ID: "q", ReadID: "again", Line: 99, End: 99}}}
		if err := r.connect(job, peer); err != nil || len(r.out.Evidence) > 0 || len(r.out.Unknowns) == 0 {
			t.Fatal("unread peer accepted")
		}
		peer.Steps[0].Line, peer.Steps[0].End = dest.Line, dest.End
		if err := r.connect(job, peer); err != nil || len(r.out.Evidence) != 1 || len(r.out.Evidence[0].Links) != 1 {
			t.Fatal("lost paired reads", err)
		}
	}
}

func TestContractProtoVersion(t *testing.T) {
	r, _ := contractSimulation(t, file{"a.proto", "package sim.v2; service Edge { rpc List(A) returns (B); }"}, file{"b.proto", "package sim.v1; service Edge { rpc List(A) returns (B); }"})
	b := binding{endpoint: endpoint{Lookup: resource.Lookup{Protocol: "grpc"}}, src: r.indexes["sim/a"].configs[0]}
	if r.contractCompatible(b, r.indexes["sim/b"].configs[0]) {
		t.Fatal("different proto versions matched")
	}
}

func TestContractDynamic(t *testing.T) {
	r, s := contractSimulation(t, file{"ui.ts", `fetch("/v1/tasks",{method: mode})`}, file{"router.ts", `router.post("/v1/tasks",start)`})
	if got, err := simulatedRoutes(context.Background(), r, s); err != nil || len(got) != 0 || len(r.out.Unknowns) == 0 {
		t.Fatal("dynamic method should remain unresolved", got, err)
	}
}

func TestContractDenyPathAndNoReceipt(t *testing.T) {
	r, s := contractSimulation(t, file{"call.ts", `fetch("/v1/tasks")`}, file{"router.ts", `router.get("/v1/tasks",start)`})
	r.req.SDK = &SDKOptions{Deny: map[string][]string{"sim/b": {"router.ts"}}}
	if got, err := simulatedRoutes(context.Background(), r, s); err != nil || len(got) != 0 {
		t.Fatal("denied path routed", got, err)
	}
	r, s = contractSimulation(t, file{"call.ts", `fetch("/v1/tasks")`}, file{"router.ts", `router.get("/v1/tasks",start)`})
	s.Steps[0].ReadID = ""
	if got, err := simulatedRoutes(context.Background(), r, s); err != nil || len(got) != 0 {
		t.Fatal("missing receipt", got, err)
	}
}

func TestContractInlineGraphQL(t *testing.T) {
	r, s := contractSimulation(t, file{"client.ts", "const op = gql`query Search {\n alias: search { code }\n}`"}, file{"server.graphql", "type Query { code: String search: [Result] }"})
	got, err := simulatedRoutes(context.Background(), r, s)
	if err != nil || len(got) != 1 || got[0].dest.Function != "search" {
		t.Fatal(got, err)
	}
}

func TestContractGeneratedRPC(t *testing.T) {
	const call = "const Logger_Write_FullMethodName = \"/tools.v3.Logger/Write\"\nerr := c.cc.Invoke(ctx, Logger_Write_FullMethodName, input, output)"
	const desc = `var Logger_ServiceDesc = grpc.ServiceDesc{ServiceName:"tools.v3.Logger",Methods: []grpc.MethodDesc{{MethodName:"Write", Handler:_Logger_Write_Handler}}}`
	for _, test := range []struct {
		body string
		want int
	}{
		{desc, 0},
		{"pb.RegisterLoggerServer(s,handler)\n" + desc, 1},
		{"pb.RegisterLoggerServer(s,handler)\n" + strings.ReplaceAll(desc, "v3", "v4"), 0},
		{"pb.RegisterLoggerServer(s,handler)\n" + desc + "\n" + strings.ReplaceAll(desc, "v3", "v4"), 0},
	} {
		r, s := contractSimulation(t, file{"client.go", call}, file{"server.go", test.body})
		got, err := simulatedRoutes(context.Background(), r, s)
		if err != nil || len(got) != test.want {
			t.Fatal(got, err)
		}
	}
}

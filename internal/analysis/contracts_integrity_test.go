package analysis

import (
	"context"
	"testing"

	"codeatlas/internal/sdk"
)

// Exercise discover so a second extractor cannot undo a conservative match.
func TestContractDispatchIntegrity(t *testing.T) {
	const unary = `package caller
func send(){ cc.Invoke(ctx, "/sensors.v5.Array/Measure", req, resp) }`
	const stream = `package caller
func send(){ cc.NewStream(ctx, desc, "/sensors.v5.Array/Measure") }`
	const register = `package server
func init(){ pb.RegisterArrayServer(s, handlers) }
`
	const desc = `var Array_ServiceDesc = grpc.ServiceDesc{ServiceName:"sensors.v5.Array",Methods: []grpc.MethodDesc{{MethodName:"Measure",Handler:measure}}}`
	const streams = `var Array_ServiceDesc = grpc.ServiceDesc{ServiceName:"sensors.v5.Array",Streams: []grpc.StreamDesc{{StreamName:"Measure",Handler:measure}}}`
	const route = `router.put("/v5/samples", record)`
	for _, tc := range []struct {
		name        string
		local, peer file
		want        bool
	}{
		{"staticOptions", file{"client.ts", `fetch("/v5/samples", {method:"PUT", body: packet})`}, file{"server.ts", route}, true},
		{"spreadOverride", file{"client.ts", `fetch("/v5/samples", {method:"PUT", ...options})`}, file{"server.ts", route}, false},
		{"duplicateMethod", file{"client.js", `fetch("/v5/samples", {method:"PUT", method:"POST"})`}, file{"server.ts", route}, false},
		{"computedOverride", file{"client.js", `fetch("/v5/samples", {method:"PUT", [option]: value})`}, file{"server.ts", route}, false},
		{"yamlQuotedExample", file{"client.py", `os.getenv("SENSOR_PERIOD")`}, file{"values.yml", "usage: |-\n  SENSOR_PERIOD: example\n"}, false},
		{"yamlAfterFoldedText", file{"client.py", `os.getenv("SENSOR_PERIOD")`}, file{"values.yaml", "usage: >\n  keep outside\nSENSOR_PERIOD: 3"}, true},
		{"unary", file{"client.go", unary}, file{"server.go", register + desc}, true},
		{"stream", file{"client.go", stream}, file{"server.go", register + streams}, true},
		{"streamToUnary", file{"client.go", stream}, file{"server.go", register + desc}, false},
		{"unaryToStream", file{"client.go", unary}, file{"server.go", register + streams}, false},
		{"conflictingImportVersion", file{"client.go", unary}, file{"server.go", `package server
import endpoint "example.org/sensors/v4"
func init(){ endpoint.RegisterArrayServer(s, handlers) }
` + desc}, false},
		{"dynamicService", file{"client.go", unary}, file{"server.go", register + `var Array_ServiceDesc = grpc.ServiceDesc{ServiceName:"sensors.v5.Array"+suffix,Methods: []grpc.MethodDesc{{MethodName:"Measure",Handler:measure}}}`}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, s := contractSimulation(t, tc.local, tc.peer)
			r.req.MaxDepth = 2
			r.seen = map[string]bool{}
			if err := r.discover(context.Background(), sdkJob{repo: s.Repo, chain: []string{s.Repo}}, sdk.Report{}, s); err != nil {
				t.Fatal(err)
			}
			strong := false
			for _, j := range r.queue {
				for _, p := range j.routes {
					strong = strong || !p.weak
				}
			}
			if strong != tc.want {
				t.Errorf("strong candidate = %t, want %t; jobs=%+v gaps=%v", strong, tc.want, r.queue, r.out.Unknowns)
			}
		})
	}
}

func TestContractFetchScope(t *testing.T) {
	for _, tc := range []struct {
		body string
		want int
	}{
		{`{const fetch = local; fetch('/drain')} fetch('/drain')`, 1},
		{`function scoped(fetch: Client) { return fetch('/drain') } window.fetch('/drain')`, 1},
		{`const invoke = (fetch: Client) => fetch('/drain')`, 0},
		{`const invoke = fetch => fetch('/drain')`, 0},
		{`import { custom as fetch } from "./local"; fetch('/drain')`, 0},
		{`const self = lookup(); self.fetch('/drain')`, 0},
		{`service?.fetch('/drain')`, 0},
		{`const fetch = local; globalThis.fetch('/drain')`, 1},
	} {
		r, s := contractSimulation(t, file{"read.ts", tc.body}, file{"route.ts", `router.get('/drain',handle)`})
		got, err := simulatedRoutes(context.Background(), r, s)
		if err != nil || len(got) != tc.want {
			t.Errorf("%s: got %+v want %d, err=%v", tc.body, got, tc.want, err)
		}
	}
}

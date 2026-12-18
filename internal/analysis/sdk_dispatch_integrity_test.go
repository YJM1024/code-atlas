package analysis

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"codeatlas/internal/resource"
	"codeatlas/internal/sdk"
)

func TestDispatchReceiptBoundaries(t *testing.T) {
	client := file{"requests.ts", "fetch('/v6/metrics',\n  {method:'PATCH'})"}
	peer := file{"routes.ts", "router.patch(\n  '/v6/metrics',\n  revise)"}
	for _, tc := range []struct {
		name              string
		localEnd, peerEnd int
		wantLink          bool
	}{
		{"unreadVerb", 1, 3, false},
		{"unreadPath", 2, 1, false},
		{"complete", 2, 3, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := contractSimulation(t, client, peer)
			r.req.MaxDepth = 2
			r.req.SDK = &SDKOptions{}
			r.out.Insight = &Insight{}
			r.seen = map[string]bool{}
			ctx := context.Background()
			convert := func(j sdkJob, f file, end int) Source {
				t.Helper()
				x := r.indexes[j.repo]
				x.original = map[string]string{f.name: f.body}
				digest := readDigest("read", f.name, 1, strings.Split(f.body, "\n")[:end])
				report := sdk.Report{
					Sources:  map[string]sdk.Receipt{"read": {File: f.name, Start: 1, End: end, Hash: digest}},
					Findings: []sdk.Finding{{Text: "核对登记位置", Refs: []string{"read"}}},
				}
				s, err := r.convert(ctx, j, TaskReport{ID: j.repo, Repo: j.repo, Commit: x.repo.Commit}, report)
				if err != nil {
					t.Fatal(err)
				}
				return s
			}
			j := sdkJob{repo: "sim/a", chain: []string{"sim/a"}}
			s := convert(j, client, tc.localEnd)
			if err := r.discover(ctx, j, sdk.Report{}, s); err != nil {
				t.Fatal(err)
			}
			if len(r.queue) != 1 {
				if tc.localEnd == 1 && len(r.queue) == 0 {
					return
				}
				t.Fatalf("expected a single inspection, got %+v", r.queue)
			}
			target := r.queue[0]
			if err := r.connect(target, convert(target, peer, tc.peerEnd)); err != nil {
				t.Fatal(err)
			}
			links := 0
			for _, e := range r.out.Evidence {
				links += len(e.Links)
			}
			if (links > 0) != tc.wantLink {
				t.Fatalf("links=%d (want link %t), candidate=%+v, gaps=%v", links, tc.wantLink, target.routes, r.out.Unknowns)
			}
			if !tc.wantLink && len(r.out.Unknowns) == 0 {
				t.Error("partial read lacks an explicit gap")
			}
		})
	}
}

func TestDispatchIndependentPeers(t *testing.T) {
	const body = "fetch('/assignSlot')\nfetch('/inspectQueue')"
	const first = `router.get('/assignSlot', assign)`
	const second = `router.get('/inspectQueue', inspect)`
	repos := []resource.Repo{checkout(t, "caller", "calls.ts", body), checkout(t, "alpha", "a.ts", first), checkout(t, "beta", "b.ts", second)}
	for _, tc := range []struct {
		name        string
		fail        error
		mayContinue bool
	}{
		{"unavailable", errors.New("missing peer data"), true},
		{"version", resource.ErrVersion, false},
		{"permission", resource.ErrDenied, false},
		{"budget", sdk.ErrBudget, false},
		{"invalid", sdk.ErrInvalid, false},
		{"canceled", context.Canceled, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := Request{Entry: "caller", Repos: repos, Question: "检查两端调用", MaxTasks: 3, SDK: &SDKOptions{MaxCost: 1, MaxTaskCost: 0.25, MaxTools: 8}}
			var calls []string
			req.SDK.Analyzer = sdkFunc(func(ctx context.Context, repo resource.Repo, task sdk.Task, emit func(sdk.Event)) (sdk.Report, error) {
				calls = append(calls, repo.ID)
				if repo.ID == "alpha" {
					return sdk.Report{Calls: 1}, tc.fail
				}
				file, source := "calls.ts", body
				if repo.ID == "beta" {
					file, source = "b.ts", second
				}
				lines := strings.Split(source, "\n")
				cost := 0.01
				return sdk.Report{Calls: 1, Cost: &cost, Tokens: 5, Sources: map[string]sdk.Receipt{"r": {File: file, Start: 1, End: len(lines), Hash: readDigest("r", file, 1, lines)}}, Findings: []sdk.Finding{{Text: "已核对调用位置", Refs: []string{"r"}}}}, nil
			})
			out, err := Analyze(context.Background(), req)
			if !tc.mayContinue {
				if err == nil || len(calls) != 2 || len(out.Rows) > 0 {
					t.Fatalf("fatal failure ignored: err=%v calls=%v rows=%d", err, calls, len(out.Rows))
				}
				return
			}
			if err != nil || strings.Join(calls, ",") != "caller,alpha,beta" || len(out.Sources) != 2 || len(out.TaskReports) != 3 || out.TaskReports[1].Stage != "failed" || out.TaskReports[1].Code != "unavailable" || out.Metrics.Cost != nil || out.Metrics.Tokens != nil || !strings.Contains(fmt.Sprint(out.Unknowns), "alpha") {
				t.Fatalf("other peer lost or missing attempt falsely verified: err=%v calls=%v reports=%+v gaps=%v", err, calls, out.TaskReports, out.Unknowns)
			}
		})
	}
}

func TestDispatchPerExternalGap(t *testing.T) {
	const local = "fetch('/assignSlot')\nfetch('/inspectQueue')"
	r, s := contractSimulation(t, file{"calls.ts", local}, file{"routes.ts", `router.get("/assignSlot",assign)`})
	r.req.MaxDepth = 2
	r.seen = map[string]bool{}
	r.req.Question = "assignSlot inspectQueue"
	s.Steps[0].End = 1
	s.Steps = append(s.Steps, Step{File: "calls.ts", ID: "s2", ReadID: "r2", Kind: "read", Line: 2, End: 2})
	rep := sdk.Report{ExternalCalls: []sdk.Finding{
		{Text: "assignSlot", Refs: []string{"r1"}},
		{Text: "inspectQueue", Refs: []string{"r2"}},
	}}
	if err := r.discover(context.Background(), sdkJob{repo: s.Repo, chain: []string{s.Repo}}, rep, s); err != nil {
		t.Fatal(err)
	}
	if len(r.queue) != 1 || !strings.Contains(r.queue[0].entry, "assignSlot") {
		t.Fatalf("jobs=%+v", r.queue)
	}
	if !strings.Contains(fmt.Sprint(r.out.Unknowns), "inspectQueue") {
		t.Errorf("matched route hid another external call: %v", r.out.Unknowns)
	}
}

func TestDispatchInspectSchemaSymbols(t *testing.T) {
	const caller = "const action = updateOrbitParams\nconst field = highPrecisionEpoch"
	for _, tc := range []struct {
		name string
		end  int
		deny bool
		want int
	}{
		{"complete", 2, false, 2},
		{"partial", 1, false, 1},
		{"denied", 2, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, s := contractSimulation(t, file{"call.ts", caller},
				file{"a.py", "update_orbit_params = Mutation.Field()"},
				file{"b.py", "high_precision_epoch = IntegerField()"},
				file{"not_a_match.py", "note = 'high_precision_epoch'"})
			r.req.SDK = &SDKOptions{}
			if tc.deny {
				r.req.SDK.Deny = map[string][]string{"sim/c": {"b.py"}}
			}
			r.req.MaxDepth, r.req.MaxTasks = 2, 3
			r.seen = map[string]bool{}
			s.Steps[0].End = tc.end
			err := r.discover(context.Background(), sdkJob{repo: s.Repo, chain: []string{s.Repo}}, sdk.Report{}, s)
			if err != nil || len(r.queue) != tc.want || len(r.out.Unknowns) == 0 {
				t.Fatalf("jobs=%v, gaps=%v, err=%v", r.queue, r.out.Unknowns, err)
			}
			for _, job := range r.queue {
				if job.repo == "sim/d" || job.via != "符号补查" || len(job.routes) == 0 || !job.routes[0].weak {
					t.Errorf("unexpected candidate %+v", job)
				}
			}
		})
	}
}

func TestDispatchDepthListsEachPeer(t *testing.T) {
	r, s := contractSimulation(t, file{"calls.ts", "fetch('/assignSlot')\nfetch('/inspectQueue')"}, file{"r.ts", `router.get("/assignSlot",assign)`}, file{"q.ts", `router.get("/inspectQueue",inspect)`})
	r.req.Question = "assignSlot inspectQueue"
	r.req.MaxDepth = 1
	r.seen = map[string]bool{}
	if err := r.discover(context.Background(), sdkJob{repo: s.Repo, chain: []string{"prior", s.Repo}}, sdk.Report{}, s); err != nil {
		t.Fatal(err)
	}
	if len(r.queue) != 0 {
		t.Fatalf("depth exceeded: %+v", r.queue)
	}
	for _, repo := range []string{"sim/b", "sim/c"} {
		if !strings.Contains(fmt.Sprint(r.out.Unknowns), repo) {
			t.Errorf("lost peer %s in %v", repo, r.out.Unknowns)
		}
	}
}

func TestDispatchFocusSignals(t *testing.T) {
	for _, tc := range []struct {
		name, question string
		chain          []string
		gaps           []string
		want           string
	}{
		{"genericVerb", "POST 的处理方式", []string{"start"}, nil, ""},
		{"noIdentifier", "查询该记录的变化", []string{"start"}, nil, ""},
		{"explicitEntry", "follow reviseSample", []string{"start"}, nil, "measure"},
		{"deepUnresolved", "读取变化", []string{"prior", "start"}, []string{"reviseSample"}, "measure"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &sdkRun{req: Request{Question: tc.question}, out: &Result{}}
			choices := []*possible{
				{repo: "archive", entry: "http POST /sendMemo", direction: "正查", priority: 4},
				{repo: "measure", entry: "http POST /reviseSample", direction: "正查", priority: 4},
			}
			picked := r.focus(sdkJob{chain: tc.chain}, sdk.Report{UnresolvedItems: tc.gaps}, choices)
			if tc.want == "" {
				if len(picked) != 0 {
					t.Errorf("ambiguous read arbitrarily expanded %d peers", len(picked))
				}
			} else if len(picked) != 1 || picked[0].repo != tc.want {
				t.Errorf("expected only %s, got %v", tc.want, picked)
			}
			if len(r.out.Unknowns) == 0 {
				t.Errorf("deferred alternatives disappeared")
			}
		})
	}
}

func TestDispatchParaphrasedCallsOnOneReceipt(t *testing.T) {
	for _, tc := range []struct {
		body    string
		wantGap bool
	}{
		{`router.get('/calibrate', adjust)`, true},
		{"router.get('/calibrate', adjust)\nrouter.get('/nextMeasurement', poll)", false},
	} {
		r, s := contractSimulation(t, file{"call.ts", "fetch('/calibrate')\nfetch('/nextMeasurement')"}, file{"listen.ts", tc.body})
		r.req.MaxDepth = 2
		r.req.MaxTasks = 2
		r.req.Question = "calibrate nextMeasurement"
		r.seen = map[string]bool{}
		rep := sdk.Report{ExternalCalls: []sdk.Finding{{Text: "读校准参数", Refs: []string{"r1"}}, {Text: "加载下一次测定", Refs: []string{"r1"}}}}
		err := r.discover(context.Background(), sdkJob{repo: s.Repo, chain: []string{s.Repo}}, rep, s)
		if err != nil || len(r.queue) != 1 || strings.Contains(fmt.Sprint(r.out.Unknowns), "nextMeasurement") != tc.wantGap {
			t.Fatalf("unexpected jobs=%+v gaps=%v err=%v", r.queue, r.out.Unknowns, err)
		}
	}
}

func TestSDKProgressKeepsHighWaterMark(t *testing.T) {
	var p TaskReport
	for _, v := range []float64{.03, .17, .01} {
		p.update(1, 50, 1, int(v*1000), &v)
	}
	if p.Tokens == nil || *p.Tokens != 170 || p.Cost == nil || *p.Cost != .17 {
		t.Fatal(p)
	}
}

package analysis

import (
	"codeatlas/internal/sdk"
	"testing"
)

func TestFocusedDispatch(t *testing.T) {
	r := &sdkRun{req: Request{Question: "trace FetchLedger", Hints: []string{"FetchLedger"}}, out: &Result{}}
	a := &possible{entry: "grpc Search.FetchLedger", repo: "core", direction: "正查"}
	b := &possible{entry: "http GET /unrelated", repo: "other", priority: 9}
	picked := r.focus(sdkJob{chain: []string{"caller"}}, sdk.Report{}, []*possible{b, a})
	if len(picked) != 1 || picked[0] != a || len(r.out.Unknowns) == 0 {
		t.Fatal("bad priority, deferred target disappeared")
	}
	if got := r.focus(sdkJob{chain: []string{"caller", "core"}}, sdk.Report{}, []*possible{b}); len(got) != 0 {
		t.Fatal("unrelated next hop")
	}
	r.req.Hints = []string{"fetchLedger", "unrelated"}
	if got := r.focus(sdkJob{chain: []string{"caller"}}, sdk.Report{}, []*possible{a, b}); len(got) != 2 {
		t.Fatal("lost required targets")
	}
}

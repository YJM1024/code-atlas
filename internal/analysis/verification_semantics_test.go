package analysis

import (
	"context"
	"strings"
	"testing"

	"codeatlas/internal/sdk"
)

// Use the production receipt path so removing comments and restricting access
// to literals cannot accidentally turn an unsupported assertion into a match.
func verifyReceiptClaims(t *testing.T, file, body string, claims ...string) *Result {
	t.Helper()
	lines := strings.Split(body, "\n")
	r := sdkRun{
		req:     Request{SDK: &SDKOptions{}},
		out:     &Result{Insight: &Insight{}, ReviewRequired: true},
		indexes: map[string]*index{"local": {original: map[string]string{file: body}}},
	}
	report := sdk.Report{Sources: map[string]sdk.Receipt{
		"ref": {File: file, Start: 1, End: len(lines), Hash: readDigest("ref", file, 1, lines)},
	}}
	for _, claim := range claims {
		report.Findings = append(report.Findings, sdk.Finding{Text: claim, Refs: []string{"ref"}})
	}
	_, err := r.convert(context.Background(), sdkJob{repo: "local", entry: "check"}, TaskReport{Repo: "local", ID: "t1", Commit: "fixed"}, report)
	if err != nil {
		t.Fatal(err)
	}
	if !r.out.ReviewRequired || len(r.out.Insight.Checks) != len(claims) || len(r.out.Evidence) != len(claims) {
		t.Fatalf("missing manual review or claim-level evidence: %+v", r.out.Insight)
	}
	for i, check := range r.out.Insight.Checks {
		if check.Evidence == "" || check.Evidence != r.out.Evidence[i].ID || check.Repo != "local" || check.Code == "" || check.Detail == "" {
			t.Fatalf("unlinked check: %+v", check)
		}
	}
	return r.out
}

func TestVerificationSemantics(t *testing.T) {
	for _, tc := range []struct {
		name, file, source, supported, unsupported string
	}{
		{"return-phrase", "rule.go", "if count > 12 { return false }", "count > 12 时返回值为 false", "count > 12 时返回值为 true"},
		{"inverted-guard", "rule.go", "if 12 < count { return true }", "count > 12 时返回 true", "count >= 12 时返回 true"},
		{"inverted-claim", "rule.go", "if temp <= -3 { return -7 }", "-3 >= temp 时返回 -7", "-3 > temp 时返回 -7"},
		{"local-constant", "rule.go", "if depth >= 4 { reply := 19; return reply }", "depth >= 4 时返回 19", "depth >= 4 时返回 4"},
		{"boolean", "rule.go", "if active { return false }; return true", "active 为真时返回 false", "active 为真时返回 true"},
		{"negated-boolean", "rule.go", "if !active { return true }; return false", "active 为假时返回 true", "active 为假时返回 false"},
		{"string-guard", "rule.go", `if phase == "cold" { return "hold" }; return "run"`, `phase == "cold" 时返回 "hold"`, `phase == "cold" 时返回 "run"`},
		{"python-string", "rule.py", "if mode == 'idle':\n    return 'sleep'\nreturn 'wake'", "mode == 'idle' 时返回 'sleep'", "mode == 'ready' 时返回 'sleep'"},
		{"receiver", "rule.go", "sink.Send(item)", "sink.Send(item)", "queue.Send(item)"},
		{"argument", "rule.go", "sink.Send(item)", "sink.Send(item)", "sink.Send(other)"},
		{"argument-order", "Rule.java", "out.write(key, value);", "out.write(key, value)", "out.write(value, key)"},
		{"call-instance", "rule.go", `sink.Send("first", 2); sink.Send("next", 3)`, `sink.Send("next", 3)`, `sink.Send("first", 3)`},
		{"comment", "rule.go", "dst.Put(one) // dst.Put(two)", "dst.Put(one)", "dst.Put(two)"},
		{"quoted-call", "rule.go", `dst.Put("dst.Put(two)")`, `dst.Put("dst.Put(two)")`, "dst.Put(two)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, c := range []struct{ claim, want string }{{tc.supported, "review"}, {tc.unsupported, "blocked"}} {
				out := verifyReceiptClaims(t, tc.file, tc.source, c.claim)
				got := out.Insight.Checks[0]
				if got.State != c.want || (len(out.Unknowns) > 0) != (c.want == "blocked") {
					t.Errorf("%q: want %s, got %+v, unknowns=%v", c.claim, c.want, got, out.Unknowns)
				}
			}
		})
	}
}

func TestVerificationConflictingFindings(t *testing.T) {
	for _, claims := range [][]string{
		{"visible 为真时返回 true", "visible 为真时返回 false"},
		{"visible 为真时返回 false", "visible 为真时返回 true"},
	} {
		out := verifyReceiptClaims(t, "rule.go", "if visible { return true }; return false", claims...)
		for i, check := range out.Insight.Checks {
			if strings.HasSuffix(claims[i], "false") {
				if check.State != "blocked" || len(out.Unknowns) == 0 || !strings.Contains(strings.Join(out.Unknowns, "\n"), check.Evidence) {
					t.Errorf("contradiction has no evidence-specific blocker: %+v", out.Insight.Checks)
				}
			} else if check.State != "review" {
				t.Errorf("supported branch should still require review: %+v", check)
			}
		}
	}
}

func TestVerificationDoesNotJoinUnrelatedFacts(t *testing.T) {
	for _, tc := range []struct {
		claim    string
		receipts []string
	}{
		{"ready 为真时返回 false", []string{"if ready {", "return false }"}},
		{"depth > 3 时返回 7", []string{"if depth > 3 { n := 7; n = 9; return n }"}},
		{"depth > 3 时返回 7", []string{"if depth > 3 { n := 7;", "return n }"}},
		{"sink.Write(left, right)", []string{"sink.Write(left, other)", "sink.Write(other, right)"}},
		{"sink.Write(left, right)", []string{"sink.Write(left,", "right)"}},
		{"pending 为真时返回 true", []string{"if pending { return true }", "if pending { return false }"}},
		{`status == "open" 时返回 "accepted"`, []string{`if status == "open" { return "pending" }`, `if status == "done" { return "accepted" }`}},
	} {
		if got := inspectClaim(tc.claim, tc.receipts); got.State != "blocked" {
			t.Errorf("%q: unsupported pairing %+v", tc.claim, got)
		}
	}
}

func TestVerificationKeepsLiteralsOpaque(t *testing.T) {
	const body = `if tag == "private-marker" { return "if ready { return true }" }`
	s := verificationText("rule.go", []string{body})
	if strings.Contains(s, "private-marker") || strings.Contains(s, "ready") {
		t.Fatal("literal content leaked into verification material")
	}
	if check := inspectPreparedClaim("ready 为真时返回 true", []string{s}); check.State != "blocked" {
		t.Errorf("literal treated as code: %+v", check)
	}
}

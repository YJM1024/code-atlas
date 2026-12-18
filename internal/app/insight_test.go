package app

import (
	"codeatlas/internal/analysis"
	"strings"
	"testing"
)

// An old or edited client can omit the general unknown list. The host must
// independently prevent release of a conclusion with an unresolved check.
func TestReviewBlockerSurvivesMissingUnknowns(t *testing.T) {
	r := analysis.Result{Insight: &analysis.Insight{Checks: []analysis.Check{
		{State: "blocked", Evidence: "e-1", Detail: "比较边界缺少原文支持"},
	}}}
	for _, issue := range validateResult(Environment{}, r) {
		if strings.Contains(issue, "未解决的引证问题 e-1") {
			return
		}
	}
	t.Fatal("missing server-side release blocker")
}

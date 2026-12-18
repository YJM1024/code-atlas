package analysis

import "testing"

func TestIndependentReview(t *testing.T) {
	// The other endpoint uses the same number but has the opposite outcome.
	const src = "if total < 9 { return false }\nif quota < 9 { return true }\nstore.Write(x)"
	for _, test := range []struct{ label, text, state string }{
		{"boundary", "total <= 9 时返回 false", "blocked"},
		{"subject", "size < 9 时返回 false", "blocked"},
		{"reversed", "total < 9 时返回 true", "blocked"},
		{"negation", "total < 9 时不会返回 false", "blocked"},
		{"different-object", "cache.Write(x)", "blocked"},
		{"runtime", "事务已提交", "blocked"},
		{"universal", "只有一个调用者", "blocked"},
		{"positive", "total < 9 时返回 false", "review"},
		{"other", "quota < 9 时返回 true", "review"},
		{"object", "store.Write(x)", "review"},
	} {
		t.Run(test.label, func(t *testing.T) {
			got := inspectClaim(test.text, []string{src})
			if got.State != test.state {
				t.Fatalf("%s: %+v", test.label, got)
			}
		})
	}
}

func TestReviewDoesNotCrossReceipts(t *testing.T) {
	for _, src := range []string{"if !(x > 3) { return true }", "if other || x > 3 { return true }", "if x > 3 { return true && other }"} {
		if got := inspectClaim("x > 3 时返回 true", []string{src}); got.State != "blocked" {
			t.Fatalf("unsafe pairing: %s -> %+v", src, got)
		}
	}
	if inspectClaim("x > 3 时返回 true", []string{"if x > 3 {", "return true"}).State != "blocked" {
		t.Fatal("disjoint evidence")
	}
	if inspectClaim("x > 3 时返回 true", []string{"if x > 3 {\n return true\n}"}).State == "blocked" {
		t.Fatal("contiguous proof rejected")
	}
}

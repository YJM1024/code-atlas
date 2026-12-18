package analysis

import (
	"codeatlas/internal/sdk"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// A broad read can cover unrelated contracts. Prefer direct identifiers,
// then shared identifier components. A rank is never evidence of binding.
var identifierPart = regexp.MustCompile(`[A-Z]+[a-z]*|[a-z]+|[0-9]+`)

// Protocol and operation tags describe transport, not the user's target.
func transportWord(part string) bool {
	switch strings.ToLower(part) {
	case "http", "https", "grpc", "graphql", "thrift", "get", "post", "put", "head", "patch", "delete", "options", "mutation", "query", "subscription":
		return true
	}
	return false
}

func features(s string) map[string]bool {
	words := map[string]bool{}
	for _, part := range identifierPart.FindAllString(s, 128) {
		if len(part) >= 4 && !transportWord(part) {
			words[strings.ToLower(part)] = true
		}
	}
	return words
}

func (r *sdkRun) focus(job sdkJob, rep sdk.Report, choices []*possible) []*possible {
	if len(choices) == 0 {
		return nil
	}
	if choices[0].direction == "符号补查" && r.req.MaxTasks > 0 && len(r.queue) >= r.req.MaxTasks {
		r.contractGap("本轮任务额度已用于已有目标，未展开符号补查")
		return nil
	}
	if len(choices) == 1 && len(job.chain) <= 1 {
		return choices
	}
	type score struct{ focus, priority, specificity int }
	rank := make(map[*possible]score, len(choices))
	target := strings.Join(r.req.Hints, " ") + " " + r.req.Question
	words := features(target)
	needs := features(strings.Join(rep.UnresolvedItems, " "))
	for _, c := range choices {
		f := 0
		for _, hint := range r.req.Hints {
			if len(hint) > 2 && !transportWord(hint) && strings.Contains(strings.ToLower(c.entry), strings.ToLower(hint)) {
				f += 4
			}
		}
		parts := features(c.entry)
		// Some path segments flatten a compound identifier to lowercase.
		// Match its components without requiring the same case or separators.
		flat := strings.ToLower(strings.Join(identifierPart.FindAllString(c.entry, 128), ""))
		for part := range words {
			if !parts[part] && len(part) >= 5 && strings.Contains(flat, part) {
				f++
			}
		}
		for part := range parts {
			if words[part] {
				f++
			}
			if needs[part] {
				f++
			}
		}
		rank[c] = score{f, c.priority, min(len(parts), 3)}
	}
	sort.SliceStable(choices, func(i, j int) bool {
		a, b := rank[choices[i]], rank[choices[j]]
		if a.focus != b.focus {
			return a.focus > b.focus
		}
		if a.priority != b.priority {
			return a.priority > b.priority
		}
		if a.specificity != b.specificity {
			return a.specificity > b.specificity
		}
		if choices[i].repo != choices[j].repo {
			return choices[i].repo < choices[j].repo
		}
		return choices[i].entry < choices[j].entry
	})
	// Prefer identified targets. At the entry, if no identifier separates
	// peers, use available slots for distinct evidence-backed inspections
	// without asserting that any one is the main path.
	var follow []*possible
	peers := map[string]bool{}
	slots := max(0, r.req.MaxTasks-len(r.queue))
	ambiguous := rank[choices[0]].focus == 0 && len(job.chain) <= 1
	if ambiguous {
		r.contractGap("多个候选与已读代码有关，尚无法确定问题对应的主路径")
		// If no explicit budget remains, a uniquely more descriptive endpoint
		// can still be proposed. The host enforces task and cost limits before
		// opening it. A tie cannot be resolved by repository order alone.
		if len(choices) > 1 && rank[choices[0]] != rank[choices[1]] {
			slots = max(1, slots)
		}
	}
	for i, c := range choices {
		targeted := rank[c].focus > 0 && c.direction != "符号补查"
		inspect := len(job.chain) <= 1 && len(follow) < slots && !peers[c.repo] && (ambiguous || c.direction == "符号补查")
		if targeted || inspect {
			follow = append(follow, c)
			peers[c.repo] = true
			continue
		}
		if len(choices) <= 8 || i < 8 {
			r.out.Unknowns = append(r.out.Unknowns, fmt.Sprintf("%s · %s 待补查，现有线索不足以证明属于主路径", c.repo, c.entry))
		}
	}
	if len(choices) > 8 && len(follow) < len(choices) {
		r.out.Unknowns = append(r.out.Unknowns, fmt.Sprintf("共有 %d 条未展开的候选，须确认调查范围", len(choices)-len(follow)))
	}
	return follow
}

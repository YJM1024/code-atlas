package analysis

import (
	"codeatlas/internal/raa"
	"regexp"
	"strings"
)

var (
	broadClaim    = regexp.MustCompile(`(?i)只有|必然|始终|唯一|所有路径|绝不会|肯定会|一定会|\b(always|never|only|guaranteed)\b`)
	observedClaim = regexp.MustCompile(`(?i)已(经)?(实际执行|部署|生效|提交|到账|落库|送达|消费完成)|\b(has been committed|already persisted|successfully delivered)\b`)
	memberCall    = regexp.MustCompile(`\b([A-Za-z_]\w*(?:\.[A-Za-z_]\w*)+)\s*\(`)
)

// inspectClaim is a conservative counterexample filter, not a model grade.
// It has no oracle, knowledge of the repository or authority to approve.
func inspectClaim(text string, snippets []string) Check {
	prepared := make([]string, len(snippets))
	for i, s := range snippets {
		prepared[i] = verificationText("", []string{s})
	}
	return inspectPreparedClaim(text, prepared)
}

func inspectPreparedClaim(text string, snippets []string) Check {
	reject := func(code, msg string) Check { return Check{State: "blocked", Code: code, Detail: msg} }
	if len(snippets) == 0 {
		return reject("missing", "缺少对应读取回执")
	}
	if observedClaim.MatchString(text) {
		return reject("runtime", "静态材料无法确认运行后果，需实际回执")
	}
	if broadClaim.MatchString(text) {
		return reject("scope", "排他判断缺少完整的搜索范围和其他分支排除依据")
	}
	claim := wordsToSigns.Replace(verificationLiterals("", text))
	claim = reviewBooleanWords.ReplaceAllStringFunc(claim, func(v string) string {
		m := reviewBooleanWords.FindStringSubmatch(v)
		if m[2] == "真" || strings.EqualFold(m[2], "true") {
			return m[1] + " == true"
		}
		return m[1] + " == false"
	})
	calls := verificationCalls(claim)
	guards := reviewComparison.FindAllStringSubmatchIndex(claim, -1)
	exits := guardedReturn.FindAllStringSubmatch(claim, -1)
	if len(guards) > 0 && len(exits) > 0 && (len(guards) != 1 || len(exits) != 1) {
		return reject("compound", "多个条件与出口须拆开逐项查证")
	}
	var sources []string
	for _, s := range snippets {
		if len(calls) != 0 {
			for method, sites := range verificationCalls(s) {
				for args := range sites {
					delete(calls[method], args)
				}
			}
		}
		sources = append(sources, normalizeBooleanGuard(s))
	}
	for _, args := range calls {
		if len(args) != 0 {
			return reject("receiver", "引文未在同一次调用中显示所述接收者、方法和参数")
		}
	}
	for _, span := range guards {
		want := reviewCondition(claim, span)
		found := false
		values := map[string]bool{}
		for _, s := range sources {
			for _, pos := range reviewComparison.FindAllStringSubmatchIndex(s, -1) {
				if reviewCondition(s, pos) != want {
					continue
				}
				found = true
				if v := branchExit(s, pos); v != "" {
					values[v] = true
				}
			}
		}
		if !found {
			return reject("predicate", "引文缺少同一对象、比较符和比较值")
		}
		if len(exits) == 0 {
			continue
		}
		if len(values) > 1 {
			return reject("conflict", "同一条件存在不同返回值，需区分具体分支")
		}
		if exits[0][1] != "" || !values[strings.ToLower(exits[0][2])] {
			return reject("branch", "条件和返回值未在同一已读分支中配对")
		}
	}
	if len(guards) == 0 {
		for _, exit := range exits {
			ok := false
			for _, s := range sources {
				for _, m := range reviewLiteralReturn.FindAllStringSubmatch(s, -1) {
					if strings.EqualFold(m[1], exit[2]) {
						ok = true
					}
				}
			}
			if !ok || exit[1] != "" {
				return reject("exit", "返回值或否定关系缺少直接支持")
			}
		}
	}
	return Check{State: "review", Code: "scope-review", Detail: "请核对条件、对象、跳过路径和调用者对结果的使用。"}
}

func (r *sdkRun) verifyFinding(repo, eid, text string, ids []string, materials map[string]string) {
	snippets := make([]string, 0, len(ids))
	for _, id := range ids {
		if s, ok := materials[id]; ok {
			snippets = append(snippets, s)
		}
	}
	c := inspectPreparedClaim(text, snippets)
	c.Repo, c.Evidence = repo, eid
	r.out.Insight.Checks = append(r.out.Insight.Checks, c)
	if c.State == "blocked" {
		r.out.Unknowns = append(r.out.Unknowns, eid+" · "+c.Detail)
	}
}

// Keep receipts separate. Only visible lines can contribute to a claim.
// Remove language-specific comments before comparing literal fingerprints.
func verificationText(file string, lines []string) string {
	clean := make([]string, len(lines))
	for i, l := range lines {
		clean[i] = raa.VisibleLine(l)
	}
	return verificationLiterals(file, strings.Join(clean, "\n"))
}

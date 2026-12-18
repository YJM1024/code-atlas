package app

import (
	"codeatlas/internal/analysis"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// Every record has a stable identity and its own monotonically increasing
// version. References retain the exact target version, including across gaps.
func requirements(d Design) []Requirement {
	var out []Requirement
	index := map[string]int{}
	for _, q := range d.all() {
		var parent, path string
		add := func(id, title string) {
			if _, found := index[id]; !found {
				if parent != "" {
					i := index[parent]
					out[i].Children = append(out[i].Children, id)
				}
				index[id] = len(out)
				out = append(out, Requirement{ID: id, Title: title})
			}
			parent = id
		}
		for _, part := range strings.Split(q.Group, "/") {
			name := strings.TrimSpace(part)
			if name == "" {
				continue
			}
			path += "/" + name
			add("G-"+hash(path)[:20], name)
		}
		add("R-"+q.ID, q.Question)
		out[index[parent]].Conclusions = []string{q.claim()}
	}
	return out
}
func rootsOf(reqs []Requirement) []string {
	child := map[string]bool{}
	for _, r := range reqs {
		for _, c := range r.Children {
			child[c] = true
		}
	}
	var roots []string
	for _, r := range reqs {
		if !child[r.ID] {
			roots = append(roots, r.ID)
		}
	}
	return roots
}
func validateTree(roots, conclusions []string, reqs []Requirement, allowed ...string) error {
	answered := map[string]bool{}
	if allowed == nil {
		allowed = []string{"C1"}
	}
	nodes := map[string]Requirement{}
	for _, r := range reqs {
		if _, found := nodes[r.ID]; found || blank(r.ID) || blank(r.Title) {
			return invalid("重复或空需求 " + r.ID)
		}
		nodes[r.ID] = r
	}
	seen := map[string]int{}
	var visit func(string, []string, []string) error
	visit = func(id string, children, answers []string) error {
		if (len(children) > 0) == (len(answers) > 0) {
			return invalid(id + " 必须恰有一类直接子项")
		}
		for _, c := range answers {
			if answered[c] || !slices.Contains(allowed, c) {
				return invalid(id + " 引用了不存在的结论 " + c)
			}
			answered[c] = true
		}
		for _, k := range children {
			r, ok := nodes[k]
			if !ok {
				return invalid(id + " 找不到子需求 " + k)
			}
			if seen[k] == 1 {
				return invalid(id + " 需求循环 " + k)
			}
			if seen[k] == 2 {
				return invalid("需求被重复挂载 " + k)
			}
			seen[k] = 1
			if err := visit(k, r.Children, r.Conclusions); err != nil {
				return err
			}
			seen[k] = 2
		}
		return nil
	}
	if err := visit("场景", roots, conclusions); err != nil {
		return err
	}
	if len(answered) != len(allowed) || len(nodes) == 0 || len(seen) != len(nodes) {
		return invalid("缺少可回溯的需求")
	}
	return nil
}
func selectColumns(result *analysis.Result, selected []string) error {
	if len(selected) == 0 {
		return nil
	}
	columns := []analysis.Column{}
	for _, name := range selected {
		i := slices.IndexFunc(result.Columns, func(c analysis.Column) bool { return c.ID == name })
		if i < 0 {
			return invalid("未找到已确认的结果列 " + name)
		}
		columns = append(columns, result.Columns[i])
	}
	result.Columns = columns
	for _, row := range result.Rows {
		for k := range row.Cells {
			if !slices.Contains(selected, k) {
				delete(row.Cells, k)
				delete(row.Evidence, k)
			}
		}
	}
	return nil
}

func entities(f Fact) (map[string]any, map[string][]string) {
	content := map[string]any{}
	refs := map[string][]string{}
	for _, req := range f.Requirements {
		key := "requirement:" + req.ID
		content[key] = req
		for _, id := range req.Children {
			refs[key] = append(refs[key], "requirement:"+id)
		}
		for _, id := range req.Conclusions {
			refs[key] = append(refs[key], "conclusion:"+id)
		}
	}
	for _, c := range f.Conclusions {
		claim := "conclusion:" + c.ID
		r := c.Result
		content[claim] = []any{r.Summary, r.SummaryEvidence, r.Columns, r.Rows, c.Title, f.Design.Inputs, f.Env.Inputs}
		add := func(ids []string) {
			for _, id := range ids {
				refs[claim] = append(refs[claim], "evidence:"+id)
			}
		}
		add([]string{r.SummaryEvidence})
		for _, col := range r.Columns {
			add(col.Evidence)
		}
		for _, row := range r.Rows {
			for _, ids := range row.Evidence {
				add(ids)
			}
		}
		for _, e := range r.Evidence {
			key := "evidence:" + e.ID
			content[key] = e
			for _, id := range e.Sources {
				refs[key] = append(refs[key], "source:"+id)
			}
		}
		for _, src := range r.Sources {
			content["source:"+src.ID] = src
		}
	}
	return content, refs
}
func assignVersions(f *Fact, history []Fact) {
	data, edges := entities(*f)
	f.Versions = map[string]int{}
	f.Refs = map[string]map[string]int{}
	previous := map[string]any{}
	max := map[string]int{}
	for _, old := range history {
		items, _ := entities(old)
		for key, num := range old.Versions {
			if num >= max[key] {
				max[key] = num
				previous[key] = []any{items[key], old.Refs[key]}
			}
		}
	}
	active := map[string]bool{}
	var visit func(string) int
	visit = func(key string) int {
		if n := f.Versions[key]; n > 0 {
			return n
		}
		if active[key] || data[key] == nil {
			return 0
		}
		active[key] = true
		if len(edges[key]) > 0 {
			refs := map[string]int{}
			for _, child := range edges[key] {
				refs[child] = visit(child)
			}
			f.Refs[key] = refs
		}
		v := max[key]
		if v == 0 || hash(previous[key]) != hash([]any{data[key], f.Refs[key]}) {
			v++
		}
		f.Versions[key] = v
		return v
	}
	for k := range data {
		visit(k)
	}
	f.Entities = fields(*f)
}
func validateReferences(f Fact, history []Fact) error {
	_, edges := entities(f)
	for key, targets := range edges {
		for _, dst := range targets {
			n := f.Refs[key][dst]
			if n <= 0 || f.Versions[dst] != n {
				return invalid(key + " 引用未解析 " + dst)
			}
			for _, old := range history {
				if old.Versions[key] <= f.Versions[key] && old.Refs[key][dst] > n {
					return fmt.Errorf("%s 对 %s 的引用从 %d 回退到 %d", key, dst, old.Refs[key][dst], n)
				}
			}
		}
	}
	if err := monotone(f.Entities, history); err != nil {
		return err
	}
	if hash(f.Entities) != hash(fields(f)) {
		return invalid("实体版本字段与引用不一致")
	}
	expected := f
	assignVersions(&expected, history)
	if hash(f.Refs) != hash(expected.Refs) || hash(f.Versions) != hash(expected.Versions) {
		return invalid("实体版本、内容或引用与历史不符")
	}
	return nil
}
func validateFact(f Fact, history []Fact) []string {
	var issues []string
	qs := f.Design.all()
	allowed := make([]string, len(qs))
	for i, q := range qs {
		allowed[i] = q.claim()
	}
	if len(qs) != len(f.Conclusions) || len(f.Conclusions) == 0 || hash(f.Result) != hash(f.Conclusions[0].Result) {
		issues = append(issues, "概述或明细与主问题的分析快照不符")
	}
	if err := validateTree(rootsOf(f.Requirements), nil, f.Requirements, allowed...); err != nil {
		issues = append(issues, err.Error())
	}
	if hash(f.Requirements) != hash(requirements(f.Design)) {
		issues = append(issues, "需求与设计不符")
	}
	if err := validateReferences(f, history); err != nil {
		issues = append(issues, err.Error())
	}
	seen := map[string]bool{}
	for i, c := range f.Conclusions {
		if i >= len(qs) || c.ID != qs[i].claim() || c.Title != qs[i].Question {
			issues = append(issues, "结论对应的问题不符 "+c.ID)
		}
		for _, src := range c.Result.Sources {
			if seen["s:"+src.ID] {
				issues = append(issues, "来源标识冲突 "+src.ID)
			}
			seen["s:"+src.ID] = true
		}
		for _, e := range c.Result.Evidence {
			if seen["e:"+e.ID] {
				issues = append(issues, "证据标识冲突 "+e.ID)
			}
			seen["e:"+e.ID] = true
		}
		for _, msg := range validateResult(f.Env, c.Result) {
			issues = append(issues, c.ID+" "+msg)
		}
	}
	return issues
}
func validateResult(env Environment, r analysis.Result) []string {
	issues := checkSupport(r)
	issue := func(s string) { issues = append(issues, s) }
	if blank(r.Summary) || len(r.Rows) == 0 || len(r.Columns) == 0 {
		issue("缺少可复核的结论表")
	}
	if r.Insight != nil {
		for _, check := range r.Insight.Checks {
			if check.State == "blocked" {
				issue("未解决的引证问题 " + check.Evidence + " · " + check.Detail)
			}
		}
	}
	if len(r.Unknowns) > 0 {
		issue("存在未解决的分析缺口，请复核后重做")
	}
	repos := map[string]string{}
	for _, p := range env.Repos {
		repos[p.ID] = p.Commit
	}
	sources := map[string]analysis.Source{}
	for _, src := range r.Sources {
		for _, repo := range env.Repos {
			if src.Repo == repo.ID && (src.Time != repo.Time || src.URL != repo.URL) {
				issue("来源提交时间或地址不符 " + src.ID)
			}
		}
		if _, exists := sources[src.ID]; exists || blank(src.ID) || blank(src.Entry) || blank(src.Commit) || repos[src.Repo] != src.Commit || len(src.Steps) == 0 {
			issue("来源未固定到有效仓库、提交与入口 " + src.ID)
		}
		steps := map[string]bool{}
		for _, step := range src.Steps {
			if steps[step.ID] || blank(step.ID) || step.Line < 1 || step.End < step.Line || !filepath.IsLocal(step.File) || blank(step.Detail) || strings.Contains(step.ID, "/") {
				issue("来源步骤无效 " + src.ID + "/" + step.ID)
			}
			steps[step.ID] = true
		}
		for _, step := range src.Steps {
			if step.Parent != "" && !steps[step.Parent] {
				issue("步骤父级无效 " + step.ID)
			}
		}
		sources[src.ID] = src
	}
	evidence := map[string]bool{}
	for _, e := range r.Evidence {
		if evidence[e.ID] || blank(e.ID) || blank(e.Detail) || len(e.Sources) == 0 {
			issue("证据不完整 " + e.ID)
		}
		evidence[e.ID] = true
		steps := map[string]bool{}
		targets := map[string]bool{}
		for _, sid := range e.Sources {
			src, ok := sources[sid]
			if !ok {
				issue(e.ID + " 找不到来源 " + sid)
				continue
			}
			targets[src.Repo] = true
			for _, step := range src.Steps {
				steps[sid+"/"+step.ID] = true
			}
		}
		if len(targets) > 1 && len(e.Links) == 0 {
			issue(e.ID + " 缺少跨仓调用与返回连接")
		}
		for _, l := range e.Links {
			if !steps[l.From] || !steps[l.To] || blank(l.Detail) {
				issue(e.ID + " 连接不在该证据来源中 " + l.From + " → " + l.To)
			}
		}
	}
	cols, rows := map[string]bool{}, map[string]bool{}
	for _, col := range r.Columns {
		if cols[col.ID] || blank(col.ID) || blank(col.Title) {
			issue("列标识冲突 " + col.ID)
		}
		cols[col.ID] = true
	}
	for _, row := range r.Rows {
		if rows[row.ID] || blank(row.ID) {
			issue("行标识冲突 " + row.ID)
		}
		rows[row.ID] = true
		for k := range row.Cells {
			if !cols[k] {
				issue("值对应的列不存在 " + k)
			}
		}
		for k := range row.Evidence {
			if k != "" && k != "*" && !cols[k] {
				issue("引用不存在的列 " + k)
			}
		}
		for _, col := range r.Columns {
			key := row.ID + "/" + col.ID
			ids := append(slices.Clone(col.Evidence), row.Evidence[col.ID]...)
			ids = append(ids, row.Evidence[""]...)
			ids = append(ids, row.Evidence["*"]...)
			if blank(row.Cells[col.ID]) || len(ids) == 0 {
				issue(key + " 缺少值或证据")
			}
			for _, n := range ids {
				if !evidence[n] {
					issue(key + " 不可直接引用来源或未知证据 " + n)
				}
			}
		}
	}
	return issues
}
func digest(f Fact) string { f.Digest = ""; return hash(f) }

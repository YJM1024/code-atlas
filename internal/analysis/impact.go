package analysis

import (
	"fmt"
	"slices"
	"strings"
)

var conditionOpAnywhere = pattern(`[<>]=?|[!=]==?|&&|\|\|`)

func flowText(s Source) string {
	var trace []string
	for _, st := range s.Steps {
		if len(s.Steps) > 10 && (st.Kind == "resume" || st.Kind == "call" || st.Kind == "assign" && !conditionOpAnywhere.MatchString(st.Detail)) {
			continue
		}
		if st.Kind == "exit" || st.Kind == "entry" && len(s.Steps) > 1 {
			continue
		}
		trace = append(trace, fmt.Sprintf("L%d %s", st.Line, st.Detail))
		if len(trace) == 8 && len(s.Steps) > 10 {
			trace = append(trace, "其余见步骤")
			break
		}
	}
	if len(trace) == 0 && len(s.Steps) > 10 {
		return flowText(Source{Steps: s.Steps[:10]}) + "，其余见步骤"
	}
	if len(trace) == 0 {
		return s.Steps[0].Detail
	}
	return strings.Join(trace, "，")
}
func (g *graph) summarize(out *Result, inputs map[string]string) {
	if len(out.Sources) == 0 {
		out.Unknowns = append(out.Unknowns, "入口未定位受支持的函数、配置或协议声明")
		return
	}
	out.Columns = []Column{{ID: "repo", Title: "仓库"}, {ID: "entry", Title: "入口"}, {ID: "flow", Title: "静态路径"}, {ID: "peers", Title: "关系线索"}}
	selected := map[string]bool{}
	summary := Evidence{ID: "E-scope", Title: "固定提交的分析范围"}
	for _, s := range out.Sources {
		selected[s.ID] = true
		summary.Sources = append(summary.Sources, s.ID)
	}
	cross := 0
	for _, s := range out.Sources {
		e, ok := g.endpoints[s.ID]
		if !ok || !e.caller {
			continue
		}
		for _, id := range g.protocols[endpoint{e.Lookup, false}] {
			if !selected[id] {
				continue
			}
			peer := g.nodes[id]
			if s.Repo != peer.Repo {
				cross++
			}
			g.edge(s, "step1", peer, "step1", e.label()+" 协议标识相符，仅为候选，版本、部署与实际调用待核")
			// Preserve the actual call and receiving expression in addition to the contract.
			for _, origin := range g.origins[s.ID] {
				if !selected[origin.fn.src.ID] {
					continue
				}
				for _, fn := range g.handlers[id] {
					if !selected[fn.src.ID] {
						continue
					}
					call := origin.call
					if e.Protocol == "message" || e.Protocol == "graphql" || slices.ContainsFunc(s.Steps, func(step Step) bool { return strings.Contains(step.Detail, "单向方法") }) {
						call.resume = ""
					}
					g.call(origin.fn.src, call, fn.src, e.label()+" 对端处理函数候选，实际绑定待核")
				}
			}
		}
	}
	neighbors := map[string][]Link{}
	for _, l := range g.links {
		a, _, _ := strings.Cut(l.From, "/")
		b, _, _ := strings.Cut(l.To, "/")
		if !selected[a] || !selected[b] {
			continue
		}
		summary.Links = append(summary.Links, l)
		neighbors[a] = append(neighbors[a], l)
		neighbors[b] = append(neighbors[b], l)
	}
	for _, s := range out.Sources {
		e := Evidence{ID: "E-" + s.ID, Title: s.Entry, Sources: []string{s.ID}, Links: neighbors[s.ID]}
		var peers []string
		for _, l := range e.Links {
			a, _, _ := strings.Cut(l.From, "/")
			b, _, _ := strings.Cut(l.To, "/")
			peer, dir := b, "→ "
			if a != s.ID {
				peer = a
				dir = "← "
			}
			if slices.Contains(e.Sources, peer) {
				continue
			}
			e.Sources = append(e.Sources, peer)
			if strings.HasPrefix(l.Detail, "共享符号") {
				dir = "仅共享符号 · "
			}
			peers = append(peers, dir+g.nodes[peer].Repo+" · "+g.nodes[peer].Entry)
		}
		if len(peers) == 0 {
			peers = []string{"未定位关联入口"}
		}
		flow := flowText(s)
		for _, step := range s.Steps {
			if conclusion := compareAt(step, inputs); conclusion != "" {
				flow += fmt.Sprintf("。L%d %s。%s", step.Line, step.Detail, conclusion)
			}
		}
		e.Detail = s.Repo + " · " + s.Entry + "。" + flow + "。关联仅表示静态线索。"
		out.Evidence = append(out.Evidence, e)
		out.Rows = append(out.Rows, Row{ID: s.ID, Cells: map[string]string{"repo": s.Repo, "entry": s.Entry, "flow": flow, "peers": strings.Join(peers, "、")}, Evidence: map[string][]string{"*": {e.ID}}})
	}
	summary.Detail = fmt.Sprintf("从%s展开 %d 个入口，跨仓协议候选 %d 对。%s。路径按源码位置列示，未证明动态分派、部署或执行结果。", out.Sources[0].Entry, len(out.Sources), cross, out.Rows[0].Cells["flow"])
	if slices.ContainsFunc(summary.Links, func(l Link) bool { return strings.HasPrefix(l.Detail, "共享符号") }) {
		summary.Detail += " 另按共享符号补查其他仓库，未核实跨仓调用或传值。"
	}
	out.SummaryEvidence = summary.ID
	out.Summary = summary.Detail
	out.Evidence = append(out.Evidence, summary)
}

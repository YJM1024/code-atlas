package analysis

import (
	"codeatlas/internal/resource"
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// graph belongs to one immutable request (question, revision and input map).
// Nodes are distinct entry sites, including repeated invocations of one RPC.
type arc struct{ from, to string }
type callRange struct{ first, last int }
type graph struct {
	orderOf   map[arc]callRange
	nodes     map[string]Source
	order     []string
	rank      map[string]int
	related   map[string][]string
	endpoints map[string]endpoint
	protocols map[endpoint][]string
	links     []Link
	clipped   map[string]bool
	origins   map[string][]site
	handlers  map[string][]*function
}

func newGraph() *graph {
	return &graph{orderOf: map[arc]callRange{}, origins: map[string][]site{}, handlers: map[string][]*function{}, nodes: map[string]Source{}, rank: map[string]int{}, related: map[string][]string{}, endpoints: map[string]endpoint{}, protocols: map[endpoint][]string{}, clipped: map[string]bool{}}
}
func (g *graph) add(s Source) {
	g.order = append(g.order, s.ID)
	g.nodes[s.ID] = s
}
func (g *graph) edge(a Source, step string, b Source, dest, reason string) {
	if a.ID == b.ID {
		return
	}
	for i, st := range a.Steps {
		if st.ID != step || st.Kind != "call" {
			continue
		}
		key := arc{a.ID, b.ID}
		pos := g.orderOf[key]
		if pos.first == 0 || i+1 < pos.first {
			pos.first = i + 1
		}
		pos.last = max(pos.last, i+1)
		g.orderOf[key] = pos
		break
	}
	g.links = append(g.links, Link{a.ID + "/" + step, b.ID + "/" + dest, reason})
	g.related[a.ID] = append(g.related[a.ID], b.ID)
	g.related[b.ID] = append(g.related[b.ID], a.ID)
}
func (g *graph) call(from Source, site callSite, to Source, reason string) {
	g.edge(from, site.step, to, "step1", reason)
	if site.resume == "" {
		return
	}
	for _, s := range to.Steps {
		if s.Kind == "return" {
			g.edge(to, s.ID, from, site.resume, "正常返回值可能进入此表达式，具体分支待核")
		}
	}
}

type site struct {
	fn   *function
	call callSite
}

func (g *graph) local(x *index) {
	defs := map[string][]*function{}
	callers := map[string][]site{}
	files := map[string][]*function{}
	for _, b := range x.bindings {
		g.add(b.src)
		g.endpoints[b.src.ID] = b.endpoint
		g.protocols[b.endpoint] = append(g.protocols[b.endpoint], b.src.ID)
	}
	for _, s := range x.configs {
		g.add(s)
	}
	for _, fn := range x.funcs {
		g.add(fn.src)
		if fn.clipped {
			g.clipped[fn.src.ID] = true
		}
		defs[fn.name] = append(defs[fn.name], fn)
		files[fn.filename] = append(files[fn.filename], fn)
		for _, c := range fn.calls {
			callers[c.name] = append(callers[c.name], site{fn, c})
		}
	}
	for _, fn := range x.funcs {
		for _, c := range fn.calls {
			choices := defs[c.name]
			if len(choices) == 0 || len(choices) > 32 {
				continue
			}
			typ := x.variables[fn.filename][c.receiver]
			if typ != "" {
				for _, d := range choices {
					if d.owner == typ || slices.Contains(x.satisfies[d.owner], typ) {
						g.call(fn.src, c, d.src, "接收者声明为 "+typ+"，匹配 "+d.owner+" 的同名实现，注入配置待核")
					}
				}
				continue
			}
			var same []*function
			for _, d := range choices {
				if d.filename == fn.filename && d.owner == fn.owner && (c.receiver == "" || c.receiver == "this" || c.receiver == "self" || c.receiver == fn.owner) {
					same = append(same, d)
				}
			}
			if len(same) == 1 {
				g.call(fn.src, c, same[0].src, "同文件同作用域的唯一同名定义，重载与动态分派待核")
			} else if len(choices) == 1 {
				g.call(fn.src, c, choices[0].src, "仓内唯一同名定义候选，接收者类型与动态分派待核")
			}
		}
	}
	for _, b := range x.bindings {
		anchor := b.src.Steps[0]
		// For inherited routes, follow the concrete handler rather than the root class.
		for _, st := range b.src.Steps {
			if st.Kind == "call" {
				anchor = st
			}
		}
		if b.caller && anchor.Kind == "binding" {
			for _, hit := range callers[anchor.Function] {
				if hit.call.receiver == "" || len(callers[anchor.Function]) > 24 {
					continue
				}
				g.origins[b.src.ID] = append(g.origins[b.src.ID], hit)
				g.edge(hit.fn.src, hit.call.step, b.src, anchor.ID, "客户端声明与调用方法同名，注入关系待核")
			}
			continue
		}
		if b.caller {
			for _, fn := range files[anchor.File] {
				if fn.first <= anchor.Line && fn.last >= anchor.Line {
					for _, st := range fn.src.Steps {
						if st.Kind == "call" && st.Line == anchor.Line && strings.Contains(st.Detail, anchor.Function+"(") {
							for _, c := range fn.calls {
								if c.step == st.ID {
									g.origins[b.src.ID] = append(g.origins[b.src.ID], site{fn, c})
								}
							}
							g.edge(fn.src, st.ID, b.src, anchor.ID, "同一调用行的协议标识")
							break
						}
					}
				}
			}
			continue
		}
		matches := defs[anchor.Function]
		for _, fn := range matches {
			if fn.filename == anchor.File || len(matches) == 1 {
				g.handlers[b.src.ID] = append(g.handlers[b.src.ID], fn)
				g.edge(b.src, anchor.ID, fn.src, "step1", "入口与同名处理方法相符，运行绑定待核")
			}
		}
	}
	for _, s := range x.configs {
		if key := x.declared[s.ID]; key != "" {
			for _, id := range x.readKeys[key] {
				g.edge(s, "step1", g.nodes[id], "step1", "配置键相符，实际加载与覆盖顺序待核")
			}
		}
		if s.Steps[0].Kind != "config" {
			continue
		}
		st := s.Steps[0]
		for _, fn := range files[st.File] {
			if st.Line >= fn.first && st.Line <= fn.last {
				g.edge(s, "step1", fn.src, "step1", "此函数声明或函数体内读取配置")
			} else if variable := x.configVars[s.ID]; variable != "" {
				for _, step := range fn.src.Steps {
					if strings.Contains(step.Detail, variable) {
						g.edge(s, "step1", fn.src, step.ID, "配置参数 "+variable+" 在同文件有同名引用，覆盖与赋值待核")
						break
					}
				}
			}
		}
	}
}

var termPattern = regexp.MustCompile(`[A-Za-z_][A-Za-z_0-9./-]*`)

func (g *graph) seed(req Request, out *Result) []string {
	terms := termPattern.FindAllString(strings.ToLower(req.Question), 32)
	for k := range req.Inputs {
		terms = append(terms, strings.ToLower(k))
	}
	hits := make([]bool, len(req.Hints))
	// Prefer exact symbol matches over substring hits on neighboring methods.
	symbols := map[string]bool{}
	for _, id := range g.order {
		s := g.nodes[id]
		if s.Repo != req.Entry {
			continue
		}
		fn := strings.ToLower(s.Steps[0].Function)
		symbols[fn] = true
		symbols[fn[strings.LastIndexByte(fn, '.')+1:]] = true
	}
	picked := map[string]bool{}
	var ids []string
	matched := false
	for _, id := range g.order {
		s := g.nodes[id]
		if s.Repo != req.Entry {
			continue
		}
		st := s.Steps[0]
		title := strings.ToLower(s.Entry + " " + st.Function + " " + st.File)
		var body strings.Builder
		for _, step := range s.Steps {
			body.WriteString(strings.ToLower(step.Detail))
			body.WriteByte(' ')
		}
		text := body.String()
		score := 0
		for i, h := range req.Hints {
			key := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), "()")
			if key == "" {
				continue
			}
			if strings.EqualFold(st.Function, key) || strings.HasSuffix(strings.ToLower(st.Function), "."+key) {
				score += 2000
				if st.Kind == "entry" && len(s.Steps) > 1 {
					score += 100
				}
				hits[i] = true
			} else if symbols[key] {
				continue
			} else if strings.Contains(title, key) {
				score += 1000
				hits[i] = true
			} else if strings.Contains(text, key) {
				score += 200
				hits[i] = true
			}
		}
		if score > 0 {
			picked[id] = true
		}
		for _, term := range terms {
			if len(term) < 2 {
				continue
			}
			if strings.EqualFold(st.Function, term) || strings.HasSuffix(strings.ToLower(st.Function), "."+term) {
				score += 60
				if st.Kind == "entry" && len(s.Steps) > 1 {
					score += 10
				}
			} else if strings.Contains(title, term) {
				score += 20
			} else if strings.Contains(text, term) {
				score += 3
			}
		}
		if score > 0 {
			matched = true
		}
		g.rank[id] = score
		ids = append(ids, id)
	}
	for i, hit := range hits {
		if !hit {
			out.Unknowns = append(out.Unknowns, fmt.Sprintf("入口线索 %d 未在授权入口仓的函数、协议或配置定位", i+1))
		}
	}
	sort.SliceStable(ids, func(i, j int) bool {
		a, b := ids[i], ids[j]
		if g.rank[a] != g.rank[b] {
			return g.rank[a] > g.rank[b]
		}
		return g.endpoints[a].Protocol != "" && g.endpoints[b].Protocol == ""
	})
	if !matched {
		out.Coverage = append(out.Coverage, "未命中明确代码符号，按可定位的协议与函数入口展开。自然语言意图和运行效果待核。")
	} else {
		minimum := 1
		if len(ids) > 96 && len(ids) > 0 {
			minimum = max(1, g.rank[ids[0]]/2)
		}
		if len(picked) > 0 {
			return slices.DeleteFunc(ids, func(id string) bool { return !picked[id] })
		}
		ids = slices.DeleteFunc(ids, func(id string) bool { return g.rank[id] < minimum })
	}
	return ids
}

// The executor supplies seed IDs only after resolving the repository, revision
// and access scope. Analysis walks local callers and callees; only dispatch may
// schedule a different repository.
func (a AgentCodeAnalyzer) analyze_repository(ctx context.Context, req AnalysisRequest, g *graph, seen map[string]bool) (AnalysisResult, error) {
	var r AnalysisResult
	if err := resource.Verify(ctx, req.Repository); err != nil {
		return r, err
	}
	q := slices.Clone(req.EntryPoints)
	levels := map[string]int{}
	resume := map[string]int{}
	downstream := map[string]bool{}
	for _, id := range q {
		levels[id] = 0
	}
	for i := 0; i < len(q); i++ {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		id := q[i]
		if seen[id] {
			continue
		}
		s, ok := g.nodes[id]
		if !ok || s.Repo != req.Repository.ID || s.Commit != req.Repository.Commit {
			return r, resource.ErrVersion
		}
		if len(r.Sources) >= req.Budget {
			r.UnresolvedItems = append(r.UnresolvedItems, s.Repo+" 达到入口展开上限，覆盖不完整")
			break
		}
		seen[id] = true
		r.Sources = append(r.Sources, s)
		r.Findings = append(r.Findings, s.Entry)
		if s.Steps[0].Kind == "config" {
			r.ConfigurationRefs = append(r.ConfigurationRefs, s.Entry)
		}
		if g.clipped[id] {
			r.UnresolvedItems = append(r.UnresolvedItems, s.Entry+" 步骤超限，后续路径待核")
		}
		if e, ok := g.endpoints[id]; ok {
			if e.caller {
				r.ExternalCalls = append(r.ExternalCalls, e.Lookup)
			}
			r.DiscoveredTargets = append(r.DiscoveredTargets, e.Lookup)
		}
		// Avoid chasing every reverse reference from a ubiquitous helper.
		if levels[id] < 4 && (levels[id] == 0 || len(g.related[id]) <= 32) {
			for _, next := range g.related[id] {
				if seen[next] {
					continue
				}
				// When reached via a reverse edge, trace effects from that call
				// onward. Earlier sibling calls are preconditions, not continuations.
				if pos := g.orderOf[arc{id, next}]; req.Focused && pos.last > 0 && pos.last < resume[id] {
					continue
				}
				// Do not turn from a callee into its other, unrelated callers.
				if req.Focused && downstream[id] && g.orderOf[arc{next, id}].first != 0 && g.orderOf[arc{id, next}].first == 0 {
					continue
				}
				forward := downstream[id] || g.orderOf[arc{id, next}].first != 0
				if _, known := levels[next]; known {
					downstream[next] = downstream[next] && forward
					resume[next] = min(resume[next], g.orderOf[arc{next, id}].first)
					continue
				}
				resume[next] = g.orderOf[arc{next, id}].first
				downstream[next] = forward
				levels[next] = levels[id] + 1
				q = append(q, next)
			}
		}
	}
	return r, nil
}

type target struct {
	repo, via string
	depth     int
	ids       []string
	weak      bool
}

func dispatch(ctx context.Context, req Request, idx map[string]*index, out *Result) error {
	g := newGraph()
	out.Coverage = append(out.Coverage, "按符号与协议静态展开，仓内最多追踪 4 跳。给定入口线索时反查调用者沿调用点向后追踪，不从下游辅助函数回溯无关调用方，较早的前置依赖需另给线索。高扇出引用不继续扩散，未执行代码或核实部署。")
	for _, r := range req.Repos {
		g.local(idx[r.ID])
	}
	var catalog *resource.FileServiceCatalogAdapter
	if req.Catalog && len(req.CatalogData) > 0 {
		var err error
		catalog, err = resource.ParseCatalog(req.CatalogData, req.Repos)
		if err != nil {
			out.Coverage = append(out.Coverage, "目录查询 "+err.Error()+"，改查代码")
		}
	} else {
		out.Coverage = append(out.Coverage, "未配置服务目录，使用固定提交的协议和代码检索")
	}
	q := []*target{{repo: req.Entry, via: "入口", ids: g.seed(req, out)}}
	seen := map[string]bool{}
	pending := map[string]*target{}
	discovered := map[endpoint]bool{}
	for n := 0; n < len(q); n++ {
		t := q[n]
		delete(pending, t.repo)
		if len(out.Tasks) >= req.MaxTasks {
			out.Unknowns = append(out.Unknowns, "任务预算不足，未完成 "+t.repo)
			break
		}
		x := idx[t.repo]
		if x.truncated || x.omitted > 0 {
			out.Unknowns = append(out.Unknowns, fmt.Sprintf("%s 索引受限，非文本或非 UTF-8 文件 %d 个", t.repo, x.omitted))
		}
		sub := AnalysisRequest{Focused: len(req.Hints) > 0, Repository: x.repo, EnvironmentID: req.EnvironmentID, EnvironmentRevision: req.Revision, EntryPoints: t.ids, Requirements: req.Question, AnalysisContext: t.via, OutputSpec: "静态路径", Budget: min(96, 256-len(out.Sources))}
		local, err := (AgentCodeAnalyzer{req.Model}).analyze_repository(ctx, sub, g, seen)
		if err != nil {
			return err
		}
		out.Metrics.Calls++
		out.Tasks = append(out.Tasks, fmt.Sprintf("%s · analyze_repository %s @ %.10s", t.via, t.repo, x.repo.Commit))
		out.Sources = append(out.Sources, local.Sources...)
		out.Unknowns = append(out.Unknowns, local.UnresolvedItems...)
		if t.weak {
			continue
		}
		for _, s := range local.Sources {
			ep, ok := g.endpoints[s.ID]
			if !ok || discovered[ep] {
				continue
			}
			discovered[ep] = true
			dir := "反查"
			if ep.caller {
				dir = "正查"
			}
			via := dir + " " + ep.label()
			var hints []resource.Candidate
			if catalog != nil {
				resolver := catalog.ResolveEndpoint
				if !ep.caller {
					resolver = catalog.FindCallers
				}
				hints, err = resolver(ctx, ep.Lookup)
				if err != nil {
					out.Coverage = append(out.Coverage, via+" 目录查询 "+err.Error()+"，改查代码")
				}
			}
			dests := g.protocols[endpoint{ep.Lookup, !ep.caller}]
			if len(dests) > 1 && ep.caller {
				out.Unknowns = append(out.Unknowns, via+" 多个对端声明，需确认实际绑定")
			}
			if len(dests) == 0 {
				out.Coverage = append(out.Coverage, via+" 在已检索范围未定位对端")
				if ep.caller {
					out.Unknowns = append(out.Unknowns, via+" 缺少对端证据，无法判定调用结果")
				}
			}
			for _, id := range dests {
				if seen[id] {
					continue
				}
				repo := g.nodes[id].Repo
				method := "代码检索"
				if slices.ContainsFunc(hints, func(h resource.Candidate) bool { return h.RepositoryID == repo }) {
					method = "目录候选与代码匹配"
				}
				depth := t.depth
				if repo != t.repo {
					depth++
				}
				if depth > req.MaxDepth {
					out.Unknowns = append(out.Unknowns, via+" 达到深度上限")
					break
				}
				if pending[repo] == nil {
					out.Coverage = append(out.Coverage, via+" · "+method+" "+repo)
					pending[repo] = &target{repo: repo, via: via + " " + method, depth: depth}
					q = append(q, pending[repo])
				}
				pending[repo].ids = append(pending[repo].ids, id)
			}
		}
		// When exact protocol lookup cannot reach a repository, inspect a few
		// rare common symbols, once, without recursively propagating guesses.
		if n == 0 && len(req.Hints) > 0 && len(pending) == 0 {
			for _, r := range req.Repos {
				if r.ID == t.repo || pending[r.ID] != nil {
					continue
				}
				clues := g.relatedSymbols(local.Sources, x, idx[r.ID])
				if len(clues) == 0 {
					continue
				}
				next := &target{repo: r.ID, via: "共享符号补查（非调用绑定）", depth: 1, weak: true}
				for _, c := range clues {
					src, dst := g.nodes[c.a.source], g.nodes[c.b.source]
					g.links = append(g.links, Link{src.ID + "/" + c.a.step, dst.ID + "/" + c.b.step, "共享符号线索 " + c.a.name + " 和 " + c.b.name + "，未证实调用、传值或协议绑定"})
					next.ids = append(next.ids, dst.ID)
				}
				out.Coverage = append(out.Coverage, r.ID+" 仅按相似符号补查，不能认定跨仓调用关系")
				q = append(q, next)
				pending[r.ID] = next
			}
		}
	}
	g.summarize(out, req.Inputs)
	return ctx.Err()
}

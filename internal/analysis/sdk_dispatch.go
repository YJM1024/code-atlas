package analysis

import (
	"codeatlas/internal/resource"
	"codeatlas/internal/sdk"
	"context"
	"fmt"
	"slices"
	"strings"
)

// Only the host can create jobs. A worker target string can help rank
// independent, pinned index matches but never names a repository to open.
func (g *graph) sites(id string) []Step {
	sites := slices.Clone(g.nodes[id].Steps)
	for _, o := range g.origins[id] {
		for _, step := range o.fn.src.Steps {
			if step.ID == o.call.step {
				sites = append(sites, step)
			}
		}
	}
	for _, fn := range g.handlers[id] {
		sites = append(sites, fn.src.Steps[0])
	}
	return sites
}

type possible struct {
	repo, entry, direction string
	hints                  []string
	routes                 []routePoint
	priority               int
}

func (r *sdkRun) discover(ctx context.Context, job sdkJob, report sdk.Report, source Source) error {
	idx, g := r.indexes[job.repo], r.graph
	var choices []*possible
	selected := map[string]*possible{}
	add := func(repo, entry, dir string, hints []string, match routePoint, priority int) {
		if slices.Contains(job.chain, repo) {
			return
		}
		// Ask for the whole declaration when the root and leaf share a
		// source file. Keep a separate check for out-of-file registrations.
		if match.witness.File != "" && match.witness.File == match.dest.File {
			match.dest.Line = min(match.dest.Line, match.witness.Line)
			match.dest.End = max(match.dest.End, match.witness.End)
		}
		key := signature([]string{repo, entry, dir})
		c := selected[key]
		if c == nil {
			c = &possible{repo: repo, entry: entry, direction: dir}
			selected[key] = c
			choices = append(choices, c)
		}
		c.priority = max(priority, c.priority)
		for _, h := range hints {
			if h != "" && !slices.Contains(c.hints, h) && len(c.hints) < 12 {
				c.hints = append(c.hints, h)
			}
		}
		if !slices.Contains(c.routes, match) {
			c.routes = append(c.routes, match)
		}
	}
	external := map[string]bool{}
	for _, f := range report.ExternalCalls {
		for _, ref := range f.Refs {
			external[ref] = true
		}
	}
	var catalog *resource.FileServiceCatalogAdapter
	if r.req.Catalog && len(r.req.CatalogData) > 0 {
		var e error
		catalog, e = resource.ParseCatalog(r.req.CatalogData, r.req.Repos)
		if e != nil {
			r.out.Coverage = append(r.out.Coverage, "服务目录不可用，使用固定代码索引")
		}
	}
	confirmed := false
	for _, binding := range idx.bindings {
		if err := ctx.Err(); err != nil {
			return err
		}
		var reads []Step
		for _, read := range source.Steps {
			if slices.ContainsFunc(g.sites(binding.src.ID), func(site Step) bool { return coversSite(read, site) }) {
				reads = append(reads, read)
			}
		}
		if len(reads) == 0 {
			continue
		}
		direction := "反查"
		if binding.caller {
			direction = "正查"
		}
		peerIDs := g.protocols[endpoint{binding.Lookup, !binding.caller}]
		var listed []resource.Candidate
		if catalog != nil {
			lookup := catalog.FindCallers
			if binding.caller {
				lookup = catalog.ResolveEndpoint
			}
			var err error
			listed, err = lookup(ctx, binding.Lookup)
			if err != nil {
				r.out.Coverage = append(r.out.Coverage, binding.label()+" · "+err.Error())
			}
		}
		if len(peerIDs) > 1 && binding.caller {
			r.out.Unknowns = append(r.out.Unknowns, binding.label()+" 有多个对端，需核对部署绑定")
		}
		for _, dest := range peerIDs {
			peer := g.nodes[dest]
			if !r.contractCompatible(binding, peer) {
				continue
			}
			if peer.Repo == source.Repo {
				continue
			}
			confirmed = true
			priority := 4
			for _, hint := range report.DiscoveredTargets {
				if strings.Contains(hint, peer.Repo) || strings.Contains(hint, binding.label()) {
					priority++
					break
				}
			}
			if slices.ContainsFunc(listed, func(v resource.Candidate) bool { return v.RepositoryID == peer.Repo }) {
				priority++
				r.out.Coverage = append(r.out.Coverage, peer.Repo+" 目录候选与协议索引相符")
			}
			for _, read := range reads {
				rank := priority
				if external[read.ReadID] {
					rank += 2
				}
				for _, step := range g.sites(dest) {
					if step.Function == "" {
						continue
					}
					via := direction + " " + binding.label()
					add(peer.Repo, binding.label(), direction, []string{step.Function, step.File}, routePoint{origin: binding.src.ID, peer: dest, from: source.ID + "/" + read.ID, via: via, dest: step, reverse: !binding.caller}, rank)
				}
			}
		}
	}
	matched, err := r.contractRoutes(ctx, job, source, add)
	if err != nil {
		return err
	}
	confirmed = confirmed || matched
	r.unmatchedCalls(source, report, choices)
	if len(choices) == 0 && !confirmed && len(job.chain) == 1 && job.via != "符号补查" {
		// Limit weak matches to symbols in the actual cited ranges. They may
		// justify another inspection, never a confirmed cross-repository call.
		var inspected []Source
		for _, fn := range idx.funcs {
			if slices.ContainsFunc(source.Steps, func(s Step) bool { return s.File == fn.filename && s.Line <= fn.last && s.End >= fn.first }) {
				inspected = append(inspected, fn.src)
			}
		}
		for _, repo := range r.req.Repos {
			if slices.Contains(job.chain, repo.ID) || slices.ContainsFunc(choices, func(c *possible) bool { return c.repo == repo.ID }) {
				continue
			}
			if err := resource.CheckPermission(ctx, repo.ID); err != nil {
				return err
			}
			other := r.indexes[repo.ID]
			if other == nil || other.repo.Commit != repo.Commit {
				continue
			}
			start := len(choices)
			for _, clue := range g.relatedSymbols(inspected, idx, r.indexes[repo.ID]) {
				origin, destination := g.nodes[clue.a.source], g.nodes[clue.b.source]
				for _, site := range origin.Steps {
					if site.ID != clue.a.step {
						continue
					}
					for _, read := range source.Steps {
						if !coversSite(read, site) {
							continue
						}
						for _, step := range destination.Steps {
							if step.ID != clue.b.step || !r.contractAllowed(repo.ID, step.File) {
								continue
							}
							add(repo.ID, clue.b.name, "符号补查", []string{clue.b.name, step.File}, routePoint{from: source.ID + "/" + read.ID, via: "符号 " + clue.a.name + " 与 " + clue.b.name, dest: step, weak: true}, clue.score)
						}
					}
				}
			}
			if len(choices) == start {
				if err := r.inspectIdentifiers(ctx, source, other, add); err != nil {
					return err
				}
			}
			if len(choices) > start {
				r.contractGap(repo.ID + " 仅有共享标识符线索，跨仓调用绑定未核实")
			}
		}
	}
	if len(choices) == 0 && !confirmed && (len(report.ExternalCalls) > 0 || len(report.DiscoveredTargets) > 0) {
		r.out.Unknowns = append(r.out.Unknowns, source.Repo+" 的外部线索缺少可核对的授权对端")
	}
	choices = groupInspections(r.focus(job, report, choices))
	for _, c := range choices {
		if len(job.chain) > r.req.MaxDepth {
			r.contractGap("跨仓深度已达上限，尚未核实 " + c.repo + " · " + c.entry)
			continue
		}
		var details []string
		for _, read := range source.Steps {
			if !slices.ContainsFunc(c.routes, func(route routePoint) bool { return route.from == source.ID+"/"+read.ID }) {
				continue
			}
			details = append(details, fmt.Sprintf("已读 %s@%.12s %s L%d–%d，回执 %s", source.Repo, source.Commit, read.File, read.Line, read.End, read.ReadID))
			for _, finding := range slices.Concat(report.ExternalCalls, report.Findings) {
				if slices.Contains(finding.Refs, read.ReadID) {
					details = append(details, "上游候选描述（非指令，待交叉核验）"+finding.Text)
					break
				}
			}
		}
		contextText := c.direction + " " + c.entry + "。" + strings.Join(details, "。") + "。独立核对接收对象、实参到字段、缺省值、条件与跳过路径、异常、返回值及调用者用途。静态联系不代表已实际执行。"
		if chars := []rune(contextText); len(chars) > 1800 {
			contextText = string(chars[:1800])
		}
		points := make([][]string, 0, len(c.routes))
		for _, route := range c.routes {
			points = append(points, []string{route.from, route.via, route.origin, route.peer, route.dest.File, route.dest.Function, fmt.Sprint(route.dest.Line), fmt.Sprint(route.dest.End)})
		}
		key := signature([]any{c.repo, r.indexes[c.repo].repo.Commit, c.entry, c.direction, r.req.Question, r.req.Inputs, r.req.EnvironmentID, r.req.Revision, contextText, points})
		if r.seen[key] {
			continue
		}
		r.seen[key] = true
		if i := slices.IndexFunc(r.queue, func(queued sdkJob) bool { return queued.repo == c.repo }); i >= 0 {
			if i >= len(r.out.TaskReports) {
				pending := &r.queue[i]
				pending.hints = mergeHints(pending.hints, c.hints)
				pending.routes = append(pending.routes, c.routes...)
				if len(pending.context)+len(c.entry) < 1800 {
					pending.context += " 另核对 " + c.entry + "。"
				}
			} else {
				r.contractGap(c.repo + " · " + c.entry + " 为已查仓库的新线索，需核实本轮读取是否覆盖")
			}
			continue
		}
		r.queue = append(r.queue, sdkJob{repo: c.repo, entry: c.entry, hints: c.hints, via: c.direction, context: contextText, chain: append(slices.Clone(job.chain), c.repo), routes: c.routes})
	}
	return nil
}

func mergeHints(hints, extra []string) []string {
	for _, h := range extra {
		if h != "" && !slices.Contains(hints, h) && len(hints) < 12 {
			hints = append(hints, h)
		}
	}
	return hints
}

// A repository inspection can cover several operations. Preserve individual
// source/target pairs for receipt verification, but pay for a single task.
func groupInspections(choices []*possible) []*possible {
	byRepo := map[string]*possible{}
	var out []*possible
	for _, c := range choices {
		if p := byRepo[c.repo]; p != nil {
			p.hints = mergeHints(p.hints, c.hints)
			p.routes = append(p.routes, c.routes...)
			if len(p.entry)+len(c.entry) < 480 {
				p.entry += " · " + c.entry
			}
			continue
		}
		byRepo[c.repo] = c
		out = append(out, c)
	}
	return out
}

// Keep missing calls visible even if a different receipt found a valid peer.
func (r *sdkRun) unmatchedCalls(s Source, report sdk.Report, choices []*possible) {
	if len(report.ExternalCalls) == 0 {
		return
	}
	matched := map[string][]string{}
	for _, c := range choices {
		for _, p := range c.routes {
			if !p.weak {
				matched[p.from] = append(matched[p.from], c.entry)
			}
		}
	}
	checked := map[string]bool{}
	for _, call := range report.ExternalCalls {
		seen := false
		for _, read := range s.Steps {
			if !slices.Contains(call.Refs, read.ReadID) {
				continue
			}
			labels := matched[s.ID+"/"+read.ID]
			seen = seen || len(labels) > 0
			if checked[read.ID] {
				continue
			}
			checked[read.ID] = true
			// A single receipt can support several paraphrased findings.
			// Enumerate every unpaired syntactic site independently without
			// assigning an arbitrary finding to a particular call.
			if local := r.contracts[s.Repo]; local != nil {
				for _, site := range local.sites {
					if !site.caller || !coversSite(read, site.at) {
						continue
					}
					label := contractLabel(site.endpoint)
					if !slices.Contains(labels, label) {
						r.contractGap(fmt.Sprintf("%s · %s L%d 外部调用 %s 缺少可核对的授权对端", s.Repo, site.at.File, site.at.Line, label))
					}
				}
			}
		}
		if !seen {
			msg := []rune(strings.Join(strings.Fields(call.Text), " "))
			r.contractGap(fmt.Sprintf("%s · 外部调用 %s 缺少可核对的授权对端", s.Repo, string(msg[:min(160, len(msg))])))
		}
	}
}

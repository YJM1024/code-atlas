package analysis

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"codeatlas/internal/raa"
	"codeatlas/internal/resource"
)

// The index is scoped to one sdkRun. It only selects investigation sites.
// No locator becomes evidence until convert and connect verify both reads.
type contractSite struct {
	endpoint
	at Step
	// witness is the enclosing operation, key prefix or service registration
	// needed to identify the leaf. It can live in a different source file.
	witness Step
	legacy  string
	stream  bool
}
type contractIndex struct {
	sites      []contractSite
	unresolved []Step
	byKey      map[endpoint][]contractSite
	incomplete bool
}

func (c *contractIndex) put(ep endpoint, st Step, legacy string) {
	c.insert(contractSite{endpoint: ep, at: st, legacy: legacy})
}

func (c *contractIndex) insert(site contractSite) {
	if len(c.sites) >= 2048 {
		c.incomplete = true
		return
	}
	c.sites = append(c.sites, site)
	c.byKey[site.endpoint] = append(c.byKey[site.endpoint], site)
}

func (r *sdkRun) contractAllowed(repo, file string) bool {
	if r.req.SDK == nil {
		return true
	}
	allow, deny := r.req.SDK.scope(repo)
	return len(allow) > 0 && raa.Allowed(file, allow, deny)
}

func (r *sdkRun) contractIndexFor(ctx context.Context, x *index) (*contractIndex, error) {
	if err := resource.CheckPermission(ctx, x.repo.ID); err != nil {
		return nil, err
	}
	if r.contracts == nil {
		r.contracts = map[string]*contractIndex{}
	}
	if c := r.contracts[x.repo.ID]; c != nil {
		return c, nil
	}
	c := &contractIndex{byKey: map[endpoint][]contractSite{}}
	// Retain the identity of established sites so a new caller can match an
	// existing listener without issuing duplicate work for an existing pair.
	for _, b := range x.bindings {
		if len(b.src.Steps) == 0 || (b.Protocol != "message" && b.Protocol != "http") {
			continue
		}
		st := b.src.Steps[0]
		if !r.contractAllowed(x.repo.ID, st.File) {
			continue
		}
		c.put(b.endpoint, st, b.src.ID)
	}
	rpc := newRPCContracts()
	for _, f := range x.files {
		if err := resource.CheckPermission(ctx, x.repo.ID); err != nil {
			return nil, err
		}
		if !r.contractAllowed(x.repo.ID, f.name) {
			continue
		}
		if c.incomplete {
			break
		}
		switch path.Ext(f.name) {
		case ".graphql", ".gql":
			c.graphQL(f, 0)
		case ".properties", ".yaml", ".yml":
			c.config(f)
		default:
			c.code(x, f)
			if path.Ext(f.name) == ".go" {
				rpc.scan(f)
			}
		}
	}
	rpc.finish(c)
	r.contracts[x.repo.ID] = c
	return c, nil
}

// Earlier protobuf extraction indexed unqualified service names. The
// declaration package and method signature must agree before using that edge.
func (r *sdkRun) contractCompatible(b binding, peer Source) bool {
	if peer.ID == "" || len(peer.Steps) == 0 || len(b.src.Steps) == 0 {
		return false
	}
	for _, s := range []Source{b.src, peer} {
		for _, st := range s.Steps {
			if !r.contractAllowed(s.Repo, st.File) {
				return false
			}
		}
	}
	switch b.Protocol {
	case "graphql":
		// Re-derive all root fields in the new pass. A nested selection or a
		// quoted example must not be treated as an operation's first root.
		return false
	case "grpc":
		left, right := r.protoIdentity(b.src), r.protoIdentity(peer)
		return left == right && left != "?"
	}
	return true
}

func (r *sdkRun) protoIdentity(src Source) string {
	for _, st := range src.Steps {
		if path.Ext(st.File) != ".proto" {
			continue
		}
		x := r.indexes[src.Repo]
		if x == nil {
			return "?"
		}
		for _, f := range x.files {
			if f.name != st.File {
				continue
			}
			pkg := ""
			if m := protoPackage.FindStringSubmatchIndex(f.body); m != nil {
				if x.quoted(f, m[0]) {
					return "?"
				}
				pkg = between(f.body, m, 1)
			}
			return pkg + "|" + strings.Join(strings.Fields(st.Detail), " ")
		}
		return "?"
	}
	return ""
}

func (r *sdkRun) contractGap(msg string) {
	if r.out != nil && !slices.Contains(r.out.Unknowns, msg) {
		r.out.Unknowns = append(r.out.Unknowns, msg)
	}
}
func contractLabel(e endpoint) string {
	switch e.Protocol {
	case "config":
		return "配置 " + e.Method
	case "graphql":
		return "GraphQL " + e.Service + "." + e.Method
	default:
		return e.label()
	}
}

func (r *sdkRun) contractRoutes(ctx context.Context, job sdkJob, source Source, add func(string, string, string, []string, routePoint, int)) (bool, error) {
	idx := r.indexes[job.repo]
	if idx == nil || source.ID == "" || source.Repo != job.repo || source.Commit == "" || source.Commit != idx.repo.Commit {
		return false, nil
	}
	if !slices.ContainsFunc(r.req.Repos, func(p resource.Repo) bool { return p.ID == job.repo && p.Commit == source.Commit }) {
		return false, nil
	}
	local, err := r.contractIndexFor(ctx, idx)
	if err != nil {
		return false, err
	}
	if local.incomplete {
		r.contractGap("契约预处理达到上限，存在未查入口")
	}
	type anchor struct {
		site contractSite
		read Step
	}
	var anchors []anchor
	for _, site := range local.sites {
		for _, read := range source.Steps {
			if !coversSite(read, site.at) {
				continue
			}
			if site.witness.File != "" && !slices.ContainsFunc(source.Steps, func(other Step) bool { return coversSite(other, site.witness) }) {
				r.contractGap(contractLabel(site.endpoint) + " 未读到完整的根声明或注册信息")
				continue
			}
			anchors = append(anchors, anchor{site, read})
			break
		}
	}
	for _, st := range local.unresolved {
		if slices.ContainsFunc(source.Steps, func(read Step) bool {
			return read.Kind == "read" && read.ReadID != "" && read.ID != "" && overlaps(read, st)
		}) {
			r.contractGap("已读调用含动态或不完整契约，未确定对端")
			break
		}
	}
	if len(anchors) == 0 {
		return false, nil
	}
	type pair struct {
		repo    string
		site    contractSite
		read    Step
		dest    Step
		witness Step
	}
	var matches []pair
	seen := make(map[pair]bool)
	type destination struct {
		repo, file string
		line       int
	}
	counts := map[endpoint]map[destination]bool{}
	for _, repo := range r.req.Repos {
		if repo.ID == job.repo || slices.Contains(job.chain, repo.ID) {
			continue
		}
		other := r.indexes[repo.ID]
		if other == nil || other.repo.Commit != repo.Commit {
			continue
		}
		remote, err := r.contractIndexFor(ctx, other)
		if err != nil {
			return false, err
		}
		if remote.incomplete {
			r.contractGap("契约预处理达到上限，存在未查入口")
		}
		for _, a := range anchors {
			key := a.site.endpoint
			key.caller = !key.caller
			for _, candidate := range remote.byKey[key] {
				if a.site.stream != candidate.stream {
					continue
				}
				if a.site.legacy != "" && candidate.legacy != "" && r.graph != nil && r.graph.nodes[a.site.legacy].ID != "" && r.graph.nodes[candidate.legacy].ID != "" {
					continue
				}
				m := pair{repo.ID, a.site, a.read, candidate.at, candidate.witness}
				if seen[m] {
					continue
				}
				if len(matches) >= 128 {
					r.contractGap("跨仓契约候选达到上限，其余关系未核实")
					break
				}
				seen[m] = true
				matches = append(matches, m)
				if counts[a.site.endpoint] == nil {
					counts[a.site.endpoint] = map[destination]bool{}
				}
				counts[a.site.endpoint][destination{repo.ID, candidate.at.File, candidate.at.Line}] = true
			}
		}
	}
	for _, m := range matches {
		if err := resource.CheckPermission(ctx, job.repo); err != nil {
			return false, err
		}
		if err := resource.CheckPermission(ctx, m.repo); err != nil {
			return false, err
		}
		e := m.site.endpoint
		label := contractLabel(e)
		if len(counts[e]) > 1 && e.caller {
			r.contractGap(label + " 存在多个匹配位置，运行绑定未知")
		}
		direction := "反查"
		if e.caller {
			direction = "正查"
		}
		via := fmt.Sprintf("%s %s 静态契约候选，字段与实际生效版本待核", direction, label)
		switch e.Protocol {
		case "message":
			via += "，未证明消息送达或消费"
		case "config":
			via += "，加载顺序与覆盖关系未知"
		case "graphql":
			via += "，未证明解析器注册"
		}
		add(m.repo, label, direction, []string{m.dest.Function, m.dest.File, m.witness.File}, routePoint{from: source.ID + "/" + m.read.ID, via: via, dest: m.dest, witness: m.witness, reverse: !e.caller}, 4)
	}
	return len(matches) > 0, nil
}

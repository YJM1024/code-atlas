package analysis

import (
	"codeatlas/internal/intel"
	"codeatlas/internal/raa"
	"codeatlas/internal/resource"
	"context"
	"slices"
	"strings"
)

// Insight is derived navigation and review data, never a source or a fact.
type Insight struct {
	Indexes   []intel.Stats `json:"indexes,omitempty"`
	Relations []Relation    `json:"relations,omitempty"`
	Checks    []Check       `json:"checks,omitempty"`
}
type Relation struct {
	Repo       string `json:"repo"`
	File       string `json:"file"`
	Line       int    `json:"line"`
	TargetFile string `json:"targetFile,omitempty"`
	TargetLine int    `json:"targetLine,omitempty"`
	From       string `json:"from"`
	To         string `json:"to"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
}
type Check struct {
	Repo     string `json:"repo"`
	State    string `json:"state"`
	Code     string `json:"code"`
	Detail   string `json:"detail"`
	Evidence string `json:"evidence,omitempty"`
}

func (x *index) prepare(ctx context.Context, req AnalysisRequest) error {
	c := req.Cache
	if c == nil {
		c = new(intel.Cache)
	}
	a, d := []string{"."}, []string{}
	if req.Scope != nil {
		a, d = req.Scope.scope(x.repo.ID)
	}
	scope := intel.Scope{Env: req.EnvironmentID, Repo: x.repo.ID, Policy: signature([]any{intel.Version, x.repo.URL, req.EnvironmentRevision, a, d})}
	docs := make([]intel.Document, 0, len(x.files))
	for _, f := range x.files {
		if raa.Allowed(f.name, a, d) {
			docs = append(docs, intel.Document{Path: f.name, Text: x.original[f.name]})
		}
	}
	var err error
	x.snapshot, err = c.Refresh(ctx, scope, x.repo.Commit, docs, func() error { return resource.CheckPermission(ctx, x.repo.ID) })
	return err
}
func explain(req Request, indexes map[string]*index) *Insight {
	out := new(Insight)
	for _, repo := range req.Repos {
		x := indexes[repo.ID]
		graph := x.snapshot.Graph
		out.Indexes = append(out.Indexes, x.snapshot.Stats)
		if graph.Truncated || x.truncated || x.omitted > 0 || x.snapshot.Stats.Partial > 0 {
			out.Checks = append(out.Checks, Check{repo.ID, "review", "partial", "索引存在解析降级、未展开路径或遗漏，须回读原文，不能据此排除其他入口。", ""})
		}
		if len(out.Relations) >= 80 {
			continue
		}
		for _, e := range graph.Query(req.Hints, min(16, 80-len(out.Relations))) {
			out.Relations = append(out.Relations, Relation{repo.ID, e.File, e.Line, e.TargetFile, e.TargetLine, e.From, e.To, e.Kind, e.Status})
		}
		// A separate, explicitly weak navigation channel for the portable scanner.
		allow, deny := []string{"."}, []string{}
		if req.SDK != nil {
			allow, deny = req.SDK.scope(repo.ID)
		}
		kept := 0
		for _, f := range x.funcs {
			if kept >= 8 || len(out.Relations) >= 80 {
				break
			}
			if strings.HasSuffix(f.filename, ".go") || !raa.Allowed(f.filename, allow, deny) {
				continue
			}
			if len(req.Hints) > 0 && !slices.ContainsFunc(req.Hints, func(h string) bool {
				return h != "" && strings.Contains(strings.ToLower(f.title()), strings.ToLower(h))
			}) {
				continue
			}
			for _, site := range f.calls {
				if kept >= 8 || len(out.Relations) >= 80 {
					break
				}
				pos := slices.IndexFunc(f.src.Steps, func(s Step) bool { return s.ID == site.step })
				if pos < 0 {
					continue
				}
				out.Relations = append(out.Relations, Relation{Repo: repo.ID, File: f.filename, Line: f.src.Steps[pos].Line, From: f.title(), To: site.name, Kind: "call", Status: "candidate"})
				kept++
			}
		}
	}
	return out
}

// PrepareIndex builds an authorized, question-free snapshot. Hints only filter
// the projection. All execution state is discarded apart from derived units.
func PrepareIndex(ctx context.Context, c *intel.Cache, repo resource.Repo, allow, deny, hints []string) (*Insight, error) {
	opt := &SDKOptions{Allow: map[string][]string{repo.ID: allow}, Deny: map[string][]string{repo.ID: deny}}
	x, err := (AgentCodeAnalyzer{}).scan(ctx, AnalysisRequest{Cache: c, Scope: opt, Repository: repo, Budget: 8192}, new(Metrics))
	if err != nil {
		return nil, err
	}
	view := explain(Request{SDK: opt, Repos: []resource.Repo{repo}, Hints: hints}, map[string]*index{repo.ID: x})
	if err := resource.CheckPermission(ctx, repo.ID); err != nil {
		return nil, err
	}
	return view, nil
}

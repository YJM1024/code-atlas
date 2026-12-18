package app

import (
	"codeatlas/internal/analysis"
	"codeatlas/internal/resource"
	"context"
	"encoding/json"
	"maps"
	"strings"
)

func (d Design) all() []Question {
	return append([]Question{{ID: "q1", Question: d.Question, Entry: d.Entry, Group: d.Group, Hints: d.Hints}}, d.Questions...)
}

func (q Question) claim() string {
	if q.ID == "q1" {
		return "C1"
	}
	return "C-" + q.ID
}

func validateInputs(values map[string]string) error {
	if len(values) > 64 {
		return invalid("最多支持64项公开输入")
	}
	for k, v := range values {
		if blank(k) || strings.TrimSpace(k) != k || len(k) > 128 || len(v) > 4096 {
			return invalid("输入名称须为1至128字节，值最多4096字节")
		}
	}
	return nil
}

// Scope all foreign keys with the stable question ID, independent of display order.
func scopeResult(r *analysis.Result, id string) {
	prefix := id + "~"
	qualify := func(keys []string) {
		for i := range keys {
			keys[i] = prefix + keys[i]
		}
	}
	if r.Insight != nil {
		for i, t := range r.Insight.Checks {
			if t.Evidence != "" {
				r.Insight.Checks[i].Evidence = prefix + t.Evidence
			}
		}
	}
	if r.SummaryEvidence != "" {
		r.SummaryEvidence = prefix + r.SummaryEvidence
	}
	for _, c := range r.Columns {
		qualify(c.Evidence)
	}
	for _, row := range r.Rows {
		for _, ids := range row.Evidence {
			qualify(ids)
		}
	}
	for i := range r.Evidence {
		e := &r.Evidence[i]
		e.ID = prefix + e.ID
		qualify(e.Sources)
		for j := range e.Links {
			l := &e.Links[j]
			l.From = prefix + l.From
			l.To = prefix + l.To
		}
	}
	for i := range r.Sources {
		r.Sources[i].ID = prefix + r.Sources[i].ID
	}
}

func (s *Store) analyze(ctx context.Context, env Environment, d Design, missing bool, baseline *Fact) ([]Conclusion, error) {
	return s.analyzeWithRun(ctx, env, d, missing, baseline, execution{})
}

type execution struct {
	progress func(analysis.TaskReport) error
	previous map[string]string
	spent    float64
	limit    float64
}

func (s *Store) analyzeWithRun(ctx context.Context, env Environment, d Design, missing bool, baseline *Fact, run execution) ([]Conclusion, error) {
	if s.api.SDK != nil && missing {
		return nil, invalid("SDK 分析范围失权，已停止读取")
	}
	if err := validateDesign(d, &env); err != nil {
		return nil, err
	}
	inputs := map[string]string{}
	maps.Copy(inputs, env.Inputs)
	for key, v := range d.Inputs {
		if old, ok := inputs[key]; ok && old != v {
			return nil, invalid("场景与环境的输入值冲突 " + key)
		}
		inputs[key] = v
	}
	if err := validateInputs(inputs); err != nil {
		return nil, err
	}
	var catalog []byte
	if env.Catalog && env.Services != nil {
		catalog, _ = json.Marshal(env.Services)
	}
	questions := d.all()
	out := make([]Conclusion, 0, len(questions))
	// Reuse only a reviewed static answer for the same complete immutable input.
	// A changed commit in any repository may add a previously unknown caller.
	reusable := map[string]Conclusion{}
	if !missing && s.api.StaticBuild != "" && baseline != nil && baseline.Digest == digest(*baseline) && len(baseline.Issues) == 0 {
		for _, c := range baseline.Conclusions {
			if c.InputKey != "" && len(c.Result.Unknowns) == 0 {
				reusable[c.InputKey] = c
			}
		}
	}

	for i, q := range questions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		budget := d.MaxTasks / len(questions)
		if i < d.MaxTasks%len(questions) {
			budget++
		}
		var columns []string
		if i == 0 {
			columns = d.Columns
		}
		var fingerprint string
		if !missing && s.api.StaticBuild != "" {
			fingerprint = hash([]any{s.api.StaticBuild, env, q, inputs, budget, columns})
			if prior, ok := reusable[fingerprint]; ok {
				c := clone(prior)
				c.ReusedFrom = baseline.ID
				c.Result.Metrics = analysis.Metrics{}
				c.Result.Tasks = []string{"沿用已批准的静态分析 " + baseline.ID}
				out = append(out, c)
				continue
			}
		}
		var options *analysis.SDKOptions
		if s.api.SDK != nil {
			opt := *s.api.SDK
			if run.limit > 0 {
				opt.MaxCost = min(opt.MaxCost, run.limit)
			}
			opt.MaxCost = (opt.MaxCost - run.spent) / float64(len(questions))
			if opt.MaxCost <= 0 {
				return nil, invalid("SDK 本次运行的费用已用完，无法继续")
			}
			if len(run.previous) > 0 {
				opt.BaseCommits = run.previous
			}
			options = &opt
		}
		raw, err := s.api.Analyze(ctx, analysis.Request{Cache: &s.indexes, SDK: options, QuestionID: q.ID, Progress: run.progress, Repos: env.Repos, Entry: q.Entry, Question: q.Question, Inputs: maps.Clone(inputs), Hints: q.Hints, Catalog: env.Catalog, MaxTasks: budget, EnvironmentID: env.ID, Revision: env.Revision, CatalogData: catalog})
		if err != nil {
			return nil, err
		}
		r := clone(raw)
		if err := verifySpans(ctx, env, r); err != nil {
			return nil, err
		}
		if missing {
			r.Unknowns = append(r.Unknowns, "部分仓库缺少权限，无法核对完整影响范围")
		}
		if i == 0 {
			if err := selectColumns(&r, d.Columns); err != nil {
				return nil, err
			}
		} else {
			scopeResult(&r, q.ID)
		}
		out = append(out, Conclusion{InputKey: fingerprint, ID: q.claim(), Title: q.Question, Result: r})
	}
	return out, nil
}

// Resolve the highest cited line per file through the read-only adapter before
// release. It verifies Git blob identity as well as the current authorization.
func verifySpans(ctx context.Context, env Environment, r analysis.Result) error {
	adapter, err := resource.NewGitHubAdapter("", env.Repos)
	if err != nil {
		return err
	}
	repos := map[string]resource.Repo{}
	for _, repo := range env.Repos {
		repos[repo.ID] = repo
	}
	type location struct{ repo, path string }
	ends := map[location]int{}
	for _, src := range r.Sources {
		repo, ok := repos[src.Repo]
		if !ok || repo.Commit != src.Commit {
			return invalid("来源不属于当前提交")
		}
		if repo.Dir == "" {
			continue
		} // injected in-memory analyzers have no Git handle
		for _, step := range src.Steps {
			key := location{src.Repo, step.File}
			ends[key] = max(ends[key], step.End)
		}
	}
	for k, end := range ends {
		if end < 1 {
			return invalid("来源行号无效")
		}
		lines, e := adapter.ReadFile(ctx, repos[k.repo], k.path, end, end)
		if e != nil || len(lines) != 1 {
			return invalid("无法在固定提交复核来源区间 " + k.repo + " " + k.path)
		}
	}
	return nil
}

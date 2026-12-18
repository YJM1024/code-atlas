package analysis

import (
	"codeatlas/internal/resource"
	"codeatlas/internal/sdk"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
)

// SDKOptions is injected by the operator. It is never decoded from a scenario.
type SDKOptions struct {
	Analyzer    sdk.Analyzer
	MaxCost     float64
	MaxTaskCost float64
	MaxTools    int
	BaseCommits map[string]string
	Allow, Deny map[string][]string
}

type TaskReport struct {
	ID         string   `json:"id"`
	QuestionID string   `json:"questionId"`
	Repo       string   `json:"repo"`
	Commit     string   `json:"commit"`
	Stage      string   `json:"stage"`
	Direction  string   `json:"direction"`
	Entry      string   `json:"entry"`
	Operation  string   `json:"operation"`
	Operations []string `json:"operations,omitempty"`
	Calls      int      `json:"calls"`
	MaxCalls   int      `json:"maxCalls"`
	Bytes      int      `json:"bytes"`
	Turns      int      `json:"turns"`
	ElapsedMS  int64    `json:"elapsedMs"`
	Tokens     *int     `json:"tokens,omitempty"`
	Cost       *float64 `json:"cost,omitempty"`
	BudgetUSD  float64  `json:"budgetUSD"`
	Code       string   `json:"code,omitempty"`
	Message    string   `json:"message,omitempty"`
}

func validCost(n float64) bool { return n >= 0 && !math.IsNaN(n) && !math.IsInf(n, 0) }

type sdkJob struct {
	repo    string
	entry   string
	hints   []string
	via     string
	context string
	chain   []string
	routes  []routePoint
}

type sdkRun struct {
	contracts map[string]*contractIndex
	req       Request
	out       *Result
	indexes   map[string]*index
	graph     *graph
	remaining float64
	queue     []sdkJob
	seen      map[string]bool
}

func analyzeSDK(ctx context.Context, req Request, idx map[string]*index, out *Result) error {
	if req.QuestionID == "" {
		req.QuestionID = "q1"
	}
	run := sdkRun{req: req, out: out, indexes: idx, remaining: req.SDK.MaxCost, seen: map[string]bool{}}
	if len(idx) > 1 {
		run.graph = newGraph()
		for _, r := range req.Repos {
			run.graph.local(idx[r.ID])
		}
	}
	entry := req.Entry
	if len(req.Hints) > 0 {
		entry = strings.Join(req.Hints, ", ")
	}
	run.queue = []sdkJob{{repo: req.Entry, entry: entry, hints: slices.Clone(req.Hints), via: "入口", chain: []string{req.Entry}}}
	out.ReviewRequired = true
	out.Coverage = append(out.Coverage, "仅采纳本次固定提交的读取回执。候选须人工逐项核对，费用按用量估算，不代表平台账单。")
	out.Columns = []Column{{ID: "repo", Title: "仓库"}, {ID: "kind", Title: "类别"}, {ID: "finding", Title: "局部判断与前提"}}
	for i := 0; i < len(run.queue); i++ {
		job := run.queue[i]
		if i >= req.MaxTasks || run.remaining <= 1e-12 {
			return run.block(ctx, job, "budget", "任务数或可用费用不足，未完成补查")
		}
		report, source, err := run.execute(ctx, job)
		if err != nil {
			// Only availability failures from a secondary analyzer may be
			// isolated. A verified entry and an independent queued peer are
			// required; verification, quota and cancellation errors stay fatal.
			if errors.Is(err, errPeerUnavailable) && i > 0 && out.SummaryEvidence != "" &&
				((job.via == "符号补查" && len(out.Sources) > 1) || slices.ContainsFunc(run.queue[i+1:], func(next sdkJob) bool {
					return next.repo != job.repo && !slices.Contains(next.chain, job.repo)
				})) {
				if e := resource.Verify(ctx, run.indexes[job.repo].repo); e != nil {
					return e
				}
				run.contractGap(job.repo + " · " + job.entry + " 补查不可用，未能核实该候选")
				continue
			}
			return err
		}
		if err := run.connect(job, source); err != nil {
			return err
		}
		if run.graph != nil {
			if err := run.discover(ctx, job, report, source); err != nil {
				return err
			}
		}
	}
	if out.SummaryEvidence == "" {
		return errors.New("SDK 未返回可核对的主要结论")
	}
	return nil
}

func (r *sdkRun) progress(ctx context.Context, p *TaskReport, stage string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := resource.CheckPermission(ctx, p.Repo); err != nil {
		return err
	}
	p.Stage = stage
	if r.req.Progress == nil {
		return nil
	}
	snapshot := *p
	snapshot.Operations = slices.Clone(p.Operations)
	return r.req.Progress(snapshot)
}

func (r *sdkRun) newTask(job sdkJob) *TaskReport {
	budget := r.remaining
	if cap := r.req.SDK.MaxTaskCost; cap > 0 {
		budget = min(cap, budget)
	}
	count := r.req.SDK.MaxTools
	if count == 0 {
		count = 32
	}
	p := TaskReport{ID: fmt.Sprintf("%s-t%d", r.req.QuestionID, len(r.out.TaskReports)+1), QuestionID: r.req.QuestionID, Repo: job.repo, Commit: r.indexes[job.repo].repo.Commit, Entry: job.entry, Direction: job.via, BudgetUSD: budget, MaxCalls: count}
	r.out.TaskReports = append(r.out.TaskReports, p)
	return &r.out.TaskReports[len(r.out.TaskReports)-1]
}

func (r *sdkRun) block(ctx context.Context, job sdkJob, code, msg string) error {
	p := r.newTask(job)
	p.Code, p.Message = code, msg
	if err := r.progress(ctx, p, "blocked"); err != nil {
		return err
	}
	return fmt.Errorf("SDK %s · %s", code, msg)
}

func operation(action string) string {
	switch action {
	case "find_symbol", "find_callers", "find_implementations", "trace_dataflow", "trace_return", "resolve_config", "resolve_endpoint", "inspect_diff", "syntax", "start", "citations", "finish", "files", "search", "read", "symbol", "symbols", "callers", "implementations", "arguments", "assignments", "returns", "config", "configuration", "endpoint", "endpoints", "diff", "navigate", "plan", "final", "verify", "model", "lookup", "tool":
		return action
	default:
		return "分析"
	}
}

func (p *TaskReport) update(calls, bytes, turns, tokens int, cost *float64) {
	p.Calls, p.Bytes, p.Turns = max(p.Calls, calls), max(p.Bytes, bytes), max(p.Turns, turns)
	if tokens > 0 && (p.Tokens == nil || tokens > *p.Tokens) {
		p.Tokens = &tokens
	}
	if cost != nil && validCost(*cost) && (p.Cost == nil || *cost > *p.Cost) {
		v := *cost
		p.Cost = &v
	}
}

func (r *sdkRun) execute(ctx context.Context, job sdkJob) (sdk.Report, Source, error) {
	var report sdk.Report
	var source Source
	opt := r.req.SDK
	p := r.newTask(job)
	start := time.Now()
	repo := r.indexes[job.repo].repo
	if err := r.progress(ctx, p, "queued"); err != nil {
		return report, source, err
	}
	if err := resource.Verify(ctx, repo); err != nil {
		return report, source, err
	}
	if err := r.progress(ctx, p, "running"); err != nil {
		return report, source, err
	}
	allow, deny := opt.scope(job.repo)
	task := sdk.Task{Graph: r.indexes[job.repo].snapshot.Graph, Allow: allow, Deny: deny, Question: r.req.Question, Context: job.context, Hints: slices.Clone(job.hints), Inputs: maps.Clone(r.req.Inputs), MaxCost: p.BudgetUSD, BaseCommit: opt.BaseCommits[job.repo]}
	child, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	report, err := opt.Analyzer.Analyze(child, repo, task, func(event sdk.Event) {
		if child.Err() != nil {
			return
		}
		p.update(event.Calls, event.Bytes, event.Turns, event.Tokens, event.Cost)
		p.Operation = operation(event.Action)
		if len(p.Operations) < 128 {
			p.Operations = append(p.Operations, p.Operation)
		}
		p.ElapsedMS = time.Since(start).Milliseconds()
		if event.Cost != nil && !validCost(*event.Cost) || p.Cost != nil && *p.Cost > p.BudgetUSD || p.Calls > p.MaxCalls {
			cancel(errSDKLimit)
			return
		}
		if e := r.progress(child, p, "running"); e != nil {
			cancel(e)
		}
	})
	p.ElapsedMS = time.Since(start).Milliseconds()
	p.update(report.Calls, report.Bytes, report.Turns, report.Tokens, report.Cost)
	// The SDK's fallback code is also used for unclassified resource
	// failures. Never convert a limit or a closed workspace into a retry.
	unavailable := err != nil && sdk.Code(err) == "unavailable" &&
		!errors.Is(err, resource.ErrLimit) && !errors.Is(err, resource.ErrClosed)
	if cause := context.Cause(child); cause != nil {
		unavailable = false
		err = cause
	}
	if err == nil {
		err = resource.Verify(ctx, repo)
	}
	if (err == nil || unavailable) && (p.Calls > p.MaxCalls || report.Cost != nil && !validCost(*report.Cost) || p.Cost != nil && *p.Cost > p.BudgetUSD) {
		err = errSDKLimit
		unavailable = false
	}
	if err == nil {
		if e := r.progress(ctx, p, "verifying"); e != nil {
			return report, source, e
		}
		source, err = r.convert(ctx, job, *p, report)
	}
	r.out.Metrics.Calls += p.Calls
	// Failed attempts also consume budget. Unknown totals remain unknown
	// and reserve the entire amount allocated to the task.
	if report.Cost == nil || !validCost(*report.Cost) {
		p.Cost = nil
		r.remaining -= p.BudgetUSD
	} else if err != nil {
		// A failed call may only have returned a partial usage report.
		// Preserve observed spend, but never reassign its unused allowance.
		r.remaining -= max(p.BudgetUSD, *p.Cost)
	} else {
		r.remaining -= *p.Cost
	}
	if report.Tokens == 0 {
		p.Tokens = nil
	}
	if err != nil {
		r.totals()
		code := sdk.Code(err)
		if errors.Is(err, errSDKLimit) || errors.Is(err, resource.ErrLimit) {
			code = "budget"
		}
		if errors.Is(err, errSDKOutput) {
			code = "invalid_output"
		}
		p.Code = code
		p.Message = "SDK 单仓任务未通过，未生成可发布结论"
		if e := r.progress(ctx, p, "failed"); e != nil {
			return report, source, e
		}
		if unavailable && len(job.chain) > 1 {
			return report, source, fmt.Errorf("SDK %s · %s · %w", code, job.repo, errPeerUnavailable)
		}
		return report, source, fmt.Errorf("SDK %s · %s · %s", code, job.repo, p.Message)
	}
	r.out.Tasks = append(r.out.Tasks, fmt.Sprintf("%s · analyze_repository %s @ %.10s", job.via, job.repo, repo.Commit))
	r.totals()
	if e := r.progress(ctx, p, "done"); e != nil {
		return report, source, e
	}
	return report, source, nil
}

func (r *sdkRun) totals() {
	tokens, cost := 0, 0.0
	knownTokens, knownCost := true, true
	for _, p := range r.out.TaskReports {
		if p.Tokens == nil {
			knownTokens = false
		} else {
			tokens += *p.Tokens
		}
		if p.Cost == nil {
			knownCost = false
		} else {
			cost += *p.Cost
		}
	}
	r.out.Metrics.Tokens, r.out.Metrics.Cost = nil, nil
	if knownTokens {
		r.out.Metrics.Tokens = &tokens
	}
	if knownCost {
		r.out.Metrics.Cost = &cost
	}
}

var errSDKLimit = errors.New("SDK 任务预算超限")
var errSDKOutput = errors.New("SDK 来源缺少有效回执")
var errPeerUnavailable = errors.New("SDK 补查不可用，未生成可发布结论")

func (o *SDKOptions) scope(id string) ([]string, []string) {
	a, ok := o.Allow[id]
	if !ok {
		a = []string{"."}
	} else if len(a) == 0 {
		a = []string{}
	}
	return slices.Clone(a), slices.Clone(o.Deny[id])
}

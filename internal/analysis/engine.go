package analysis

import (
	"codeatlas/internal/intel"
	"codeatlas/internal/raa"
	"codeatlas/internal/resource"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type Metrics struct {
	Calls   int      `json:"tool_calls"`
	Files   int      `json:"files"`
	Bytes   int      `json:"bytes"`
	Elapsed int64    `json:"elapsed_ms"`
	Tokens  *int     `json:"tokens"`
	Cost    *float64 `json:"cost"`
}
type Observation struct {
	Repository, Question string
	Files                []string
}

// Model can only rank in-scope source paths. It cannot supply facts or execute tools.
type Model interface {
	Name() string
	Select(context.Context, Observation) ([]string, error)
}
type file struct{ name, body string }

func (f file) line(i int) int { return 1 + strings.Count(f.body[:i], "\n") }

type index struct {
	snapshot   intel.Snapshot
	original   map[string]string
	bindings   []binding
	markers    map[string][]marker
	variables  map[string]map[string]string
	satisfies  map[string][]string
	configVars map[string]string
	readKeys   map[string][]string
	declared   map[string]string
	funcs      []*function
	configs    []Source
	steps      int
	truncated  bool
	omitted    int
	literals   map[string][][2]int

	occurrences map[string]int
	repo        resource.Repo
	files       []file
}

func (x *index) named(name string) file {
	var hit file
	for _, f := range x.files {
		if path.Base(f.name) == name {
			if hit.name != "" {
				return file{}
			}
			hit = f
		}
	}
	return hit
}

type AgentCodeAnalyzer struct{ Model Model }
type AnalysisRequest struct {
	Cache               *intel.Cache
	Scope               *SDKOptions
	Repository          resource.Repo
	EnvironmentID       string
	EnvironmentRevision int
	EntryPoints         []string
	Requirements        string
	OutputSpec          string
	AnalysisContext     string
	Focused             bool
	Budget              int
}
type AnalysisResult struct {
	Sources           []Source
	Findings          []string
	ConfigurationRefs []string
	ExternalCalls     []resource.Lookup
	DiscoveredTargets []resource.Lookup
	UnresolvedItems   []string
	Metrics           Metrics
}

var skipDirs = []string{".git", "vendor", "node_modules", "target", "build", "test", "tests", "testdata"}
var extensions = []string{".java", ".go", ".py", ".js", ".mjs", ".cjs", ".tsx", ".jsx", ".ts", ".rb", ".c", ".cpp", ".cc", ".cxx", ".h", ".hpp", ".thrift", ".proto", ".graphql", ".gql", ".yaml", ".yml", ".properties"}

func (x *index) addFile(name, body string) {
	switch path.Ext(name) {
	case ".yaml", ".yml", ".properties":
		x.files = append(x.files, file{name, body})
		return
	}
	f, t := lex(name, body)
	for _, tok := range t {
		if len(tok.text) > 1 && strings.ContainsRune("\"'\x60", rune(tok.text[0])) {
			x.literals[name] = append(x.literals[name], [2]int{tok.pos, tok.pos + len(tok.text)})
		}
	}
	x.files = append(x.files, f)
	switch path.Ext(name) {
	case ".thrift", ".proto", ".graphql", ".gql":
	default:
		x.parseFile(f, t)
	}
}
func newIndex(r resource.Repo) *index {
	return &index{repo: r, markers: map[string][]marker{}, readKeys: map[string][]string{}, declared: map[string]string{}, variables: map[string]map[string]string{}, satisfies: map[string][]string{}, configVars: map[string]string{}, occurrences: map[string]int{}, literals: map[string][][2]int{}}
}
func (a AgentCodeAnalyzer) scan(ctx context.Context, req AnalysisRequest, m *Metrics) (*index, error) {
	r := req.Repository
	if err := resource.Verify(ctx, r); err != nil {
		return nil, err
	}
	x := newIndex(r)
	x.original = map[string]string{}
	tree := os.DirFS(r.Dir)
	var files []string
	var allow, deny []string
	if req.Scope != nil {
		allow, deny = req.Scope.scope(r.ID)
		if len(allow) == 0 {
			return nil, resource.ErrDenied
		}
	}
	err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return errors.New("目录不可读")
		}
		if err := resource.CheckPermission(ctx, r.ID); err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains(skipDirs, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if req.Scope != nil && !raa.Allowed(name, allow, deny) {
			return nil
		}
		if d.Type().IsRegular() && slices.Contains(extensions, path.Ext(name)) && !strings.HasSuffix(name, "_test.go") {
			files = append(files, name)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if _, multi := a.Model.(AgentModel); a.Model != nil && !multi {
		if err := resource.CheckPermission(ctx, r.ID); err != nil {
			return nil, err
		}
		priorities, err := a.Model.Select(ctx, Observation{r.ID, req.Requirements, slices.Clone(files)})
		if err != nil {
			return nil, errors.New("分析模型未返回可核实的文件选择")
		}
		seen := map[string]bool{}
		for _, p := range priorities {
			if seen[p] || !slices.Contains(files, p) {
				return nil, errors.New("模型建议超出工具范围或重复")
			}
			seen[p] = true
		}
		files = append(slices.Clone(priorities), slices.DeleteFunc(files, func(p string) bool { return seen[p] })...)
	}
	for _, p := range files {
		if err := resource.CheckPermission(ctx, r.ID); err != nil {
			return nil, err
		}
		if m.Files >= req.Budget {
			return nil, errors.New("静态检索预算不足，覆盖未完成")
		}
		st, err := fs.Stat(tree, p)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 2<<20 || st.Size()+int64(m.Bytes) > 64<<20 {
			return nil, errors.New("文件不可读或超过单文件预算")
		}
		if err := resource.CheckPermission(ctx, r.ID); err != nil {
			return nil, err
		}
		raw, err := fs.ReadFile(tree, p)
		if err != nil {
			return nil, errors.New("文件不可读")
		}
		m.Files++
		m.Calls++
		m.Bytes += len(raw)
		if !utf8.Valid(raw) || strings.IndexByte(string(raw), 0) >= 0 {
			x.omitted++
			continue
		}
		body := string(raw)
		x.original[p] = body
		x.addFile(p, body)
	}
	if err := x.protocols(ctx); err != nil {
		return nil, err
	}
	if err := x.prepare(ctx, req); err != nil {
		return nil, err
	}
	return x, resource.Verify(ctx, r)
}
func Analyze(ctx context.Context, req Request) (Result, error) {
	start := time.Now()
	if req.MaxTasks <= 0 {
		req.MaxTasks = 32
	}
	if req.MaxDepth <= 0 {
		req.MaxDepth = 8
	}
	if req.MaxFiles <= 0 {
		req.MaxFiles = 8192
	}
	if len(req.Repos) == 0 {
		return Result{}, errors.New("未指定允许访问的仓库")
	}
	if req.Entry == "" {
		req.Entry = req.Repos[0].ID
	}
	if req.SDK != nil {
		if req.Model != nil || req.SDK.Analyzer == nil || !validCost(req.SDK.MaxCost) || req.SDK.MaxCost <= 0 || !validCost(req.SDK.MaxTaskCost) {
			return Result{}, errors.New("SDK 配置、预算或模型模式不合法")
		}
	}
	a := AgentCodeAnalyzer{Model: req.Model}
	out := Result{Engine: "AgentCodeAnalyzer · local/static-v2"}
	if a.Model != nil {
		out.Engine += " + " + a.Model.Name()
	}
	idx := map[string]*index{}
	for _, r := range req.Repos {
		if idx[r.ID] != nil {
			return Result{}, errors.New("仓库标识重复")
		}
		x, err := a.scan(ctx, AnalysisRequest{Cache: req.Cache, Scope: req.SDK, Repository: r, EnvironmentID: req.EnvironmentID, EnvironmentRevision: req.Revision, Requirements: req.Question, Budget: req.MaxFiles}, &out.Metrics)
		if err != nil {
			return Result{}, fmt.Errorf("%s 检索失败 %w", r.ID, err)
		}
		if r.Skipped > 0 {
			out.Coverage = append(out.Coverage, fmt.Sprintf("%s 排除 %d 个软链接或子模块，仅检查本提交内的普通文件", r.ID, r.Skipped))
		}
		idx[r.ID] = x
	}
	out.Insight = explain(req, idx)
	if idx[req.Entry] == nil {
		return Result{}, errors.New("入口不在当前授权范围")
	}
	if req.SDK != nil {
		out.Engine = "Agents SDK · verified reads"
		err := analyzeSDK(ctx, req, idx, &out)
		out.Metrics.Elapsed = time.Since(start).Milliseconds()
		if ctx.Err() != nil {
			return Result{TaskReports: out.TaskReports, Metrics: out.Metrics}, ctx.Err()
		}
		for _, r := range req.Repos {
			if e := resource.CheckPermission(ctx, r.ID); e != nil {
				return Result{}, e
			}
		}
		if err != nil {
			return Result{Engine: out.Engine, TaskReports: out.TaskReports, Metrics: out.Metrics}, err
		}
		return out, nil
	}
	if err := dispatch(ctx, req, idx, &out); err != nil {
		return Result{}, err
	}
	for _, r := range req.Repos {
		if err := resource.CheckPermission(ctx, r.ID); err != nil {
			return Result{}, err
		}
	}
	if model, ok := a.Model.(AgentModel); ok && len(out.Rows) > 0 {
		if err := runModel(ctx, model, req, &out); err != nil {
			if ctx.Err() != nil {
				return Result{}, ctx.Err()
			}
			for _, r := range req.Repos {
				if e := resource.CheckPermission(ctx, r.ID); e != nil {
					return Result{}, e
				}
			}
			out.Unknowns = append(out.Unknowns, "模型结果未采纳，仅保留静态线索。"+err.Error())
		}
	}
	out.Metrics.Elapsed = time.Since(start).Milliseconds()
	return out, ctx.Err()
}

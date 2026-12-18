package app

import (
	"codeatlas/internal/resource"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

var errConflict = errors.New("修订已变化，请刷新后重试")
var errDenied = errors.New("此操作需要负责人密钥")
var errObsolete = errors.New("执行已失效")
var simpleID = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,89}$")
var repoID = regexp.MustCompile("^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$")

func validateEnv(e Environment) error {
	if blank(e.Name) || !simpleID.MatchString(e.ID) || len(e.Repos) == 0 || len(e.Repos) > 32 {
		return invalid("需要有效环境 ID、名称和 1–32 个仓库")
	}
	seen := map[string]bool{}
	for _, r := range e.Repos {
		if !repoID.MatchString(r.ID) || seen[r.ID] || resource.Validate(r) != nil {
			return invalid("仓库需要唯一的连接/仓库 ID、受支持的 HTTPS 地址和有效版本")
		}
		seen[r.ID] = true
	}
	return nil
}
func validateDesign(d Design, env *Environment) error {
	if len(d.Questions) > 15 || d.MaxTasks < 1+len(d.Questions) || d.MaxTasks > 256 || len(d.Columns) > 128 {
		return invalid("最多16个问题，任务预算须覆盖每个问题且不超过256")
	}
	if err := validateInputs(d.Inputs); err != nil {
		return err
	}
	keys := map[string]bool{}
	for _, q := range d.all() {
		if !simpleID.MatchString(q.ID) || keys[q.ID] || blank(q.Question) || len(q.Question) > 4000 || len(q.Group) > 1000 || strings.Count(q.Group, "/") > 24 || len(q.Hints) > 16 {
			return invalid("请检查问题内容、唯一 ID、分组与线索")
		}
		for _, h := range q.Hints {
			if blank(h) || len(h) > 512 {
				return invalid("线索不能为空或超过512字节")
			}
		}
		keys[q.ID] = true
		if env == nil || !slices.ContainsFunc(env.Repos, func(r resource.Repo) bool { return r.ID == q.Entry }) {
			return invalid("起始仓库不属于当前环境")
		}
	}
	seen := map[string]bool{}
	for _, k := range d.Columns {
		if blank(k) || seen[k] {
			return invalid("输出列为空或重复")
		}
		seen[k] = true
	}
	return nil
}
func running(sc *Scenario) bool { return sc.Run != nil && sc.Run.Status == "running" }
func (st *State) deniedRepo(url string) bool {
	for _, key := range st.Denied {
		if strings.EqualFold(st.Repositories[key], url) {
			return true
		}
	}
	return false
}
func (st *State) scope(env Environment) Environment {
	env = clone(env)
	env.Repos = slices.DeleteFunc(env.Repos, func(r resource.Repo) bool { return slices.Contains(st.Denied, r.ID) || st.deniedRepo(r.URL) })
	return env
}
func (st *State) prepareCheck(sc *Scenario) (*Check, error) {
	if sc.Baseline == "" {
		return nil, invalid("需要已发布的基线")
	}
	for _, c := range st.Checks {
		if c.Scenario == sc.ID && c.Status == "checking" {
			return nil, invalid("已有检查正在进行")
		}
	}
	e := st.env(sc.Env)
	if e == nil {
		return nil, invalid("环境不存在")
	}
	c := &Check{ID: id("check-"), Scenario: sc.ID, Base: sc.Baseline, At: now(), Status: "checking", Message: "正在核对仓库、目录和配置", Env: clone(*e)}
	st.Checks = append(st.Checks, c)
	return c, nil
}
func (sc *Scenario) start(env Environment, check, actor string) {
	if sc.Run != nil {
		sc.Attempts = append(sc.Attempts, *sc.Run)
	}
	sc.Run = &Run{ID: id("run-"), Attempt: 1, Status: "running", Message: "准备固定输入", Started: now(), Env: env, Check: check}
	sc.enter(5, actor, "启动事实生产")
}
func key(r *Run) string { return fmt.Sprintf("%s/%d", r.ID, r.Attempt) }

// Apply verifies identity, request replay, and optimistic revision in that order.
// Effects are scheduled only after the snapshot and receipt are durable.
func (s *Store) Apply(ctx context.Context, a Action, actor string, owner bool) (Reply, error) {
	if blank(a.RequestID) || len(a.RequestID) > 160 {
		return Reply{}, invalid("缺少有效 requestId")
	}
	privileged := a.Op == "approve" || a.Op == "deny" || a.Op == "allow"
	if privileged && !owner {
		return Reply{}, errDenied
	}
	if privileged {
		actor = "owner"
	}
	if a.Op == "preview" {
		return s.preview(ctx, a)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return Reply{}, invalid("服务关闭中")
	}
	fingerprint := hash(a)
	if rec, ok := s.db.Requests[a.RequestID]; ok {
		if rec.Hash != fingerprint {
			return Reply{}, errConflict
		}
		return Reply{State: s.snapshot(0), ID: rec.ID, Replay: true}, nil
	}
	if a.Op == "approve" {
		err := s.refreshTargets(ctx, a)
		// Another client may have replayed this decision during remote I/O.
		if rec, ok := s.db.Requests[a.RequestID]; ok {
			if rec.Hash != fingerprint {
				return Reply{}, errConflict
			}
			return Reply{State: s.snapshot(0), ID: rec.ID, Replay: true}, nil
		}
		if err != nil {
			return Reply{}, err
		}
	}
	var result, job, checkID, cancel string
	var revoke bool
	err := s.update(func(d *db) error {
		st := &d.State
		sc := st.scenario(a.Scenario)
		if a.Op != "environment" && a.Op != "create" && a.Op != "deny" && a.Op != "allow" {
			if sc == nil {
				return invalid("场景不存在")
			}
			if sc.Revision != a.Revision {
				return errConflict
			}
			sc.Revision++
		}
		switch a.Op {
		case "environment":
			if a.Env == nil {
				return invalid("请提供代码环境")
			}
			env := clone(*a.Env)
			env.InputFile = InputFile{}
			env.InputDigest = ""
			if err := validateEnv(env); err != nil {
				return err
			}
			for i, r := range env.Repos {
				if err := resource.Validate(r); err != nil {
					return err
				}
				r.URL, _ = resource.CanonicalURL(r.URL)
				if st.deniedRepo(r.URL) || slices.Contains(st.Denied, r.ID) {
					return invalid("仓库权限已撤销")
				}
				if bound := st.Repositories[r.ID]; bound != "" && bound != r.URL {
					return invalid("同一仓库 ID 不能改绑其他地址")
				}
				st.Repositories[r.ID] = r.URL
				env.Repos[i] = resource.Repo{ID: r.ID, URL: r.URL, Ref: r.Ref}
			}
			old := st.env(env.ID)
			if old != nil {
				if old.Revision != env.Revision {
					return errConflict
				}
				if !permitted(*old, st.Denied) {
					return invalid("原环境存在受限仓库")
				}
				env.Revision++
				*old = env
			} else {
				if env.Revision != 0 {
					return errConflict
				}
				env.Revision = 1
				st.Envs = append(st.Envs, env)
			}
			result = env.ID
		case "create":
			if blank(a.Name) || a.Design == nil {
				return invalid("请提供场景名称与分析目标")
			}
			if err := validateDesign(*a.Design, st.env(a.EnvID)); err != nil {
				return err
			}
			sc = &Scenario{ID: id("s-"), Name: a.Name, Env: a.EnvID, Revision: 1, Version: 1, Design: clone(*a.Design), Versions: map[int]string{1: "active"}}
			sc.enter(1, actor, "创建场景")
			st.Scenarios = append(st.Scenarios, sc)
			result = sc.ID
		case "advance":
			if sc.Stage < 1 || sc.Stage > 3 {
				return invalid("当前不可继续流转")
			}
			if a.Design != nil {
				sc.Design = clone(*a.Design)
			}
			if err := validateDesign(sc.Design, st.env(sc.Env)); err != nil {
				return err
			}
			sc.enter(sc.Stage+1, actor, "确认并进入下一阶段")
			if sc.Stage == 4 {
				sc.Nodes[len(sc.Nodes)-1].EnvironmentRevision = st.env(sc.Env).Revision
			}
		case "run":
			if sc.Stage != 4 {
				return invalid("请先确认工作计划")
			}
			env := st.env(sc.Env)
			if env == nil || env.Revision != sc.Nodes[len(sc.Nodes)-1].EnvironmentRevision {
				return invalid("工作计划的环境修订已变化，退回设计后重新确认")
			}
			if err := validateDesign(sc.Design, env); err != nil {
				return err
			}
			sc.start(clone(*env), "", actor)
			job = sc.ID
			result = sc.Run.ID
		case "pause":
			if sc.Stage != 5 || !running(sc) {
				return invalid("本次运行无法暂停")
			}
			cancel = key(sc.Run)
			sc.Run.Status = "paused"
			sc.Run.endTasks("cancelled", "cancelled")
			sc.Run.Message = "已暂停，将从固定输入重新执行"
			if c := st.check(sc.Run.Check); c != nil {
				c.Status = "paused"
				c.Message = sc.Run.Message
			}
		case "resume", "retry":
			expected := "paused"
			if a.Op == "retry" {
				expected = "failed"
			}
			if sc.Stage != 5 || sc.Run == nil || sc.Run.Status != expected {
				return invalid("当前运行不允许此操作")
			}
			sc.Attempts = append(sc.Attempts, *sc.Run)
			sc.Run.Status = "running"
			sc.Run.Attempt++
			sc.Run.TaskReports = nil
			sc.Run.Access = nil
			sc.Run.Started = now()
			sc.Run.Finished = ""
			sc.Run.Message = "从固定输入恢复"
			if c := st.check(sc.Run.Check); c != nil {
				c.Status = "analyzing"
				c.Message = "重试分析"
			}
			job = sc.ID
			result = sc.Run.ID
		case "rollback":
			if sc.Stage < 2 || sc.Stage > 6 || a.Stage < 1 || a.Stage >= sc.Stage || blank(a.Reason) {
				return invalid("请选择更早的阶段并写明原因。发布后请走需求变更")
			}
			if sc.Run != nil {
				cancel = key(sc.Run)
				if sc.Run.Status != "done" {
					sc.Run.Status = "cancelled"
					sc.Run.Finished = now()
				}
				if c := st.check(sc.Run.Check); c != nil {
					c.Status = "stale"
					c.Message = "候选已退回"
				}
				sc.Attempts = append(sc.Attempts, *sc.Run)
				sc.Run = nil
			}
			for i := len(sc.Nodes) - 1; i >= 0; i-- {
				if sc.Nodes[i].Stage == a.Stage {
					sc.Design = clone(sc.Nodes[i].Design)
					break
				}
			}
			sc.Versions[sc.Version] = "abandoned"
			sc.bump("active")
			sc.Candidate = ""
			if a.Stage == 5 {
				sc.start(clone(*st.env(sc.Env)), "", actor)
				job = sc.ID
				sc.Nodes[len(sc.Nodes)-1].Reason = a.Reason
			} else {
				sc.enter(a.Stage, actor, a.Reason)
				if a.Stage == 4 {
					sc.Nodes[len(sc.Nodes)-1].EnvironmentRevision = st.env(sc.Env).Revision
				}
			}
		case "approve":
			if err := st.approve(sc, a.Digest, actor, a.Reviewed); err != nil {
				return err
			}
			result = sc.Baseline
		case "change":
			if sc.Stage != 7 || blank(a.Reason) {
				return invalid("发布后新增需求须说明原因")
			}
			sc.bump("active")
			sc.enter(1, actor, a.Reason)
		case "comment":
			f := sc.fact(a.Fact)
			if f == nil || !permitted(f.Env, st.Denied) || !validTarget(sc, f, a.Target) || blank(a.Text) || len(a.Text) > 4000 {
				return invalid("无法定位评论或内容不合法")
			}
			result = id("note-")
			sc.Comments = append(sc.Comments, Comment{ID: result, At: now(), Actor: actor, Fact: a.Fact, Target: a.Target, Text: a.Text})
		case "resolve":
			idx := slices.IndexFunc(sc.Comments, func(c Comment) bool { return c.ID == a.Target })
			if idx < 0 || !permitted(sc.fact(sc.Comments[idx].Fact).Env, st.Denied) {
				return invalid("评论不可访问")
			}
			sc.Comments[idx].Resolved = true
		case "monitor":
			if sc.Baseline == "" || a.Interval < 0 || a.Interval > 31536000 {
				return invalid("请先发布基线并填写有效间隔")
			}
			sc.Interval = a.Interval
			sc.next()
		case "check", "recheck":
			if a.Op == "recheck" {
				c := st.check(a.Check)
				if c == nil || c.Scenario != sc.ID || c.Base != sc.Baseline || (c.Status != "failed" && c.Status != "pending") {
					return invalid("检查已过期或不可重试")
				}
				if c.Run != "" && sc.Stage == 5 && sc.Run != nil && sc.Run.ID == c.Run {
					return invalid("请重试对应的生产运行")
				}
				c.Status = "stale"
				c.Message = "已安排重新检查"
			}
			c, err := st.prepareCheck(sc)
			if err != nil {
				return err
			}
			checkID = c.ID
			result = c.ID
		case "deny", "allow":
			url, ok := st.Repositories[a.Target]
			if !ok {
				return invalid("仓库不存在")
			}
			for rid, addr := range st.Repositories {
				if !strings.EqualFold(url, addr) {
					continue
				}
				if a.Op == "deny" && !slices.Contains(st.Denied, rid) {
					st.Denied = append(st.Denied, rid)
				}
				if a.Op == "allow" {
					st.Denied = slices.DeleteFunc(st.Denied, func(k string) bool { return k == rid })
				}
			}
			slices.Sort(st.Denied)
			d.ACL++
			revoke = true
		default:
			return invalid("未知操作 " + a.Op)
		}
		sid := ""
		if sc != nil {
			sid = sc.ID
		}
		st.event(sid, actor+" · "+a.Op)
		d.Requests[a.RequestID] = receipt{fingerprint, result}
		return nil
	})
	if err != nil {
		return Reply{}, err
	}
	if revoke {
		for _, stop := range s.jobs {
			stop()
		}
	}
	if stop := s.jobs[cancel]; stop != nil {
		stop()
	}
	if job != "" {
		s.startWorker(job)
	}
	if checkID != "" {
		s.startCheck(checkID)
	}
	return Reply{State: s.snapshot(0), ID: result}, nil
}
func (sc *Scenario) next() {
	sc.Next = ""
	if sc.Interval > 0 {
		sc.Next = time.Now().Add(time.Duration(sc.Interval) * time.Second).UTC().Format(time.RFC3339Nano)
	}
}

// Called under the store lock. Re-resolve moving targets without holding the
// lock across Git I/O. Apply still validates revision, owner and digest in the
// publication transaction. Immutable commit selectors need no remote read.
func (s *Store) refreshTargets(ctx context.Context, a Action) error {
	sc := s.db.State.scenario(a.Scenario)
	if sc == nil || sc.Revision != a.Revision {
		return errConflict
	}
	f := sc.fact(sc.Candidate)
	if sc.Stage != 6 || f == nil || f.Digest != a.Digest || len(f.Issues) > 0 ||
		!permitted(f.Env, s.db.State.Denied) {
		return invalid("候选未通过复核或权限已变更")
	}
	if err := checkReview(*f, a.Reviewed); err != nil {
		return err
	}
	latest := clone(f.Env)
	latest.Repos = slices.DeleteFunc(latest.Repos, func(r resource.Repo) bool { return r.Ref == r.Commit })
	if len(latest.Repos) == 0 {
		return nil
	}
	want := map[string]string{}
	for i, repo := range latest.Repos {
		want[repo.ID] = repo.Commit
		latest.Repos[i].Commit, latest.Repos[i].Time = "", ""
	}
	epoch := s.db.ACL
	ctx, cancel := context.WithTimeout(s.authorized(ctx, epoch), 2*time.Minute)
	defer cancel()
	s.mu.Unlock()
	locked, release, err := s.acquire(ctx, latest)
	release()
	s.mu.Lock()
	if err != nil || ctx.Err() != nil || s.ctx.Err() != nil || epoch != s.db.ACL {
		return invalid("未能复核最新仓库版本，保留原基线")
	}
	for _, repo := range locked.Repos {
		if repo.Commit != want[repo.ID] {
			return invalid("仓库目标已移动，请重新分析 " + repo.ID)
		}
	}
	return nil
}

func (st *State) approve(sc *Scenario, signature, actor string, reviewed []string) error {
	if sc.Stage != 6 || sc.Candidate == "" {
		return invalid("没有待审批候选")
	}
	f := sc.fact(sc.Candidate)
	if f == nil || f.Digest != signature || f.Base != sc.Baseline || digest(*f) != signature || f.Version != sc.Version {
		return invalid("候选或基线已变化")
	}
	if !permitted(f.Env, st.Denied) || st.env(sc.Env).Revision != f.Env.Revision || inputsChanged(f.Env) {
		return invalid("权限或环境修订已变化，请重新分析")
	}
	if len(f.Issues) != 0 || len(validateFact(*f, sc.Facts[:len(sc.Facts)-1])) != 0 {
		return invalid("候选未通过结构和来源检查")
	}
	for _, c := range st.Checks {
		if c.Scenario != sc.ID || c.Base != sc.Baseline || c.ID == f.Run.Check {
			continue
		}
		if c.Status == "checking" {
			return invalid("请等待检查完成")
		}
		if c.At > f.Run.Started && c.Status != "stale" && (c.Status == "failed" || hash(c.Env) != hash(f.Env)) {
			return invalid("新检查与候选输入不一致，请刷新基线并重做")
		}
	}
	if err := checkReview(*f, reviewed); err != nil {
		return err
	}
	sc.Published = append(sc.Published, f.ID)
	sc.Baseline = f.ID
	sc.Candidate = ""
	sc.Versions[sc.Version] = "published"
	sc.bump("published")
	sc.Approvals = append(sc.Approvals, Approval{Fact: f.ID, Digest: signature, Actor: actor, At: now(), Version: sc.Version, Reviewed: slices.Clone(reviewed)})
	sc.enter(7, actor, "人工审批并发布")
	for _, c := range st.Checks {
		if c.Scenario == sc.ID && c.Base == f.Base && c.Status != "published" && c.Status != "unchanged" {
			c.Status = "stale"
		}
		if c.ID == f.Run.Check {
			c.Status = "published"
			c.Message = "候选已发布"
		}
	}
	return nil
}

package app

import (
	"codeatlas/internal/resource"
	"context"

	"fmt"
	"path/filepath"
	"slices"
	"time"
)

func (s *Store) authorized(ctx context.Context, epoch int) context.Context {
	return resource.WithPermission(ctx, func(repo string) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return epoch == s.db.ACL && !slices.Contains(s.db.State.Denied, repo)
	})
}
func (s *Store) acquire(ctx context.Context, e Environment) (Environment, func(), error) {
	noop := func() {}
	if err := pinInputs(&e); err != nil {
		return e, noop, err
	}
	if err := ctx.Err(); err != nil {
		return e, noop, err
	}
	repos, err := s.api.Acquire(ctx, filepath.Join(s.root, "cache"), clone(e.Repos))
	if err != nil {
		return e, noop, err
	}
	release := func() { s.api.Release(repos) }
	if len(repos) != len(e.Repos) {
		release()
		return e, noop, invalid("仓库检查范围不完整")
	}
	for _, old := range e.Repos {
		if !slices.ContainsFunc(repos, func(r resource.Repo) bool {
			return r.ID == old.ID && r.URL == old.URL && !blank(r.Commit) && (old.Commit == "" || r.Commit == old.Commit)
		}) {
			release()
			return e, noop, invalid("工作区提交与输入不符 " + old.ID)
		}
	}
	e.Repos = repos
	return e, release, nil
}

// Preview never writes a receipt, event, input, or answer to workspace storage.
func (s *Store) preview(ctx context.Context, a Action) (Reply, error) {
	s.mu.Lock()
	sc := s.db.State.scenario(a.Scenario)
	if sc == nil || sc.Stage != 2 || sc.Revision != a.Revision || a.Design == nil {
		s.mu.Unlock()
		return Reply{}, errConflict
	}
	env := *s.db.State.env(sc.Env)
	scoped := s.db.State.scope(env)
	acl := s.db.ACL
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	tag := id("preview-")
	s.jobs[tag] = cancel
	s.mu.Unlock()
	defer func() { cancel(); s.mu.Lock(); delete(s.jobs, tag); s.mu.Unlock() }()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return Reply{}, ctx.Err()
	}
	ctx = s.authorized(ctx, acl)
	locked, release, err := s.acquire(ctx, scoped)
	if err != nil {
		return Reply{}, err
	}
	defer release()
	result, err := s.analyze(ctx, locked, *a.Design, len(locked.Repos) != len(env.Repos), nil)
	if err != nil {
		return Reply{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.db.State.scenario(sc.ID)
	if ctx.Err() != nil || s.db.ACL != acl || current.Revision != a.Revision || s.db.State.env(sc.Env).Revision != env.Revision {
		return Reply{}, errConflict
	}
	return Reply{State: s.snapshot(0), Preview: &result[0].Result, Previews: result}, nil
}

func (s *Store) startWorker(sid string) {
	sc := s.db.State.scenario(sid)
	tag := key(sc.Run)
	acl := s.db.ACL
	design := clone(sc.Design)
	var baseline *Fact
	if sc.Baseline != "" && sc.Run.Check == "" {
		if prior := sc.fact(sc.Baseline); prior != nil && permitted(prior.Env, s.db.State.Denied) {
			baseline = prior
		}
	}
	env := s.db.State.scope(sc.Run.Env)
	missing := len(env.Repos) != len(sc.Run.Env.Repos)
	runCtx := execution{}
	if s.api.SDK != nil {
		runCtx.limit = s.api.SDK.MaxCost
		if sc.Run.BudgetUSD > 0 {
			runCtx.limit = min(runCtx.limit, sc.Run.BudgetUSD)
		}
		for _, attempt := range sc.Attempts {
			if attempt.ID != sc.Run.ID {
				continue
			}
			for _, task := range attempt.TaskReports {
				if task.Cost != nil {
					runCtx.spent += *task.Cost
				} else if task.Stage != "blocked" {
					runCtx.spent += task.BudgetUSD
				}
			}
		}
		if prev := sc.fact(sc.Baseline); prev != nil && permitted(prev.Env, s.db.State.Denied) {
			runCtx.previous = map[string]string{}
			for _, repo := range prev.Env.Repos {
				runCtx.previous[repo.ID] = repo.Commit
			}
		}
	}
	match := func(sc *Scenario) bool { return running(sc) && key(sc.Run) == tag }
	s.enqueue(tag, func(ctx context.Context) {
		ctx = s.authorized(ctx, acl)
		var result []Conclusion
		var err error
		var access []resource.Access
		ctx = resource.WithAccess(ctx, func(a resource.Access) { access = append(access, a) })
		var locked Environment
		var release func()
		if missing && sc.Run.Check != "" {
			err = invalid("监控范围失权，请恢复权限后重试")
		} else {
			// A failed acquisition is still an attempt of this run. Persist
			// each newly resolved input before any subsequent fallible I/O.
			save := func(repos []resource.Repo, ready bool) error {
				s.mu.Lock()
				defer s.mu.Unlock()
				if ctx.Err() != nil || s.db.ACL != acl || s.ctx.Err() != nil {
					return invalid("输入权限已变更或运行已中止")
				}
				return s.background(func(db *db) error {
					cur := db.State.scenario(sid)
					if !match(cur) {
						return errObsolete
					}
					cur.Run.Access = clone(access)
					input := &cur.Run.Env
					if input.InputDigest != "" && input.InputDigest != env.InputDigest {
						return invalid("已固定的配置发生变化")
					}
					input.InputFile = clone(env.InputFile)
					input.InputDigest = env.InputDigest
					for _, repo := range repos {
						idx := slices.IndexFunc(input.Repos, func(r resource.Repo) bool { return r.ID == repo.ID })
						if idx < 0 || repo.Commit == "" || repo.Time == "" {
							return invalid("无法固定仓库输入")
						}
						old := input.Repos[idx]
						if old.URL != repo.URL || old.Ref != repo.Ref || old.Commit != "" && old.Commit != repo.Commit || old.Time != "" && old.Time != repo.Time {
							return invalid("已固定的仓库发生变化 " + repo.ID)
						}
						repo.Dir = ""
						input.Repos[idx] = repo
					}
					if ready {
						cur.Run.Message = "已固定输入，正在分析调用与返回"
						db.State.event(sid, cur.Run.Message)
					}
					return nil
				})
			}
			if err = pinInputs(&env); err == nil {
				err = save(nil, false)
			}
			if err == nil {
				ctx = resource.WithResolved(ctx, func(repo resource.Repo) error { return save([]resource.Repo{repo}, false) })
				locked, release, err = s.acquire(ctx, env)
				if err == nil {
					defer release()
					if err = save(locked.Repos, true); err == nil {
						if s.api.SDK != nil {
							runCtx.progress = s.progress(ctx, acl, sid, tag, runCtx.limit)
						}
						result, err = s.analyzeWithRun(ctx, locked, design, missing, baseline, runCtx)
					}
				}
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.ctx.Err() != nil {
			return
		}
		s.background(func(db *db) error {
			state := &db.State
			cur := state.scenario(sid)
			if !match(cur) {
				return errObsolete
			}
			cur.Revision++
			run := cur.Run
			if acl == db.ACL {
				run.Access = clone(access)
			} else {
				run.Access = nil
			}
			run.Finished = now()
			check := state.check(run.Check)
			if ctx.Err() != nil || acl != db.ACL {
				err = invalid("执行超时或权限变化，请核对后重试")
			}
			if err != nil {
				run.Status = "failed"
				run.endTasks("failed", "interrupted")
				if acl != db.ACL {
					run.TaskReports = nil
				}
				run.Message = err.Error()
				if check != nil {
					check.Status = "failed"
					check.Message = "分析失败，输入与差异已保留"
				}
				state.event(sid, "事实生产失败")
				return nil
			}
			run.Status = "done"
			run.Message = "已生成候选，请核对结构检查结果与代码依据"
			f := Fact{ID: id("fact-"), Version: cur.Version, At: now(), Node: cur.Nodes[len(cur.Nodes)-1].ID, Env: clone(locked), Run: *run, Base: cur.Baseline, Design: design, Result: result[0].Result, Conclusions: result, Requirements: requirements(design)}
			f.ReviewItems = reviewItems(f)
			assignVersions(&f, cur.Facts)
			f.Issues = validateFact(f, cur.Facts)
			f.Digest = digest(f)
			cur.Facts = append(cur.Facts, f)
			cur.Candidate = f.ID
			cur.enter(6, "worker", "生成候选并完成结构检查")
			if check != nil {
				check.Status = "review"
				check.Fact = f.ID
				check.Message = "分析完成，等待核对差异"
			}
			state.event(sid, fmt.Sprintf("候选 %s，%d 项阻断", f.ID, len(f.Issues)))
			return nil
		})
	})
}

func (s *Store) schedule() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return
	}
	for _, sc := range s.db.State.Scenarios {
		if sc.Interval == 0 || sc.Baseline == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, sc.Next)
		if err == nil && time.Now().Before(at) {
			continue
		}
		var cid string
		if s.background(func(db *db) error {
			cur := db.State.scenario(sc.ID)
			cur.next()
			c, err := db.State.prepareCheck(cur)
			if err != nil {
				return nil
			} // coalesce ticks while this scenario is being checked
			cid = c.ID
			db.State.event(cur.ID, "发起定时检查")
			return nil
		}) == nil && cid != "" {
			s.startCheck(cid)
		}
	}
}
func (s *Store) startCheck(cid string) {
	c := s.db.State.check(cid)
	sc := s.db.State.scenario(c.Scenario)
	old := clone(sc.fact(c.Base).Env)
	env := clone(c.Env)
	acl := s.db.ACL
	allowed := permitted(env, s.db.State.Denied) && permitted(old, s.db.State.Denied)
	s.enqueue(cid, func(ctx context.Context) {
		ctx = s.authorized(ctx, acl)
		var err error
		var changes []string
		var locked Environment
		if !allowed {
			err = invalid("仓库访问权限缺失，检查未完成")
		} else {
			var release func()
			locked, release, err = s.acquire(ctx, env)
			if err == nil {
				defer release()
				changes, err = s.api.Changes(ctx, filepath.Join(s.root, "cache"), old.Repos, locked.Repos)
				if old.InputDigest != locked.InputDigest {
					changes = append(changes, "本地配置或目录内容已变化，业务影响待分析")
				}
				if old.Revision != locked.Revision || old.Catalog != locked.Catalog {
					changes = append(changes, fmt.Sprintf("环境或目录修订 %d → %d", old.Revision, locked.Revision))
				}
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.ctx.Err() != nil {
			return
		}
		launch := false
		if s.background(func(db *db) error {
			st := &db.State
			check := st.check(cid)
			cur := st.scenario(c.Scenario)
			if check.Status != "checking" {
				return errObsolete
			}
			cur.Revision++
			if acl != db.ACL || ctx.Err() != nil {
				err = invalid("检查超时或权限变化")
			}
			if err != nil {
				check.Status = "failed"
				check.Message = err.Error()
			} else if cur.Baseline != c.Base || st.env(cur.Env).Revision != env.Revision {
				check.Status = "stale"
				check.Message = "基线或环境已变化，需重新检查"
			} else {
				check.Env = clone(locked)
				check.Changes = changes
				st.event(cur.ID, "检查已完成："+cid)
				switch {
				case len(changes) == 0:
					check.Status = "unchanged"
					check.Message = "输入无变化"
				case cur.Stage != 7:
					check.Status = "pending"
					check.Message = "已检测差异，当前工作完成后重新检查"
				default:
					cur.bump("active")
					cur.start(clone(locked), cid, "monitor")
					check.Run = cur.Run.ID
					check.Status = "analyzing"
					check.Message = "检查已完成，正在核实业务影响"
					launch = true
				}
			}
			st.event(cur.ID, "检查状态 "+check.Status)
			return nil
		}) == nil && launch {
			s.startWorker(c.Scenario)
		}
	})
}

package app

import (
	"codeatlas/internal/analysis"
	"context"
	"fmt"
	"slices"
)

func (r *Run) endTasks(stage, code string) {
	for i := range r.TaskReports {
		p := &r.TaskReports[i]
		if p.Stage == "queued" || p.Stage == "running" || p.Stage == "verifying" {
			p.Stage, p.Code = stage, code
			p.Message = "计算已中止，未返回最终用量"
			p.Cost = nil
		}
	}
}

// Store only bounded operation labels and usage. The progress writer must not
// advance the scenario revision or publish work from an obsolete attempt.
func (s *Store) progress(ctx context.Context, acl int, sid, tag string, limit float64) func(analysis.TaskReport) error {
	return func(p analysis.TaskReport) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if s.ctx.Err() != nil || s.db.ACL != acl {
			return errObsolete
		}
		return s.background(func(db *db) error {
			sc := db.State.scenario(sid)
			if sc == nil || !running(sc) || key(sc.Run) != tag {
				return errObsolete
			}
			run := sc.Run
			env := db.State.env(sc.Env)
			if env == nil || env.Revision != run.Env.Revision {
				return invalid("运行期间环境修订发生变化")
			}
			run.BudgetUSD = limit
			pos := slices.IndexFunc(run.TaskReports, func(old analysis.TaskReport) bool { return old.ID == p.ID })
			changed := pos < 0 || run.TaskReports[pos].Stage != p.Stage
			if pos < 0 {
				run.TaskReports = append(run.TaskReports, p)
			} else {
				run.TaskReports[pos] = p
			}
			run.Message = fmt.Sprintf("SDK 任务 %s · %s · 工具 %d/%d", p.ID, p.Stage, p.Calls, p.MaxCalls)
			if changed {
				db.State.event(sid, run.Message)
			}
			return nil
		})
	}
}

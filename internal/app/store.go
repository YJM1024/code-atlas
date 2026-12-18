package app

import (
	"codeatlas/internal/analysis"
	"codeatlas/internal/intel"
	"codeatlas/internal/resource"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

type receipt struct{ Hash, ID string }
type db struct {
	Format   int
	State    State
	Requests map[string]receipt
	ACL      int
}
type APIs struct {
	SDK        *analysis.SDKOptions
	LocalModel bool
	// Empty disables reuse for unversioned engines and external models.
	StaticBuild string
	Acquire     func(context.Context, string, []resource.Repo) ([]resource.Repo, error)
	Release     func([]resource.Repo)
	Changes     func(context.Context, string, []resource.Repo, []resource.Repo) ([]string, error)
	Analyze     func(context.Context, analysis.Request) (analysis.Result, error)
}

type Store struct {
	indexes intel.Cache
	mu      sync.Mutex
	db      db
	root    string
	lock    *os.File
	owner   string
	api     APIs
	ctx     context.Context
	stop    context.CancelFunc
	jobs    map[string]context.CancelFunc
	wg      sync.WaitGroup
	slots   chan struct{}
}

// Open takes a process lock before examining the snapshot. Only the local
// operator has read access to the directory and approval capability.
func Open(dir string, api APIs) (store *Store, err error) {
	if api.SDK != nil && api.LocalModel {
		return nil, invalid("SDK 与本地模型不能同时启用")
	}
	if api.SDK != nil || api.LocalModel {
		api.StaticBuild = ""
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, invalid("数据目录需为独立私有目录（权限 0700）")
	}
	lock, err := os.OpenFile(filepath.Join(dir, "workspace.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			lock.Close()
		}
	}()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, fmt.Errorf("工作区已被占用: %w", err)
	}
	s := &Store{root: dir, api: api, lock: lock, jobs: map[string]context.CancelFunc{}, slots: make(chan struct{}, 4)}
	fn := filepath.Join(dir, "owner.key")
	key, err := os.ReadFile(fn)
	if errors.Is(err, os.ErrNotExist) {
		b := make([]byte, 32)
		if _, err = rand.Read(b); err != nil {
			return nil, err
		}
		key = []byte(hex.EncodeToString(b))
		if err = os.WriteFile(fn, key, 0600); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	s.owner = strings.TrimSpace(string(key))
	if len(s.owner) < 32 {
		return nil, invalid("owner.key 无效")
	}
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if errors.Is(err, os.ErrNotExist) {
		s.db = db{Format: 2, State: State{}, Requests: map[string]receipt{}}
	} else if err != nil {
		return nil, err
	} else {
		if err = json.Unmarshal(b, &s.db); err != nil {
			return nil, err
		}
		if s.db.Format != 2 || s.db.Requests == nil {
			return nil, invalid("不支持的数据格式，请恢复兼容备份")
		}
	}
	state := &s.db.State
	if state.Repositories == nil {
		state.Repositories = map[string]string{}
	}
	for _, env := range state.Envs {
		for _, r := range env.Repos {
			state.Repositories[r.ID] = r.URL
		}
	}
	for _, sc := range state.Scenarios {
		for _, f := range sc.Facts {
			for _, r := range f.Env.Repos {
				state.Repositories[r.ID] = r.URL
			}
		}
	}

	for _, v := range state.Scenarios {
		if v.Run != nil && v.Run.Status == "running" {
			v.Run.Status = "paused"
			v.Run.endTasks("cancelled", "interrupted")
			v.Run.Message = "服务中断，请按固定输入继续"
			if c := state.check(v.Run.Check); c != nil {
				c.Status = "paused"
				c.Message = v.Run.Message
			}
			v.Revision++
			state.event(v.ID, v.Run.Message)
		}
	}
	for _, c := range state.Checks {
		if c.Status == "checking" {
			c.Status = "failed"
			c.Message = "检查中断，请重新检查"
			state.event(c.Scenario, c.Message)
		}
	}
	if err = s.save(s.db); err != nil {
		return nil, err
	}
	s.ctx, s.stop = context.WithCancel(context.Background())
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-t.C:
				s.schedule()
			}
		}
	}()
	return s, nil
}
func (s *Store) Close() error {
	s.mu.Lock()
	s.stop()
	s.mu.Unlock()
	s.wg.Wait()
	return s.lock.Close()
}
func (s *Store) save(data db) error {
	out, err := os.CreateTemp(s.root, ".writing-")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	if err = json.NewEncoder(out).Encode(data); err == nil {
		err = out.Sync()
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(out.Name(), filepath.Join(s.root, "state.json")); err != nil {
		return err
	}
	if d, e := os.Open(s.root); e == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}

// Mutate a private copy. Failed validation or disk I/O never changes live state.
func (s *Store) update(fn func(*db) error) error {
	next := clone(s.db)
	if err := fn(&next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	if s.db.ACL != next.ACL {
		s.indexes.Clear()
	}
	s.db = next
	return nil
}
func permitted(env Environment, denied []string) bool {
	for _, r := range env.Repos {
		if slices.Contains(denied, r.ID) {
			return false
		}
	}
	return true
}
func (s *Store) snapshot(since int) State {
	st := clone(s.db.State)
	st.AnalysisMode = "static"
	if s.api.SDK != nil {
		st.AnalysisMode = "sdk"
	} else if s.api.LocalModel {
		st.AnalysisMode = "model"
	}
	st.Events = slices.DeleteFunc(st.Events, func(ev Event) bool { return ev.Seq <= since })
	if len(st.Denied) > 0 {
		for _, sc := range st.Scenarios {
			if sc.Run != nil && !permitted(sc.Run.Env, st.Denied) {
				sc.Run.TaskReports = nil
				sc.Run.Access = nil
			}
			for i := range sc.Attempts {
				if !permitted(sc.Attempts[i].Env, st.Denied) {
					sc.Attempts[i].TaskReports = nil
					sc.Attempts[i].Access = nil
				}
			}
			hidden := map[string]bool{}
			for i := range sc.Facts {
				f := &sc.Facts[i]
				if permitted(f.Env, st.Denied) {
					continue
				}
				hidden[f.ID] = true
				f.Result = analysis.Result{Summary: "权限已变化，暂不可查看", Unknowns: []string{"当前身份无法复核全部来源"}}
				f.Issues = []string{"缺少来源权限"}
				f.Run.TaskReports = nil
				f.Run.Access = nil
				f.ReviewItems = nil
				f.Conclusions = nil
				f.Requirements = nil
				f.Refs = nil
				f.Entities = nil
				f.Versions = nil
				f.Digest = ""
			}
			sc.Comments = slices.DeleteFunc(sc.Comments, func(c Comment) bool { return hidden[c.Fact] })
		}
		for _, c := range st.Checks {
			if !permitted(c.Env, st.Denied) {
				c.Changes = nil
			}
		}
	}
	return st
}
func (s *Store) State(since int) State { s.mu.Lock(); defer s.mu.Unlock(); return s.snapshot(since) }

func (s *Store) enqueue(key string, fn func(context.Context)) {
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Minute)
	s.jobs[key] = cancel
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() { cancel(); s.mu.Lock(); delete(s.jobs, key); s.mu.Unlock() }()
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		case <-ctx.Done():
		}
		fn(ctx)
	}()
}
func (s *Store) background(fn func(*db) error) error {
	if err := s.update(fn); err != nil {
		if !errors.Is(err, errObsolete) {
			log.Printf("保存执行状态失败: %v", err)
		}
		return err
	}
	return nil
}
func LimitRead(r io.Reader, n int64) ([]byte, error) {
	b, e := io.ReadAll(io.LimitReader(r, n+1))
	if e == nil && int64(len(b)) > n {
		return nil, invalid("请求超出限制")
	}
	return b, e
}

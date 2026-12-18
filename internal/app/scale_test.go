package app

import (
	"codeatlas/internal/analysis"
	"codeatlas/internal/resource"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

// Real repeated analysis and synthetic mutation load use distinct denominators.
func TestPublicRepetition(t *testing.T) {
	if os.Getenv("ATLAS_MIRRORS") == "" {
		t.Skip("requires public checkouts")
	}
	ctx := context.Background()
	repos, err := resource.Acquire(ctx, t.TempDir(), Sample().Repos)
	if err != nil {
		t.Fatal(err)
	}
	defer resource.Release(repos)
	var timings []int64
	baseline := map[string]string{}
	for i := 0; i < 6; i++ {
		entry := []string{"gh/orders", "gh/payment"}[i%2]
		start := time.Now()
		r, err := analysis.Analyze(ctx, analysis.Request{Repos: repos, Question: "限额变化", Entry: entry, Hints: []string{"authorize"}})
		if err != nil {
			t.Fatal(err)
		}
		timings = append(timings, time.Since(start).Microseconds())
		if len(r.Evidence) == 0 || len(r.Rows) == 0 {
			t.Fatal(r.Unknowns)
		}
		digest := hash([]any{r.Summary, r.Rows, r.Evidence})
		if prev, ok := baseline[entry]; ok && digest != prev {
			t.Fatal("相同入口的证据不一致")
		}
		baseline[entry] = digest
	}
	slices.Sort(timings)
	t.Logf("真实固定输入 · 两种入口各三次结果一致 · 不含获取仓库的分析耗时 µs %v · 静态模式无模型请求", timings)
}
func TestSyntheticConcurrentScale(t *testing.T) {
	s := startTest(t, fake())
	var wg sync.WaitGroup
	n := 32
	started := time.Now()
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			d := design()
			a := Action{Op: "create", RequestID: fmt.Sprintf("once-%d", i), EnvID: "sockshop", Name: fmt.Sprint(i), Design: &d}
			for retry := 0; retry < 2; retry++ {
				res, err := s.Apply(context.Background(), a, "cli", false)
				if err != nil || res.Replay != (retry == 1) {
					t.Errorf("%d %v", i, err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
	elapsed := time.Since(started)
	st := s.State(0)
	if len(st.Scenarios) != n || len(st.Events) != n+1 {
		t.Fatal("发生重复写入")
	}
	snap, _ := json.Marshal(st)
	info, err := os.Stat(filepath.Join(s.root, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("合成并发 · %d 场景 · %d 次动作 · %d 次生效 · 墙钟 %s · 快照 %d B · 完整响应 %d B", n, 2*n, n, elapsed, info.Size(), len(snap))
}

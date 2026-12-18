// Offline harness: only the injected Analyzer can see prior observations.
// It has no network client, grading key or access to other tasks.
package main

import (
	"codeatlas/internal/analysis"
	"codeatlas/internal/resource"
	"codeatlas/internal/sdk"
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"
)

type fixture struct {
	Commit string
	Report sdk.Report
}
type replay struct {
	Answers map[string]fixture
	Missing int
}

func (f *replay) Analyze(ctx context.Context, r resource.Repo, t sdk.Task, _ func(sdk.Event)) (sdk.Report, error) {
	if err := resource.Verify(ctx, r); err != nil {
		return sdk.Report{}, err
	}
	a, ok := f.Answers[r.ID]
	if !ok {
		f.Missing++
		return sdk.Report{}, errors.New("no offline observation")
	}
	if a.Commit != r.Commit {
		return sdk.Report{}, resource.ErrVersion
	}
	// Keep the recorded charge for scheduling only. No model is invoked.
	return a.Report, nil
}
func main() {
	var in struct {
		Repos           []resource.Repo
		Question, Entry string
		Hints           []string
		Stub            replay
	}
	if os.Getenv("ATLAS_MIRRORS") == "" || os.Getenv("OPENAI_API_KEY") != "" || json.NewDecoder(os.Stdin).Decode(&in) != nil {
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "atlas-offline-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	var access []resource.Access
	ctx = resource.WithAccess(ctx, func(a resource.Access) { access = append(access, a) })
	repos, err := resource.Acquire(ctx, dir, in.Repos)
	if err != nil {
		panic(err)
	}
	defer resource.Release(repos)
	start := time.Now()
	out, err := analysis.Analyze(ctx, analysis.Request{Repos: repos, Entry: in.Entry, Question: in.Question, Hints: in.Hints, MaxTasks: 3, EnvironmentID: "offline", Revision: 1, SDK: &analysis.SDKOptions{Analyzer: &in.Stub, MaxCost: .4, MaxTaskCost: .20, MaxTools: 32}})
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"access": access, "workflow": out, "seconds": time.Since(start).Seconds(), "status": sdk.Code(err), "missing": in.Stub.Missing}); err != nil {
		panic(err)
	}
}

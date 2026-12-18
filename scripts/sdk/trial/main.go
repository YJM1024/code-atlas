// Command trial drives either a single pinned SDK session or full production dispatch.
// No grading data is accepted here.
package main

import (
	"codeatlas/internal/analysis"
	"codeatlas/internal/resource"
	"codeatlas/internal/sdk"
	"context"
	"encoding/json"
	"os"
	"time"
)

type input struct {
	Repos                []resource.Repo
	Entry                string
	Question             string
	Hints, Allow, Deny   []string
	Python, Worker, Mode string
}

func main() {
	var x input
	if json.NewDecoder(os.Stdin).Decode(&x) != nil || len(x.Repos) == 0 || os.Getenv("ATLAS_MIRRORS") == "" {
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 480*time.Second)
	defer cancel()
	cache, err := os.MkdirTemp("", "trial-")
	if err != nil {
		os.Exit(1)
	}
	defer os.Remove(cache)
	repos, err := resource.Acquire(ctx, cache, x.Repos)
	out := map[string]any{}
	if err != nil {
		out["status"] = "checkout_" + sdk.Code(err)
	} else {
		defer resource.Release(repos)
		before := time.Now()
		client := &sdk.Client{Python: x.Python, Worker: x.Worker, MaxTools: 32, MaxBytes: 80000, Seconds: 150, MaxCost: .20, TextOnly: x.Mode == "text"}
		switch x.Mode {
		case "preflight":
			out["count"] = len(repos)
		case "workflow":
			result, e := analysis.Analyze(ctx, analysis.Request{Repos: repos, Entry: x.Entry, Question: x.Question, Hints: x.Hints, MaxTasks: 3, EnvironmentID: "trial", Revision: 1, SDK: &analysis.SDKOptions{Analyzer: client, MaxCost: .40, MaxTaskCost: .20, MaxTools: 32}})
			out["workflow"] = result
			err = e
		default:
			if len(repos) != 1 || x.Entry != repos[0].ID {
				os.Exit(1)
			}
			report, e := client.Analyze(ctx, repos[0], sdk.Task{Question: x.Question, Hints: x.Hints, Allow: x.Allow, Deny: x.Deny}, nil)
			out["report"] = report
			err = e
		}
		out["status"] = sdk.Code(err)
		out["seconds"] = time.Since(before).Seconds()
	}
	if json.NewEncoder(os.Stdout).Encode(out) != nil {
		os.Exit(1)
	}
}

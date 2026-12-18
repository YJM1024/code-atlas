// Test-only loopback server. The injected analyzer uses no SDK process or network.
package main

import (
	"context"
	"crypto/sha256"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"

	"codeatlas/internal/analysis"
	"codeatlas/internal/app"
	"codeatlas/internal/resource"
	"codeatlas/internal/sdk"
)

type fixture struct{ attempts atomic.Int32 }

func (f *fixture) Analyze(ctx context.Context, repo resource.Repo, _ sdk.Task, emit func(sdk.Event)) (sdk.Report, error) {
	attempt := f.attempts.Add(1)
	body, err := os.ReadFile(filepath.Join(repo.Dir, "routes.py"))
	if err != nil {
		return sdk.Report{}, err
	}
	cost := 0.001
	emit(sdk.Event{Action: "read", Calls: 1, Bytes: len(body), Turns: 1, Tokens: 100, Cost: &cost})
	report := sdk.Report{Calls: 1, Bytes: len(body), Turns: 1, Tokens: 100, Cost: &cost}
	switch attempt {
	case 1:
		<-ctx.Done()
		return report, ctx.Err()
	case 2:
		return report, sdk.ErrProvider
	}
	report.Sources = map[string]sdk.Receipt{"receipt-1": {File: "routes.py", Start: 1, End: 14, Hash: fmt.Sprintf("%x", sha256.Sum256(body))}}
	report.Findings = []sdk.Finding{{Text: "界面测试判断：负数索引进入异常分支", Refs: []string{"receipt-1"}}}
	return report, nil
}

func main() {
	if len(os.Args) < 2 || os.Args[1] != "serve" || os.Getenv("ATLAS_MIRRORS") == "" || os.Getenv("ATLAS_TOKEN") == "" {
		panic("isolated browser fixture only")
	}
	flags := flag.NewFlagSet("fixture", flag.ExitOnError)
	addr := flags.String("addr", "", "loopback")
	dir := flags.String("data", "", "temporary data")
	dist := flags.String("web", "", "web assets")
	flags.Parse(os.Args[2:])
	if *addr != "127.0.0.1:0" || *dir == "" || *dist == "" {
		panic("missing test arguments")
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		panic(err)
	}
	defer ln.Close()
	store, err := app.Open(*dir, app.APIs{
		SDK:     &analysis.SDKOptions{Analyzer: &fixture{}, MaxTools: 32, MaxCost: 0.4, MaxTaskCost: 0.2},
		Analyze: analysis.Analyze, Acquire: resource.Acquire, Release: resource.Release, Changes: resource.Changes,
	})
	if err != nil {
		panic(err)
	}
	defer store.Close()
	fmt.Fprintln(os.Stderr, "fixture http://"+ln.Addr().String())
	if err := http.Serve(ln, store.Handler(*dist, os.Getenv("ATLAS_TOKEN"))); err != nil {
		panic(err)
	}
}

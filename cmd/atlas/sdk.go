package main

import (
	"codeatlas/internal/analysis"
	"codeatlas/internal/sdk"
	"errors"
	"flag"
	"math"
	"os"
	"path/filepath"
)

type workerFlags struct {
	enabled        bool
	python, worker string
	tools          int
	task, run      float64
}

func registerSDK(f *flag.FlagSet) *workerFlags {
	var c workerFlags
	f.BoolVar(&c.enabled, "sdk", false, "显式启用 Agents SDK 分析，仅限已授权的公开代码")
	f.StringVar(&c.python, "sdk-python", "", "SDK Python 解释器绝对路径")
	f.StringVar(&c.worker, "sdk-worker", "", "受信任的 SDK Worker 绝对路径")
	f.IntVar(&c.tools, "sdk-tools", 32, "单仓工具次数上限 16、32 或 64")
	f.Float64Var(&c.task, "sdk-task-usd", 0.20, "每仓费用上限（美元）")
	f.Float64Var(&c.run, "sdk-run-usd", 0.40, "单次运行含重试的费用上限（美元）")
	return &c
}
func (c workerFlags) options(local bool) (*analysis.SDKOptions, error) {
	if !c.enabled {
		if c.python != "" || c.worker != "" {
			return nil, errors.New("需用 -sdk 显式启用 SDK")
		}
		return nil, nil
	}
	if local {
		return nil, errors.New("SDK 与本地模型不能同时启用")
	}
	if c.tools != 16 && c.tools != 32 && c.tools != 64 {
		return nil, errors.New("SDK 工具上限须为 16、32 或 64")
	}
	for _, v := range []float64{c.run, c.task} {
		if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, errors.New("SDK 费用上限必须是有限正数")
		}
	}
	for _, path := range []string{c.python, c.worker} {
		st, err := os.Stat(path)
		if !filepath.IsAbs(path) || err != nil || !st.Mode().IsRegular() || path == c.python && st.Mode().Perm()&0111 == 0 {
			return nil, errors.New("SDK 需要有效的解释器和 Worker 绝对路径")
		}
	}
	if os.Getenv("OPENAI_API_KEY") == "" {
		return nil, errors.New("未配置 SDK 服务端密钥")
	}
	client := &sdk.Client{Python: c.python, Worker: c.worker, MaxTools: c.tools, MaxBytes: 80000, Seconds: 150, MaxCost: c.task}
	return &analysis.SDKOptions{Analyzer: client, MaxTools: c.tools, MaxTaskCost: c.task, MaxCost: c.run}, nil
}

package main

import (
	"flag"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestSDKExplicitSelection(t *testing.T) {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	config := registerSDK(flags)
	if opts, err := config.options(false); err != nil || opts != nil {
		t.Fatal("default mode enabled an external provider")
	}
	dir := t.TempDir()
	python, worker := filepath.Join(dir, "python"), filepath.Join(dir, "worker.py")
	for _, f := range []string{python, worker} {
		if err := os.WriteFile(f, nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := flags.Parse([]string{"-sdk-python", python, "-sdk-worker", worker}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENAI_API_KEY", "")
	if _, err := config.options(false); err == nil {
		t.Fatal("missing explicit selection")
	}
	config.enabled = true
	if _, err := config.options(false); err == nil {
		t.Fatal("missing server key")
	}
	t.Setenv("OPENAI_API_KEY", "offline-test")
	if _, err := config.options(true); err == nil {
		t.Fatal("mixed modes")
	}
	options, err := config.options(false)
	if err != nil || options == nil || options.MaxCost != 0.4 || options.MaxTaskCost != 0.2 || options.MaxTools != 32 {
		t.Fatalf("invalid defaults: %v", err)
	}
	for _, v := range []float64{math.NaN(), math.Inf(1), 0, -1} {
		c := *config
		c.run = v
		if _, err := c.options(false); err == nil {
			t.Fatalf("accepted invalid run budget %v", v)
		}
		c.run, c.task = .4, v
		if _, err := c.options(false); err == nil {
			t.Fatalf("accepted invalid task budget %v", v)
		}
	}
	config.tools = 17
	if _, err := config.options(false); err == nil {
		t.Fatal("ignored unsupported tool limit")
	}
}

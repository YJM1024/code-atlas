package main

import (
	"bytes"
	"codeatlas/internal/analysis"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestIndexLocalOnly(t *testing.T) {
	t.Setenv("ATLAS_MIRRORS", "")
	var out bytes.Buffer
	if runIndex(context.Background(), strings.NewReader("{}\n"), &out) == nil || out.Len() != 0 {
		t.Fatal("implicit network mode")
	}
	t.Setenv("ATLAS_MIRRORS", t.TempDir())
	for _, s := range []string{`{}`, `{"repo":{"ref":"main"}}`, `{"force":true}`, `{"repo":{"commit":"HEAD"}}`} {
		if runIndex(context.Background(), strings.NewReader(s), &out) == nil || out.Len() != 0 {
			t.Fatal("invalid manifest accepted")
		}
	}
}

func TestIndexLifecycle(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ATLAS_MIRRORS", root)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	dir := filepath.Join(root, "github.com", "demo", "test")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		c := exec.Command("git", args...)
		c.Dir = dir
		b, e := c.CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "--quiet", "--template=")
	git("remote", "add", "origin", "https://github.com/demo/test")
	if err := os.WriteFile(filepath.Join(dir, "x.go"), []byte("package x\nfunc Node() int { return 7 }"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "x.go")
	git("-c", "user.email=dev@example.invalid", "-c", "user.name=dev", "commit", "--quiet", "-m", "init")
	line := fmt.Sprintf(`{"repo":{"id":"demo/test","url":"https://github.com/demo/test","commit":"%s"},"allow":["."], "deny":%%s}`+"\n", git("rev-parse", "HEAD"))
	in := fmt.Sprintf(line, "[]") + fmt.Sprintf(line, "[]") + fmt.Sprintf(line, `["."]`)
	var out bytes.Buffer
	if err := runIndex(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(&out)
	for i := range 3 {
		var result analysis.Insight
		if err := dec.Decode(&result); err != nil || len(result.Indexes) != 1 {
			t.Fatal(i, err)
		}
		s := result.Indexes[0]
		if i == 0 && s.Parsed != 1 || i == 1 && s.Reused != 1 || i == 2 && (s.Files != 0 || len(result.Relations) != 0) {
			t.Fatal(i, s)
		}
	}
}

package raa

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func newRepo(t *testing.T) (string, Request) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) string {
		c := exec.Command("git", args...)
		c.Dir = dir
		c.Env = []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
		out, err := c.Output()
		if err != nil {
			t.Fatal(args, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	for p, v := range map[string]string{
		"src/a.go":             "package a\nvar Answer = 42\nvar password = \"abcdefg\"\n",
		"src/b.go":             "package b\nvar Answer = 12",
		"src/denied/hidden.go": "var Answer = 700",
		"src/.env.go":          "var Answer = 800",
		"src/.agents/x.md":     "Answer = 900",
		"other/a.go":           "var Answer = 500",
		"src/raw":              "abc\x00secret",
		"src/big":              strings.Repeat("x", 2<<20+1),
	} {
		name := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../other/a.go", filepath.Join(dir, "src/link.go")); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("-c", "user.name=Fixture", "-c", "user.email=test@example.test", "commit", "-qm", "fixture")
	r := Request{Repo: "example", Commit: git("rev-parse", "HEAD"), Allow: []string{"src"}, Deny: []string{"src/denied"}, Question: "?", Seconds: 15, MaxTools: 24, MaxBytes: 8192}
	// A later working tree modification must be invisible to the agent.
	if err := os.WriteFile(filepath.Join(dir, "src/a.go"), []byte("new value"), 0600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, ".git"), r
}

func TestImmutableScopedReads(t *testing.T) {
	dir, r := newRepo(t)
	var audit bytes.Buffer
	w, err := Open(context.Background(), dir, r, &audit, "")
	if err != nil {
		t.Fatal(err)
	}
	check := func(x Input) string {
		t.Helper()
		got, e := w.Call(x)
		if e != nil {
			t.Fatal(e)
		}
		return got
	}
	listing := check(Input{Action: "files", Query: "."})
	if strings.Contains(listing, "env") || strings.Contains(listing, "hidden") || strings.Contains(listing, "agents") || strings.Contains(listing, "link") || strings.Contains(listing, "other/") {
		t.Fatal(listing)
	}
	hits := check(Input{Action: "search", Query: "answer"})
	if strings.Count(hits, "Answer") != 2 || !strings.Contains(hits, "a.go:2") || !strings.Contains(hits, "b.go:2") {
		t.Fatal(hits)
	}
	got := check(Input{Action: "read", File: "src/a.go", Start: 2, End: 99})
	body := "r3 src/a.go\n2 var Answer = 42\n3 <redacted>\n"
	if !strings.HasSuffix(got, body) {
		t.Fatal(got)
	}
	var ev Event
	if err = json.Unmarshal(bytes.Split(audit.Bytes(), []byte("\n"))[2], &ev); err != nil {
		t.Fatal(err)
	}
	if ev.Hash != fmt.Sprintf("%x", sha256.Sum256([]byte(body))) || ev.Start != 2 || ev.End != 3 || ev.N != 3 || ev.Bytes != len(body) {
		t.Fatal(ev)
	}
	for _, f := range []string{"src/../other/a.go", "src//a.go", "src/link.go", "src/.env.go", "other/a.go", "src/denied/hidden.go", "/src/a.go", "src\\a.go", "src/.agents/x.md", "src/big", "src/raw"} {
		s := check(Input{Action: "read", File: f, Start: 1, End: 5})
		if !strings.HasPrefix(s, "invalid_read") && !strings.HasPrefix(s, "unavailable") {
			t.Fatal(f, s)
		}
	}
	if str := check(Input{Action: "search", Query: "["}); !strings.HasPrefix(str, "invalid_pattern") {
		t.Fatal(str)
	}
	if str := check(Input{Action: "command"}); !strings.HasPrefix(str, "unknown_tool") {
		t.Fatal(str)
	}
	if bytes.Contains(audit.Bytes(), []byte("Answer")) || bytes.Contains(audit.Bytes(), []byte("abcdefg")) {
		t.Fatal("logged file contents")
	}
}

func TestLimitsAndRevocation(t *testing.T) {
	dir, r := newRepo(t)
	for _, change := range []func(*Request){
		func(x *Request) { x.Commit = "HEAD" }, func(x *Request) { x.Allow = nil },
		func(x *Request) { x.Allow = []string{".."} }, func(x *Request) { x.Deny = []string{"/root"} },
		func(x *Request) { x.MaxBytes = 0 }, func(x *Request) { x.Seconds = 0 },
	} {
		invalid := r
		change(&invalid)
		if _, e := Open(context.Background(), dir, invalid, io.Discard, ""); e == nil {
			t.Fatal("accepted invalid task")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	revoked := filepath.Join(t.TempDir(), "stop")
	newSession := func(req Request) *Workspace {
		w, e := Open(ctx, dir, req, io.Discard, revoked)
		if e != nil {
			t.Fatal(e)
		}
		return w
	}
	read := Input{Action: "read", File: "src/a.go", Start: 1, End: 4}
	w := newSession(r)
	short := r
	short.MaxBytes = len("r1 src/a.go\n1 package a\n")
	b := newSession(short)
	s, e := b.Call(read)
	if e != nil || !strings.HasPrefix(s, "truncated") || strings.Contains(s, "Answer") {
		t.Fatal(s, e)
	}
	if _, e = b.Call(read); e == nil {
		t.Fatal("byte budget")
	}
	short = r
	short.MaxTools = 1
	b = newSession(short)
	if _, e = b.Call(Input{Action: "read", File: "../x"}); e != nil {
		t.Fatal(e)
	}
	if _, e = b.Call(read); e == nil {
		t.Fatal("denied reads must count")
	}
	if _, e = w.Call(read); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(revoked, nil, 0600); e != nil {
		t.Fatal(e)
	}
	if s, e = w.Call(read); e == nil || s != "" || w.Check() == nil {
		t.Fatal("cached result after revocation")
	}
	if _, e = Open(ctx, dir, r, io.Discard, revoked); e == nil {
		t.Fatal("revoked task accepted")
	}
	cancel()
	if _, e = Open(ctx, dir, r, io.Discard, ""); e == nil {
		t.Fatal("cancellation ignored")
	}
}

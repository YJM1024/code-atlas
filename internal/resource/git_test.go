package resource

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var public = []Repo{
	{ID: "gh/orders", URL: "https://github.com/helidon-sockshop/orders", Ref: "000a6c13458dc299b591c4a132b5414e11c4143b"},
	{ID: "gh/payment", URL: "https://github.com/helidon-sockshop/payment", Ref: "20c886ce611f937bdb608885eb238f8e76a14143"},
	{ID: "gh/shipping", URL: "https://github.com/helidon-sockshop/shipping", Ref: "7a2e1b8330c374f9b59b9cceb020f9e018c33342"},
}

func TestPublic(t *testing.T) {
	if os.Getenv("ATLAS_MIRRORS") == "" && os.Getenv("ATLAS_NETWORK_TEST") != "1" {
		t.Skip("set ATLAS_MIRRORS or opt in to GitHub using ATLAS_NETWORK_TEST=1")
	}
	ctx := context.Background()
	cache := t.TempDir()
	repos, err := Acquire(ctx, cache, public)
	if err != nil {
		t.Fatal(err)
	}
	defer Release(repos)
	a, err := NewGitHubAdapter(cache, public)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range repos {
		if err := Verify(ctx, r); err != nil {
			t.Fatal(err)
		}
		c, err := a.GetCommit(ctx, r)
		if err != nil || c.Hash != r.Ref || c.Time != "2021-07-02T13:20:59-07:00" || len(c.Parents) != 1 {
			t.Fatal(c, err)
		}
		t.Log(r.ID, c)
	}
	const payment = "payment-core/src/main/java/io/helidon/examples/sockshop/payment/DefaultPaymentService.java"
	got, err := a.ReadFile(ctx, repos[1], payment, 70, 70)
	if err != nil || len(got) != 1 || !strings.Contains(got[0].Text, "amount <= paymentLimit") {
		t.Fatal(got, err)
	}
	hits, err := a.SearchCode(ctx, repos, "PaymentGrpc", 0)
	if err != nil || len(hits.Items) < 2 || len(hits.Coverage) != 3 {
		t.Fatal(hits, err)
	}
	t.Log(hits.Coverage)
	if os.Getenv("ATLAS_MIRRORS") != "" {
		changes, err := a.Diff(ctx, "gh/payment", "2defc821b9e236123eeb264f1541313d12e7105b", repos[1].Commit)
		if err != nil || len(changes) == 0 {
			t.Fatal(changes, err)
		}
		t.Log(changes)
	}
}

type fixture struct {
	dir string
	t   *testing.T
}

func (f fixture) run(stdin string, args ...string) string {
	f.t.Helper()
	cmd := command(context.Background(), f.dir, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		f.t.Fatalf("%v %v %s", args, err, stderr.String())
	}
	return strings.TrimSpace(string(data))
}

// Create Git objects in a disposable bare fixture, isolated from the project.
func (f fixture) revision(filename, text, mode string) string {
	hash := f.run(text, "hash-object", "-w", "--stdin")
	tree := f.run(fmt.Sprintf("%s blob %s\t%s\n", mode, hash, filename), "mktree")
	identity := "Fixture <test@example.invalid> 1234567890 +0000\n"
	commit := f.run("tree "+tree+"\nauthor "+identity+"committer "+identity+"\nfixture\n", "hash-object", "-t", "commit", "-w", "--stdin")
	f.run("", "update-ref", "refs/heads/main", commit)
	return commit
}
func newFixture(t *testing.T) (fixture, Repo) {
	root := t.TempDir()
	t.Setenv("ATLAS_MIRRORS", root)
	f := fixture{filepath.Join(root, "sample"), t}
	if err := os.Mkdir(f.dir, 0700); err != nil {
		t.Fatal(err)
	}
	r := Repo{ID: "gh/sample", URL: "https://github.com/test/sample", Ref: "main"}
	f.run("", "init", "--bare", "--initial-branch=main", "--template=")
	f.run("", "remote", "add", "origin", r.URL+".git")
	return f, r
}
func TestLockReadRelease(t *testing.T) {
	ctx := context.Background()
	f, r := newFixture(t)
	first := f.revision("data", "one\ntwo\n", "100755")
	cache := t.TempDir()
	a, err := NewGitHubAdapter(cache, []Repo{r})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.TestConnection(ctx); err != nil {
		t.Fatal(err)
	}
	list, err := a.ListRepositories(ctx, "sample", 0)
	if err != nil || len(list.Items) != 1 || list.Items[0].DefaultBranch != "main" {
		t.Fatal(list, err)
	}
	b, err := a.ListBranches(ctx, r.ID, 0)
	if err != nil || len(b.Items) != 1 || b.Items[0].Commit != first {
		t.Fatal(b, err)
	}
	old, err := Acquire(ctx, cache, []Repo{r})
	if err != nil {
		t.Fatal(err)
	}
	defer Release(old)
	if old[0].Commit != first || old[0].Time == "" || old[0].Ref != "main" {
		t.Fatal(old)
	}
	if info, err := os.Stat(filepath.Join(old[0].Dir, "data")); err != nil || info.Mode().Perm() != 0400 {
		t.Fatal(info, err)
	}
	if err := Verify(ctx, old[0]); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(old)
	if bytes.Contains(data, []byte(cache)) || bytes.Contains(data, []byte("Dir")) {
		t.Fatal("leaked path")
	}
	page, err := a.ListFiles(ctx, old[0], "", 0)
	if err != nil || len(page.Items) != 1 || page.Items[0].Path != "data" {
		t.Fatal(page, err)
	}
	if _, err = a.ReadFile(ctx, old[0], "../data", 0, 0); !errors.Is(err, ErrVersion) {
		t.Fatal(err)
	}
	head := f.revision("moved", "one\ntwo\n", "100644")
	retry, err := Acquire(ctx, cache, old)
	if err != nil {
		t.Fatal(err)
	}
	defer Release(retry)
	if retry[0].Commit != first || retry[0].Ref != "main" || retry[0].Dir == old[0].Dir {
		t.Fatal("retry changed revision or reused live handle")
	}
	fresh, err := Acquire(ctx, cache, []Repo{r})
	if err != nil {
		t.Fatal(err)
	}
	defer Release(fresh)
	if fresh[0].Commit != head {
		t.Fatal("new run did not move")
	}
	diffs, err := Changes(ctx, cache, old, fresh)
	if err != nil || !strings.Contains(strings.Join(diffs, "\n"), "data → moved") {
		t.Fatal(diffs, err)
	}
	if _, err := Changes(WithPermission(ctx, func(string) bool { return false }), cache, old, fresh); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	Release(old)
	if err := Verify(ctx, old[0]); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := a.ReadFile(ctx, old[0], "data", 0, 0); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}
func TestSearchScope(t *testing.T) {
	ctx := context.Background()
	f, r := newFixture(t)
	f.revision("data", strings.Repeat("hit\n", 66), "100644")
	alternate := r
	alternate.ID = "mirror/sample"
	specs := []Repo{r, alternate}
	cache := t.TempDir()
	a, err := NewGitHubAdapter(cache, specs)
	if err != nil {
		t.Fatal(err)
	}
	repos, err := Acquire(ctx, cache, specs)
	if err != nil {
		t.Fatal(err)
	}
	defer Release(repos)
	if repos[0].Dir == repos[1].Dir {
		t.Fatal("same name collided")
	}
	limited := WithPermission(ctx, func(id string) bool { return id == alternate.ID })
	if err := Verify(limited, repos[0]); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	h, err := a.SearchCode(limited, repos, "hit", 0)
	if err != nil || !h.Truncated || len(h.Items) != 64 || h.Next != 64 || h.Items[0].ID != alternate.ID || len(h.Coverage[0].Gaps) != 1 {
		t.Fatal(h, err)
	}
	h, err = a.SearchCode(limited, repos, "hit", h.Next)
	if err != nil || !h.Truncated || len(h.Items) != 2 || h.Next != 0 || h.Items[0].Line != 65 {
		t.Fatal(h, err)
	}
	h, err = a.SearchCode(ctx, repos, "absent", 0)
	if err != nil || h.Truncated || len(h.Items) != 0 || h.Coverage[1].Scanned != 1 {
		t.Fatal(h, err)
	}
}
func TestRejectUntrusted(t *testing.T) {
	f, r := newFixture(t)
	ctx := context.Background()
	for _, url := range []string{f.dir, "http://github.com/x/y", "https://secret@github.com/x/y", "https://github.com/x/..", "https://github.com/x/y?q=1", "https://github.com/x/y/z"} {
		bad := r
		bad.URL = url
		if _, err := NewGitHubAdapter(t.TempDir(), []Repo{bad}); err == nil {
			t.Fatal("accepted invalid URL")
		}
	}
	f.revision("unsafe", "../../outside", "120000")
	repos, err := Acquire(ctx, t.TempDir(), []Repo{r})
	if err != nil {
		t.Fatal(err)
	}
	defer Release(repos)
	if _, err := os.Lstat(filepath.Join(repos[0].Dir, "unsafe")); !os.IsNotExist(err) || repos[0].Skipped != 1 {
		t.Fatal("unsafe entry exported or unreported")
	}
	r.URL = "https://github.com/another/sample"
	if _, err := Acquire(ctx, t.TempDir(), []Repo{r}); !errors.Is(err, ErrVersion) {
		t.Fatal(err)
	}
	Release([]Repo{{Dir: f.dir}})
	if _, err := os.Stat(f.dir); err != nil {
		t.Fatal("foreign directory removed")
	}
}

func TestThriftWorkspace(t *testing.T) {
	root := os.Getenv("ATLAS_THRIFT_MIRRORS")
	if root == "" {
		t.Skip("set ATLAS_THRIFT_MIRRORS to parent of Apache Thrift checkout")
	}
	t.Setenv("ATLAS_MIRRORS", root)
	ctx := context.Background()
	cache := t.TempDir()
	specs := []Repo{{ID: "gh/thrift", URL: "https://github.com/apache/thrift", Ref: "3a68001ef620402512702429e7d80ad8261db7f6"}}
	a, err := NewGitHubAdapter(cache, specs)
	if err != nil {
		t.Fatal(err)
	}
	repos, err := Acquire(ctx, cache, specs)
	if err != nil {
		t.Fatal(err)
	}
	defer Release(repos)
	if err = Verify(ctx, repos[0]); err != nil {
		t.Fatal(err)
	}
	got, err := a.ReadFile(ctx, repos[0], "tutorial/tutorial.thrift", 147, 147)
	if err != nil || len(got) != 1 || !strings.Contains(got[0].Text, "service Calculator") {
		t.Fatal(got, err)
	}
	if repos[0].Skipped != 3 {
		t.Fatal("missing skipped entries", repos[0].Skipped)
	}
	if _, err = os.Lstat(filepath.Join(repos[0].Dir, "lib/rs/LICENSE")); !os.IsNotExist(err) {
		t.Fatal("symlink exported")
	}
	t.Log(repos[0].Commit, got, "skipped", repos[0].Skipped)
}

func TestDiffRequiresCompleteAuthorizedInputs(t *testing.T) {
	f, r := newFixture(t)
	ctx := context.Background()
	cache := t.TempDir()
	before := r
	before.Commit = f.revision("old", "start", "100644")
	after := r
	after.Commit = f.revision("new", "end", "100644")
	a, err := NewGitHubAdapter(cache, []Repo{before})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Checkout(ctx, after); !errors.Is(err, ErrVersion) {
		t.Fatal("locked adapter accepted another revision", err)
	}
	if _, err := Changes(ctx, cache, []Repo{before}, []Repo{before, public[0]}); !errors.Is(err, ErrVersion) {
		t.Fatal("unresolved addition", err)
	}
	changes, err := Changes(ctx, cache, []Repo{before}, []Repo{after})
	if err != nil || len(changes) != 3 {
		t.Fatal(changes, err)
	}
	reads := 0
	revoked := WithPermission(ctx, func(string) bool { reads++; return reads <= 2 })
	if partial, err := a.Diff(revoked, r.ID, before.Commit, after.Commit); !errors.Is(err, ErrDenied) || len(partial) != 0 {
		t.Fatal("revoked diff", partial, err)
	}
	if err := CheckPermission(revoked, r.ID); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	missing := after
	missing.Commit = strings.Repeat("f", 40)
	if partial, err := Changes(ctx, cache, []Repo{before}, []Repo{missing}); err == nil || len(partial) != 0 {
		t.Fatal("missing revision", partial, err)
	}
}

// Package resource binds public Git repositories to immutable Git objects.
// The service supplies the intersection of environment and scenario scopes.
// Only the operator can select an offline mirror, never the HTTP caller.
package resource

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

type Repo struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Ref     string `json:"ref"`
	Commit  string `json:"commit,omitempty"`
	Time    string `json:"time,omitempty"`
	Dir     string `json:"-"`
	Skipped int    `json:"skipped,omitempty"`
}

var (
	ErrDenied      = errors.New("仓库不在当前授权内")
	ErrVersion     = errors.New("仓库或固定提交不匹配")
	ErrUnavailable = errors.New("仓库不可读或版本不可用")
	ErrLimit       = errors.New("资源超出读取预算")
	ErrClosed      = errors.New("工作区已释放")
	idPattern      = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,99}$`)
	refPattern     = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_./-]{0,240}$`)
	shaPattern     = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func safeRef(ref string) bool {
	return refPattern.MatchString(ref) && !strings.Contains(ref, "..") && !strings.Contains(ref, "//") && !strings.HasSuffix(ref, "/")
}

func canonical(raw string) (string, error) { return CanonicalURL(raw) }

func Validate(r Repo) error {
	conn, name, ok := strings.Cut(r.ID, "/")
	_, err := canonical(r.URL)
	if !ok || !idPattern.MatchString(conn) || !idPattern.MatchString(name) || err != nil || !safeRef(r.Ref) || r.Commit != "" && !shaPattern.MatchString(r.Commit) || shaPattern.MatchString(r.Ref) && r.Commit != "" && r.Commit != r.Ref {
		return ErrVersion
	}
	return nil
}

type permissionKey struct{}

// WithPermission binds live revocation checks to subsequent resource operations.
func WithPermission(ctx context.Context, allowed func(string) bool) context.Context {
	return context.WithValue(ctx, permissionKey{}, allowed)
}
func permit(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if allow, _ := ctx.Value(permissionKey{}).(func(string) bool); allow != nil && !allow(id) {
		return ErrDenied
	}
	return nil
}

// The Git subprocess never checks out, builds or runs repository content. Do
// not inherit per-user credential helpers, url rewrites or Git control vars.
func command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	base := []string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "credential.helper=", "-c", "http.followRedirects=false", "-c", "http.version=HTTP/1.1", "-c", "protocol.allow=never", "-c", "protocol.https.allow=always", "-c", "fetch.fsckObjects=true", "-c", "gc.auto=0"}
	cmd := exec.CommandContext(ctx, "git", append(base, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GIT_NO_REPLACE_OBJECTS=1", "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1"}
	return cmd
}
func git(ctx context.Context, dir string, args ...string) (string, error) {
	b, err := command(ctx, dir, args...).Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", ErrUnavailable
	}
	return strings.TrimSuffix(string(b), "\n"), nil
}

type GitHubAdapter struct {
	cache, mirrors string
	specs          map[string]Repo
}

func NewGitHubAdapter(cache string, specs []Repo) (*GitHubAdapter, error) {
	a := &GitHubAdapter{cache: cache, mirrors: os.Getenv("ATLAS_MIRRORS"), specs: map[string]Repo{}}
	for _, r := range specs {
		if err := Validate(r); err != nil {
			return nil, err
		}
		if _, exists := a.specs[r.ID]; exists {
			return nil, ErrVersion
		}
		r.URL, _ = canonical(r.URL)
		r.Dir = ""
		a.specs[r.ID] = r
	}
	return a, nil
}

func origin(ctx context.Context, dir, url string) error {
	raw, err := git(ctx, dir, "config", "--local", "--get", "remote.origin.url")
	if err != nil {
		return err
	}
	actual, err := canonical(raw)
	if err != nil || actual != url && !(strings.HasPrefix(url, "https://github.com/") && strings.EqualFold(actual, url)) {
		return ErrVersion
	}
	return nil
}

// Serialize writes to the same cache without blocking unrelated hosts.
var fetchLocks [64]sync.Mutex

// source resolves a ref exactly once. Pinned retries use the object hash.
func (a *GitHubAdapter) source(ctx context.Context, id, ref string) (string, string, error) {
	r, ok := a.specs[id]
	if !ok {
		return "", "", ErrDenied
	}
	if err := permit(ctx, id); err != nil {
		return "", "", err
	}
	if !safeRef(ref) {
		return "", "", ErrVersion
	}
	var dir string
	if a.mirrors != "" {
		name := strings.TrimPrefix(r.URL, "https://")
		dir = filepath.Join(a.mirrors, name)
		if _, err := os.Stat(dir); os.IsNotExist(err) && strings.HasPrefix(name, "github.com/") {
			dir = filepath.Join(a.mirrors, strings.TrimPrefix(name, "github.com/"))
			if _, err := os.Stat(dir); os.IsNotExist(err) {
				dir = filepath.Join(a.mirrors, filepath.Base(name))
			}
		}
		if err := origin(ctx, dir, r.URL); err != nil {
			return "", "", err
		}
	} else {
		if a.cache == "" {
			return "", "", ErrUnavailable
		}
		key := sha256.Sum256([]byte(r.URL))
		dir = filepath.Join(a.cache, hex.EncodeToString(key[:])+".git")
		fetchLock := &fetchLocks[key[0]%64]
		fetchLock.Lock()
		defer fetchLock.Unlock()
		if err := permit(ctx, id); err != nil {
			return "", "", err
		}
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			if os.MkdirAll(dir, 0700) != nil {
				return "", "", ErrUnavailable
			}
			if _, err := git(ctx, dir, "init", "--bare", "--template="); err != nil {
				return "", "", err
			}
			if _, err := git(ctx, dir, "remote", "add", "origin", fetchURL(r.URL)); err != nil {
				return "", "", err
			}
		}
		if err := origin(ctx, dir, r.URL); err != nil {
			return "", "", err
		}
		if shaPattern.MatchString(ref) {
			if kind, err := git(ctx, dir, "cat-file", "-t", ref); err == nil && kind == "commit" {
				return dir, ref, nil
			}
		}
		if _, err := git(ctx, dir, "fetch", "--quiet", "--no-tags", "--no-recurse-submodules", "--depth=1", fetchURL(r.URL), ref); err != nil {
			return "", "", err
		}
		ref = "FETCH_HEAD"
	}
	hash, err := git(ctx, dir, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil && a.mirrors != "" && !shaPattern.MatchString(ref) {
		hash, err = git(ctx, dir, "rev-parse", "--verify", "--end-of-options", "refs/remotes/origin/"+ref+"^{commit}")
	}
	if err != nil || !shaPattern.MatchString(hash) {
		return "", "", ErrUnavailable
	}
	return dir, hash, nil
}

type Commit struct {
	Hash, Time string
	Parents    []string
}

func metadata(ctx context.Context, dir, hash string) (Commit, error) {
	// cat-file exposes real parents even when the fetch is shallow.
	raw, err := git(ctx, dir, "cat-file", "commit", hash)
	if err != nil {
		return Commit{}, err
	}
	t, err := git(ctx, dir, "show", "--no-patch", "--format=%cI", hash)
	if err != nil {
		return Commit{}, err
	}
	c := Commit{Hash: hash, Time: t}
	header, _, _ := strings.Cut(raw, "\n\n")
	for _, line := range strings.Split(header, "\n") {
		if p, ok := strings.CutPrefix(line, "parent "); ok && shaPattern.MatchString(p) {
			c.Parents = append(c.Parents, p)
		}
	}
	return c, nil
}
func (a *GitHubAdapter) ResolveRevision(ctx context.Context, id, ref string) (Repo, error) {
	r, ok := a.specs[id]
	if !ok {
		return Repo{}, ErrDenied
	}
	if ref == "" {
		ref = r.Ref
	}
	selected := ref
	if r.Commit != "" && ref != r.Ref && ref != r.Commit {
		return Repo{}, ErrVersion
	}
	if r.Commit != "" && ref == r.Ref {
		selected = r.Commit
	}
	dir, h, err := a.source(ctx, id, selected)
	if err != nil {
		return Repo{}, err
	}
	if shaPattern.MatchString(selected) && h != selected {
		return Repo{}, ErrVersion
	}
	c, err := metadata(ctx, dir, h)
	if err != nil {
		return Repo{}, err
	}
	if err := permit(ctx, id); err != nil {
		return Repo{}, err
	}
	if r.Commit != "" && (h != r.Commit || r.Time != "" && r.Time != c.Time) {
		return Repo{}, ErrVersion
	}
	r.Ref, r.Commit, r.Time = ref, h, c.Time
	return r, nil
}
func (a *GitHubAdapter) fixed(ctx context.Context, r Repo) (string, error) {
	spec, ok := a.specs[r.ID]
	if !ok {
		return "", ErrDenied
	}
	url, err := canonical(r.URL)
	if err != nil || spec.URL != url || !shaPattern.MatchString(r.Commit) || spec.Commit != "" && spec.Commit != r.Commit {
		return "", ErrVersion
	}
	dir, h, err := a.source(ctx, r.ID, r.Commit)
	if err != nil {
		return "", err
	}
	if h != r.Commit {
		return "", ErrVersion
	}
	return dir, nil
}
func (a *GitHubAdapter) GetCommit(ctx context.Context, r Repo) (Commit, error) {
	dir, err := a.fixed(ctx, r)
	if err != nil {
		return Commit{}, err
	}
	c, err := metadata(ctx, dir, r.Commit)
	if err != nil {
		return Commit{}, err
	}
	if err := permit(ctx, r.ID); err != nil {
		return Commit{}, err
	}
	if r.Time != "" && r.Time != c.Time {
		return Commit{}, ErrVersion
	}
	return c, nil
}

type resolvedKey struct{}

// WithResolved lets a durable workflow checkpoint one resolved revision before
// its checkout or a later repository can fail. No workspace path is supplied.
// Returning an error aborts acquisition and releases earlier checkouts.
func WithResolved(ctx context.Context, save func(Repo) error) context.Context {
	return context.WithValue(ctx, resolvedKey{}, save)
}

func Acquire(ctx context.Context, cacheDir string, specs []Repo) ([]Repo, error) {
	for _, spec := range specs {
		observe(ctx, Access{Repo: spec.ID, State: "requested"})
	}
	a, err := NewGitHubAdapter(cacheDir, specs)
	if err != nil {
		for _, spec := range specs {
			observe(ctx, Access{Repo: spec.ID, State: accessError(err)})
		}
		return nil, err
	}
	var repos []Repo
	for i, spec := range specs {
		pinned, err := a.ResolveRevision(ctx, spec.ID, spec.Ref)
		event := Access{Repo: spec.ID}
		if err == nil {
			event.Locked = pinned.Commit
			event.State = "resolved"
			observe(ctx, event)
		}
		if save, ok := ctx.Value(resolvedKey{}).(func(Repo) error); ok && err == nil && save != nil {
			err = save(pinned)
		}
		if err == nil {
			pinned, err = a.Checkout(ctx, pinned)
		}
		if err == nil {
			event.Actual = pinned.Commit
			if event.Actual == "" || event.Actual != event.Locked {
				Release([]Repo{pinned})
				err = ErrVersion
			}
		}
		if err != nil {
			event.State = accessError(err)
			observe(ctx, event)
			for _, rest := range specs[i+1:] {
				observe(ctx, Access{Repo: rest.ID, State: "skipped"})
			}
			Release(repos)
			return nil, fmt.Errorf("%s: %w", spec.ID, err)
		}
		event.State = "verified"
		observe(ctx, event)
		repos = append(repos, pinned)
	}
	return repos, nil
}

// CheckPermission rechecks cancellation and the current grant before a tool
// opens each workspace file, including files read outside RepositoryAdapter.
func CheckPermission(ctx context.Context, id string) error { return permit(ctx, id) }

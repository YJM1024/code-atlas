package resource

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type RepositoryAdapter interface {
	TestConnection(context.Context) error
	GetCapabilities() []string
	ListRepositories(context.Context, string, int) (Page[Repository], error)
	GetRepository(context.Context, string) (Repository, error)
	ListBranches(context.Context, string, int) (Page[Branch], error)
	ResolveRevision(context.Context, string, string) (Repo, error)
	GetCommit(context.Context, Repo) (Commit, error)
	Checkout(context.Context, Repo) (Repo, error)
	ListFiles(context.Context, Repo, string, int) (Page[File], error)
	ReadFile(context.Context, Repo, string, int, int) ([]Line, error)
	SearchCode(context.Context, []Repo, string, int) (Search, error)
	Diff(context.Context, string, string, string) ([]Change, error)
}

var _ RepositoryAdapter = (*GitHubAdapter)(nil)

type Repository struct{ ID, Name, URL, DefaultBranch string }
type Branch struct{ Name, Commit string }
type File struct {
	Path, Kind string
	Size       int64
}
type Line struct {
	Number int
	Text   string
}
type Hit struct {
	ID, Commit, Path string
	Line             int
}
type Coverage struct {
	ID, Commit     string
	Scanned, Total int
	Gaps           []string
}
type Search struct {
	Page[Hit]
	Coverage  []Coverage
	Truncated bool
}

func (a *GitHubAdapter) TestConnection(ctx context.Context) error {
	if len(a.specs) == 0 {
		return ErrDenied
	}
	for id, r := range a.specs {
		if _, err := a.ResolveRevision(ctx, id, r.Ref); err != nil {
			return err
		}
	}
	return nil
}
func (*GitHubAdapter) GetCapabilities() []string {
	return []string{"public-github", "public-gitlab", "public-opendev", "public-android-googlesource", "exact-commit", "branches", "tags", "pagination:64", "literal-text-search", "diff", "readonly", "max-files:50000", "max-bytes:268435456", "max-file:16777216"}
}

func (a *GitHubAdapter) branches(ctx context.Context, id string) (string, []Branch, error) {
	r, ok := a.specs[id]
	if !ok {
		return "", nil, ErrDenied
	}
	if err := permit(ctx, id); err != nil {
		return "", nil, err
	}
	var raw, def string
	var err error
	if a.mirrors != "" {
		selected := r.Ref
		if r.Commit != "" {
			selected = r.Commit
		}
		dir, _, e := a.source(ctx, id, selected)
		if e != nil {
			return "", nil, e
		}
		def, _ = git(ctx, dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
		if def == "" {
			def, _ = git(ctx, dir, "symbolic-ref", "--short", "HEAD")
		}
		def = strings.TrimPrefix(def, "origin/")
		raw, err = git(ctx, dir, "for-each-ref", "--format=%(objectname)%09%(refname)", "refs/heads", "refs/remotes/origin")
	} else {
		raw, err = git(ctx, "", "ls-remote", "--symref", fetchURL(r.URL), "HEAD", "refs/heads/*")
	}
	if err != nil {
		return "", nil, err
	}
	names := map[string]string{}
	for _, row := range strings.Split(raw, "\n") {
		value, key, _ := strings.Cut(row, "\t")
		if key == "HEAD" && strings.HasPrefix(value, "ref: refs/heads/") {
			def = strings.TrimPrefix(value, "ref: refs/heads/")
		}
		if strings.HasPrefix(key, "refs/heads/") {
			names[strings.TrimPrefix(key, "refs/heads/")] = value
		} else if name, ok := strings.CutPrefix(key, "refs/remotes/origin/"); ok && name != "HEAD" && names[name] == "" {
			names[name] = value
		}
	}
	var out []Branch
	for k, v := range names {
		out = append(out, Branch{k, v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if err := permit(ctx, id); err != nil {
		return "", nil, err
	}
	return def, out, nil
}
func (a *GitHubAdapter) ListBranches(ctx context.Context, id string, cursor int) (Page[Branch], error) {
	_, branches, err := a.branches(ctx, id)
	if err != nil {
		return Page[Branch]{}, err
	}
	return paginate(branches, cursor)
}
func (a *GitHubAdapter) GetRepository(ctx context.Context, id string) (Repository, error) {
	def, _, err := a.branches(ctx, id)
	if err != nil {
		return Repository{}, err
	}
	r := a.specs[id]
	return Repository{id, filepath.Base(r.URL), r.URL, def}, nil
}
func (a *GitHubAdapter) ListRepositories(ctx context.Context, filter string, cursor int) (Page[Repository], error) {
	if err := ctx.Err(); err != nil {
		return Page[Repository]{}, err
	}
	// Page IDs before contacting remotes. A large inventory should only
	// require metadata for visible rows.
	var ids []string
	for id := range a.specs {
		if strings.Contains(id, filter) && permit(ctx, id) == nil {
			ids = append(ids, id)
		}
	}
	if err := ctx.Err(); err != nil {
		return Page[Repository]{}, err
	}
	sort.Strings(ids)
	page, err := paginate(ids, cursor)
	if err != nil {
		return Page[Repository]{}, err
	}
	result := Page[Repository]{Next: page.Next}
	for _, id := range page.Items {
		repo, err := a.GetRepository(ctx, id)
		if err != nil {
			return Page[Repository]{}, err
		}
		result.Items = append(result.Items, repo)
	}
	return result, nil
}

// withWorkspace lends an existing pinned handle or leases a temporary one.
func (a *GitHubAdapter) withWorkspace(ctx context.Context, r Repo, use func(workspace) error) error {
	if err := permit(ctx, r.ID); err != nil {
		return err
	}
	spec, ok := a.specs[r.ID]
	if !ok || spec.URL != r.URL {
		return ErrDenied
	}
	if spec.Commit != "" && spec.Commit != r.Commit {
		return ErrVersion
	}
	if r.Dir == "" {
		var err error
		r, err = a.Checkout(ctx, r)
		if err != nil {
			return err
		}
		defer Release([]Repo{r})
	}
	value, ok := workspaces.Load(r.Dir)
	if !ok {
		return ErrClosed
	}
	ws := value.(workspace)
	if ws.r != r {
		return ErrVersion
	}
	return use(ws)
}
func (a *GitHubAdapter) ListFiles(ctx context.Context, r Repo, path string, cursor int) (Page[File], error) {
	prefix := ""
	if path != "" && path != "." {
		if !fs.ValidPath(path) {
			return Page[File]{}, ErrVersion
		}
		prefix = path + "/"
	}
	var entries []File
	seen := map[string]bool{}
	err := a.withWorkspace(ctx, r, func(ws workspace) error {
		for _, f := range ws.files {
			rest, ok := strings.CutPrefix(f.path, prefix)
			if !ok {
				continue
			}
			name, _, folder := strings.Cut(rest, "/")
			if folder {
				if !seen[name] {
					entries = append(entries, File{prefix + name, "directory", 0})
					seen[name] = true
				}
			} else {
				entries = append(entries, File{f.path, "file", f.size})
			}
		}
		return nil
	})
	if err != nil {
		return Page[File]{}, err
	}
	return paginate(entries, cursor)
}

func read(ctx context.Context, r Repo, b blob) ([]byte, error) {
	if err := permit(ctx, r.ID); err != nil {
		return nil, err
	}
	path := filepath.Join(r.Dir, b.path)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != b.size {
		return nil, ErrVersion
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer f.Close()
	var buf bytes.Buffer
	if err := checkBlob(b, f, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
func lines(raw []byte) [][]byte {
	if len(raw) == 0 {
		return nil
	}
	return bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n"))
}

// ReadFile uses inclusive 1-based line numbers, with 0 for an open bound.
func (a *GitHubAdapter) ReadFile(ctx context.Context, r Repo, path string, start, end int) ([]Line, error) {
	if !fs.ValidPath(path) || start < 0 || end < 0 || (end > 0 && start > end) {
		return nil, ErrVersion
	}
	var out []Line
	err := a.withWorkspace(ctx, r, func(ws workspace) error {
		for _, f := range ws.files {
			if f.path != path {
				continue
			}
			raw, err := read(ctx, ws.r, f)
			if err != nil {
				return err
			}
			for i, line := range lines(raw) {
				if i+1 >= start && (end == 0 || i+1 <= end) {
					out = append(out, Line{i + 1, string(line)})
				}
			}
			return nil
		}
		return ErrUnavailable
	})
	return out, err
}

func (a *GitHubAdapter) SearchCode(ctx context.Context, revs []Repo, query string, cursor int) (Search, error) {
	var result Search
	if query == "" || cursor < 0 {
		return result, ErrVersion
	}
	needle := []byte(query)
	index := 0
	for _, r := range revs {
		coverage := Coverage{ID: r.ID, Commit: r.Commit}
		start, count := len(result.Items), index
		err := a.withWorkspace(ctx, r, func(ws workspace) error {
			coverage.Total = len(ws.files) + len(ws.skipped)
			for _, path := range ws.skipped {
				coverage.Gaps = append(coverage.Gaps, "跳过软链接或子模块 "+path)
			}
			for _, f := range ws.files {
				raw, err := read(ctx, ws.r, f)
				if err != nil {
					return err
				}
				if bytes.IndexByte(raw, 0) >= 0 {
					coverage.Gaps = append(coverage.Gaps, "跳过二进制文件 "+f.path)
					continue
				}
				// Avoid allocating a slice for every line of large files.
				if !bytes.Contains(raw, needle) {
					coverage.Scanned++
					continue
				}
				for i := 0; len(raw) > 0; i++ {
					var line []byte
					line, raw, _ = bytes.Cut(raw, []byte("\n"))
					if !bytes.Contains(line, needle) {
						continue
					}
					if index >= cursor {
						if len(result.Items) == 64 {
							result.Next = index
							return nil
						}
						result.Items = append(result.Items, Hit{r.ID, r.Commit, f.path, i + 1})
					}
					index++
				}
				coverage.Scanned++
			}
			return nil
		})
		if err == nil {
			err = permit(ctx, r.ID)
		}
		if err != nil {
			result.Items = result.Items[:start]
			result.Next = 0
			index = count
			if err == ErrDenied {
				coverage = Coverage{ID: r.ID, Commit: r.Commit}
			}
			coverage.Gaps = append(coverage.Gaps, fmt.Sprint(err))
		}
		if coverage.Gaps != nil || result.Next != 0 {
			result.Truncated = true
		}
		result.Coverage = append(result.Coverage, coverage)
		if result.Next != 0 {
			for _, pending := range revs[len(result.Coverage):] {
				result.Coverage = append(result.Coverage, Coverage{ID: pending.ID, Commit: pending.Commit, Gaps: []string{"待续页检索"}})
			}
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return Search{}, err
	}
	for _, hit := range result.Items {
		if err := permit(ctx, hit.ID); err != nil {
			return Search{}, err
		}
	}
	return result, nil
}

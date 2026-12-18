package resource

import (
	"bufio"
	"context"
	"crypto/sha1" // Git object identity for SHA-1 repositories
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const (
	maxBytes = 256 << 20
	maxFile  = 16 << 20
	maxFiles = 50000
)

type blob struct {
	path, hash string
	size       int64
}

func tree(ctx context.Context, dir, hash string) ([]blob, []string, error) {
	out, err := git(ctx, dir, "ls-tree", "-r", "-l", "-z", hash)
	if err != nil {
		return nil, nil, err
	}
	var files []blob
	var skipped []string
	var total int64
	for _, entry := range strings.Split(out, "\x00") {
		if entry == "" {
			continue
		}
		info, path, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(info)
		if !ok || len(fields) != 4 || !fs.ValidPath(path) || strings.Contains(path, "\\") || strings.Contains("/"+strings.ToLower(path)+"/", "/.git/") {
			return nil, nil, ErrVersion
		}
		if len(files)+len(skipped) >= maxFiles {
			return nil, nil, ErrLimit
		}
		if fields[0] == "120000" || fields[0] == "160000" {
			skipped = append(skipped, path)
			continue
		}
		if fields[0] != "100644" && fields[0] != "100755" {
			return nil, nil, fmt.Errorf("%w: 非常规文件或子模块", ErrUnavailable)
		}
		size, err := strconv.ParseInt(fields[3], 10, 64)
		total += size
		if err != nil || size < 0 || size > maxFile || total > maxBytes {
			return nil, nil, ErrLimit
		}
		files = append(files, blob{path, fields[2], size})
	}
	return files, skipped, nil
}

type workspace struct {
	r         Repo
	files     []blob
	skipped   []string
	objectDir string
}

var workspaces sync.Map // Only directories created by Checkout can be released.

func (a *GitHubAdapter) Checkout(ctx context.Context, r Repo) (Repo, error) {
	src, err := a.fixed(ctx, r)
	if err != nil {
		return Repo{}, err
	}
	objectDir, err := git(ctx, src, "rev-parse", "--absolute-git-dir")
	if err != nil || !filepath.IsAbs(objectDir) {
		return Repo{}, ErrVersion
	}
	c, err := metadata(ctx, src, r.Commit)
	if err != nil {
		return Repo{}, err
	}
	if r.Time != "" && r.Time != c.Time {
		return Repo{}, ErrVersion
	}
	r.Time = c.Time
	files, skipped, err := tree(ctx, src, r.Commit)
	if err != nil {
		return Repo{}, err
	}
	if a.cache == "" || os.MkdirAll(a.cache, 0700) != nil {
		return Repo{}, ErrUnavailable
	}
	r.Dir, err = os.MkdirTemp(a.cache, "checkout-")
	if err != nil {
		return Repo{}, ErrUnavailable
	}
	if err := export(ctx, src, r, files); err != nil {
		cleanup(r.Dir)
		return Repo{}, err
	}
	r.Skipped = len(skipped)
	workspaces.Store(r.Dir, workspace{r, files, skipped, objectDir})
	return r, nil
}

// Export raw blobs, bypassing .gitattributes, smudge filters, symlinks and
// submodules. No executable bits or .git metadata reach the analyzer.
func export(ctx context.Context, src string, r Repo, files []blob) error {
	var input strings.Builder
	for _, f := range files {
		input.WriteString(f.hash + "\n")
	}
	child, cancel := context.WithCancel(ctx)
	cmd := command(child, src, "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(input.String())
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		cancel()
		return ErrUnavailable
	}
	defer func() { cancel(); pipe.Close(); cmd.Wait() }()
	br := bufio.NewReader(pipe)
	for _, f := range files {
		if err := permit(ctx, r.ID); err != nil {
			return err
		}
		line, err := br.ReadString('\n')
		if err != nil || line != fmt.Sprintf("%s blob %d\n", f.hash, f.size) {
			return ErrUnavailable
		}
		name := filepath.Join(r.Dir, f.path)
		if os.MkdirAll(filepath.Dir(name), 0700) != nil {
			return ErrUnavailable
		}
		file, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0400)
		if err != nil {
			return ErrUnavailable
		}
		err = checkBlob(f, br, file)
		closeErr := file.Close()
		sep, readErr := br.ReadByte()
		if err != nil || closeErr != nil || readErr != nil || sep != '\n' {
			return ErrVersion
		}
	}
	if filepath.WalkDir(r.Dir, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return os.Chmod(p, 0500)
		}
		return nil
	}) != nil {
		return ErrUnavailable
	}
	return nil
}

func checkBlob(f blob, r io.Reader, w io.Writer) error {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", f.size)
	if _, err := io.CopyN(io.MultiWriter(w, h), r, f.size); err != nil || fmt.Sprintf("%x", h.Sum(nil)) != f.hash {
		return ErrVersion
	}
	return nil
}
func cleanup(dir string) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, e error) error {
		if e == nil && d.IsDir() {
			return os.Chmod(p, 0700)
		}
		return e
	})
	os.RemoveAll(dir)
}
func Release(repos []Repo) {
	for _, r := range repos {
		if _, ok := workspaces.LoadAndDelete(r.Dir); ok {
			cleanup(r.Dir)
		}
	}
}

// Verify also accepts an operator-managed, clean Git checkout. Sparse files
// omitted by Git are never considered covered by that checkout.
func Verify(ctx context.Context, r Repo) error {
	if err := permit(ctx, r.ID); err != nil {
		return err
	}
	if r.Dir == "" || !shaPattern.MatchString(r.Commit) {
		return ErrVersion
	}
	value, ok := workspaces.Load(r.Dir)
	if !ok {
		if _, err := os.Stat(r.Dir); err != nil {
			return ErrClosed
		}
		url, err := canonical(r.URL)
		if err != nil || origin(ctx, r.Dir, url) != nil {
			return ErrVersion
		}
		hash, err := git(ctx, r.Dir, "rev-parse", "HEAD")
		if err != nil || hash != r.Commit {
			return ErrVersion
		}
		status, err := git(ctx, r.Dir, "status", "--porcelain", "--untracked-files=all", "--ignored", "--ignore-submodules=all")
		if err != nil || status != "" {
			return ErrVersion
		}
		return nil
	}
	ws := value.(workspace)
	if ws.r != r {
		return ErrVersion
	}
	expected := map[string]blob{}
	for _, b := range ws.files {
		expected[filepath.Join(r.Dir, b.path)] = b
	}
	err := filepath.WalkDir(r.Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return ErrUnavailable
		}
		if err := permit(ctx, r.ID); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, ok := expected[path]
		info, e := d.Info()
		if !ok || e != nil || !info.Mode().IsRegular() || info.Size() != b.size {
			return ErrVersion
		}
		file, e := os.Open(path)
		if e != nil {
			return ErrUnavailable
		}
		defer file.Close()
		delete(expected, path)
		return checkBlob(b, file, io.Discard)
	})
	if err != nil {
		return err
	}
	if len(expected) > 0 {
		return ErrVersion
	}
	return nil
}

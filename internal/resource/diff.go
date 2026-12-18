package resource

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

type Change struct{ Status, Path, Previous string }

func (a *GitHubAdapter) Diff(ctx context.Context, id, base, head string) ([]Change, error) {
	if !shaPattern.MatchString(base) || !shaPattern.MatchString(head) {
		return nil, ErrVersion
	}
	dir, b, err := a.source(ctx, id, base)
	if err != nil {
		return nil, err
	}
	_, h, err := a.source(ctx, id, head)
	if err != nil {
		return nil, err
	}
	if b != base || h != head {
		return nil, ErrVersion
	}
	if err := permit(ctx, id); err != nil {
		return nil, err
	}
	data, err := git(ctx, dir, "diff", "--no-ext-diff", "--no-textconv", "--name-status", "-z", "-M", base, head, "--")
	if err != nil {
		return nil, err
	}
	var changes []Change
	for data != "" {
		var c Change
		c.Status, data, _ = strings.Cut(data, "\x00")
		if strings.HasPrefix(c.Status, "R") || strings.HasPrefix(c.Status, "C") {
			c.Previous, data, _ = strings.Cut(data, "\x00")
		}
		c.Path, data, _ = strings.Cut(data, "\x00")
		if c.Status == "" || c.Path == "" {
			return nil, ErrVersion
		}
		changes = append(changes, c)
	}
	if err := permit(ctx, id); err != nil {
		return nil, err
	}
	return changes, nil
}

// Changes compares complete locked inventories. A changed commit is retained
// even for identical trees. Any failed check discards the partial report.
func Changes(ctx context.Context, cacheDir string, old, current []Repo) ([]string, error) {
	previous, err := NewGitHubAdapter(cacheDir, old)
	if err != nil {
		return nil, err
	}
	next, err := NewGitHubAdapter(cacheDir, current)
	if err != nil {
		return nil, err
	}
	for _, inventory := range []*GitHubAdapter{previous, next} {
		for id, r := range inventory.specs {
			if err := permit(ctx, id); err != nil {
				return nil, err
			}
			if !shaPattern.MatchString(r.Commit) {
				return nil, ErrVersion
			}
		}
	}
	var out []string
	for id, b := range previous.specs {
		if err := permit(ctx, id); err != nil {
			return nil, err
		}
		h, ok := next.specs[id]
		if !ok {
			out = append(out, id+" 移出范围")
			continue
		}
		if b.URL != h.URL {
			out = append(out, id+" 仓库来源改变")
			continue
		}
		if b.Commit == h.Commit && shaPattern.MatchString(b.Commit) {
			continue
		}
		edits, err := next.Diff(ctx, id, b.Commit, h.Commit)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		out = append(out, fmt.Sprintf("%s %s → %s", id, b.Commit, h.Commit))
		for _, edit := range edits {
			path := edit.Path
			if edit.Previous != "" {
				path = edit.Previous + " → " + path
			}
			out = append(out, fmt.Sprintf("%s %s %s", id, edit.Status, path))
		}
	}
	for id := range next.specs {
		if err := permit(ctx, id); err != nil {
			return nil, err
		}
		if _, ok := previous.specs[id]; !ok {
			out = append(out, id+" 新增仓库")
		}
	}
	sort.Strings(out)
	return out, nil
}

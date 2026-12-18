// Package intel prepares derived navigation data without a question or model.
// A Cache belongs to one workspace. Files, permissions and commits still come
// from the host on every refresh, including a cache hit.
package intel

import (
	"codeatlas/internal/semantic"
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"strings"
	"sync"
)

const Version = "semantic-v2"
const maxScopes = 24
const maxWeight = 12 << 20

type Scope struct {
	Env, Repo, Policy string
}
type Document struct{ Path, Text string }
type Stats struct {
	Repo       string `json:"repo"`
	Commit     string `json:"commit"`
	Files      int    `json:"files"`
	Parsed     int    `json:"parsed"`
	Reused     int    `json:"reused"`
	Removed    int    `json:"removed"`
	Comparable bool   `json:"comparable"`
	Previous   string `json:"previous,omitempty"`
	Partial    int    `json:"partial"`
	Symbols    int    `json:"symbols"`
	Edges      int    `json:"edges"`
}
type Snapshot struct {
	Stats Stats
	Graph *semantic.Index
}
type blob struct {
	hash [32]byte
	unit *semantic.Unit
}
type revision struct {
	entries map[string]blob
	weight  int
}

// A manifest retains only path fingerprints, never source or syntax units.
// It outlives a heavy revision, bounded separately by the number of scopes.
type manifest struct {
	commit   string
	paths    map[[32]byte]struct{}
	sequence uint64
}
type Cache struct {
	manifests map[Scope]*manifest
	sequence  uint64
	mu        sync.Mutex
	scopes    map[Scope]*revision
	epoch     uint64
	weight    int
}

func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scopes = nil
	c.manifests = nil
	c.epoch++
	c.weight = 0
}

// Refresh processes a full authorized manifest. Content-addressed syntax units
// may cross revisions of the same scope. Relink the whole graph even on an
// unchanged caller: a new definition can invalidate a prior negative lookup.
func (c *Cache) Refresh(ctx context.Context, key Scope, commit string, docs []Document, permit func() error) (Snapshot, error) {
	if key.Repo == "" || key.Policy == "" || commit == "" || permit == nil || len(docs) > 8192 {
		return Snapshot{}, errors.New("incomplete index scope or manifest exceeds limit")
	}
	check := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return permit()
	}
	if err := check(); err != nil {
		return Snapshot{}, err
	}
	c.mu.Lock()
	prev, prior, epoch := c.scopes[key], c.manifests[key], c.epoch
	c.mu.Unlock()
	next := &revision{entries: make(map[string]blob, len(docs))}
	current := &manifest{commit: commit, paths: make(map[[32]byte]struct{}, len(docs))}
	stats := Stats{Repo: key.Repo, Commit: commit, Files: len(docs)}
	units := make([]*semantic.Unit, 0, len(docs))
	size := 0
	for _, f := range docs {
		if err := check(); err != nil {
			return Snapshot{}, err
		}
		if _, ok := next.entries[f.Path]; ok || !fs.ValidPath(f.Path) || f.Path == "." || strings.ContainsAny(f.Path, "\\\x00\n\r") {
			return Snapshot{}, errors.New("invalid manifest entry")
		}
		current.paths[sha256.Sum256([]byte(f.Path))] = struct{}{}
		digest := sha256.Sum256([]byte(f.Text))
		var entry blob
		if prev != nil {
			entry = prev.entries[f.Path]
		}
		size += len(f.Text)
		if size > 64<<20 {
			return Snapshot{}, errors.New("manifest byte limit")
		}
		if entry.unit != nil && entry.hash == digest {
			stats.Reused++
		} else {
			entry = blob{digest, semantic.Parse(f.Path, f.Text)}
			stats.Parsed++
		}
		if entry.unit.Partial {
			stats.Partial++
		}
		next.entries[strings.Clone(f.Path)] = entry
		next.weight += len(f.Text) + 256
		units = append(units, entry.unit)
	}
	if prior != nil {
		stats.Comparable, stats.Previous = true, prior.commit
		for name := range prior.paths {
			if _, ok := current.paths[name]; !ok {
				stats.Removed++
			}
		}
	}
	if err := check(); err != nil {
		return Snapshot{}, err
	}
	graph := semantic.Build(key.Repo, commit, units)
	stats.Symbols, stats.Edges = graph.Stats()
	if err := check(); err != nil {
		return Snapshot{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.epoch != epoch {
		return Snapshot{}, errors.New("index scope changed")
	}
	// Never let a slow refresh overwrite a concurrently installed manifest.
	if c.manifests[key] == prior {
		if c.manifests == nil {
			c.manifests = make(map[Scope]*manifest)
		}
		if prior == nil && len(c.manifests) >= maxScopes {
			var oldest Scope
			for k, m := range c.manifests {
				if c.manifests[oldest] == nil || m.sequence < c.manifests[oldest].sequence {
					oldest = k
				}
			}
			delete(c.manifests, oldest)
			if evicted := c.scopes[oldest]; evicted != nil {
				delete(c.scopes, oldest)
				c.weight -= evicted.weight
			}
		}
		c.sequence++
		current.sequence = c.sequence
		c.manifests[key] = current
		if prev := c.scopes[key]; prev != nil {
			delete(c.scopes, key)
			c.weight -= prev.weight
		}
		if next.weight <= maxWeight {
			for len(c.scopes) >= maxScopes || c.weight+next.weight > maxWeight {
				for k, r := range c.scopes {
					delete(c.scopes, k)
					c.weight -= r.weight
					break
				}
			}
			if c.scopes == nil {
				c.scopes = make(map[Scope]*revision)
			}
			c.scopes[key] = next
			c.weight += next.weight
		}
	}
	return Snapshot{Stats: stats, Graph: graph}, nil
}

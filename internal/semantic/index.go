// Package semantic builds a read-only intra-package structural index. Edges
// locate source to read. No edge certifies execution or substitutes for a read.
package semantic

import (
	"crypto/sha256"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

type Edge struct {
	Kind, From, To, File, TargetFile, Status string
	Line, TargetLine                         int
}

// Unit owns a redacted syntax tree. Build never changes it.
type Unit struct {
	Partial     bool
	conditional bool
	file        string
	tree        *ast.File
	lines       []int
	lengths     map[token.Pos][sha256.Size]byte
	size, nodes int
}

type Index struct {
	owners  []string
	symbols int
	edges   []Edge
	// Truncated indicates a resource limit or an unsupported control-flow construct.
	Truncated bool
}

const (
	maxNodes = 500000
	maxEdges = 80000
)

// Parse suppresses comments, directives and literal payloads before caching.
func Parse(name, source string) *Unit {
	u := &Unit{file: strings.Clone(name), Partial: true}
	if !fs.ValidPath(name) || len(name) > 512 || path.Ext(name) != ".go" || len(source) > 1<<20 {
		return u
	}
	set := token.NewFileSet()
	tree, err := parser.ParseFile(set, name, source, parser.SkipObjectResolution)
	if err != nil || tree == nil {
		return u
	}
	depth := 0
	limited := false
	ast.Inspect(tree, func(n ast.Node) bool {
		if n == nil {
			depth--
			return true
		}
		if limited || depth > 192 || u.nodes > 60000 {
			limited = true
			return false
		}
		depth++
		u.nodes++
		switch v := n.(type) {
		case *ast.ArrayType:
			// Preserve only equality of direct dimensions, not the source
			// payload. The literal itself is redacted by the next visit.
			if lit, ok := ast.Unparen(v.Len).(*ast.BasicLit); ok && lit.Kind == token.INT {
				if n, err := strconv.ParseUint(lit.Value, 0, 63); err == nil {
					if u.lengths == nil {
						u.lengths = make(map[token.Pos][sha256.Size]byte)
					}
					u.lengths[lit.Pos()] = sha256.Sum256([]byte(strconv.FormatUint(n, 10)))
				}
			}
		case *ast.Ident:
			if len(v.Name) > 160 {
				limited = true
			}
			v.Name = strings.Clone(v.Name)
		case *ast.BasicLit:
			switch v.Kind {
			case token.STRING:
				v.Value = "\"\""
			case token.CHAR:
				v.Value = "'x'"
			case token.FLOAT:
				v.Value = "1.0"
			case token.IMAG:
				v.Value = "1i"
			default:
				v.Value = "1"
			}
		}
		return true
	})
	if limited {
		return u
	}
	// No target GOOS, GOARCH or build tag set is supplied. Treat tagged
	// implementations as conditional even when only one is visible.
	for _, line := range strings.Split(source[:set.PositionFor(tree.Package, false).Offset], "\n") {
		line = strings.TrimSpace(line)
		if constraint.IsGoBuild(line) || constraint.IsPlusBuild(line) {
			u.conditional = true
			break
		}
	}
	base := strings.TrimSuffix(path.Base(name), ".go")
	if k := strings.LastIndex(base, "_"); k >= 0 {
		switch base[k+1:] {
		case "test", "aix", "android", "darwin", "dragonfly", "freebsd", "illumos", "ios", "js", "linux", "netbsd", "openbsd", "plan9", "solaris", "wasip1", "windows", "386", "amd64", "arm", "arm64", "loong64", "mips", "mips64", "mips64le", "mipsle", "ppc64", "ppc64le", "riscv64", "s390x", "wasm":
			u.conditional = true
		}
	}
	u.Partial = false
	u.lines = slices.Clone(set.File(tree.Pos()).Lines())
	u.size = len(source)
	u.tree = tree
	return u
}

// Give identical dimensions identical synthetic lengths across the whole
// package. Keep them above the literal element budget so the placeholders
// don't introduce spurious "index out of bounds" errors in composite values.
func (u *Unit) restoreShapes(file *ast.File, offset int, lengths map[[sha256.Size]byte]int) {
	if len(u.lengths) == 0 {
		return
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok {
			if key, ok := u.lengths[lit.Pos()-token.Pos(offset)]; ok {
				if _, known := lengths[key]; !known {
					lengths[key] = maxNodes + 1 + len(lengths)
				}
				lit.Value = strconv.Itoa(lengths[key])
			}
		}
		return true
	})
}

// Build binds only files in the same directory and declared Go package.
func Build(repo, commit string, units []*Unit) *Index {
	idx := new(Index)
	if len(units) > 8192 {
		idx.Truncated = true
		return idx
	}
	groups := map[string][]*Unit{}
	incomplete := map[string]bool{}
	count := 0
	for _, u := range units {
		if u == nil {
			continue
		}
		dir := path.Dir(u.file)
		if u.Partial || u.tree == nil {
			if path.Ext(u.file) == ".go" {
				incomplete[dir] = true
			}
			continue
		}
		count += u.nodes
		if count > maxNodes {
			idx.Truncated = true
			return idx
		}
		key := dir + "\x00" + u.tree.Name.Name
		groups[key] = append(groups[key], u)
	}
	var keys []string
	for k := range groups {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, key := range keys {
		group := groups[key]
		slices.SortFunc(group, func(a, b *Unit) int { return strings.Compare(a.file, b.file) })
		idx.bind(repo, commit, group, incomplete[path.Dir(group[0].file)])
	}
	return idx
}

func (i *Index) Stats() (symbols, edges int) { return i.symbols, len(i.edges) }

// Query accepts function, type, file or identifier fragments. A blank hint
// list enumerates structural edges. The caller receives detached values.
func (i *Index) Query(hints []string, limit int) []Edge {
	if limit <= 0 {
		return nil
	}
	limit = min(limit, 1024)
	var words []string
	for _, h := range hints[:min(len(hints), 32)] {
		if h = strings.TrimSpace(h); h != "" && len(h) <= 512 {
			words = append(words, strings.ToLower(h))
		}
	}
	// Spread a small first page over distinct kinds of evidence. A long
	// declaration list or a single large expression must not crowd out calls.
	var buckets [9][]int
	for j, e := range i.edges {
		group := 8
		switch e.Kind {
		case "call":
			group = 0
		case "argument", "receiver":
			group = 1
		case "result":
			group = 2
		case "condition", "case":
			group = 3
		case "return", "panic":
			group = 4
		case "assign", "choice.then", "choice.else":
			group = 5
		case "skip":
			group = 6
		case "declare":
			group = 7
		}
		if len(buckets[group]) >= limit {
			continue
		}
		if len(hints) > 0 {
			if !containsHint(i.owners[j], words) && !containsHint(e.From, words) && !containsHint(e.To, words) && !containsHint(e.File, words) && !containsHint(e.TargetFile, words) {
				continue
			}
		}
		buckets[group] = append(buckets[group], j)
	}
	var out []Edge
	for n := 0; len(out) < limit; n++ {
		before := len(out)
		for _, group := range buckets {
			if n < len(group) {
				out = append(out, i.edges[group[n]])
			}
			if len(out) == limit {
				break
			}
		}
		if len(out) == before {
			break
		}
	}
	return out
}
func containsHint(label string, words []string) bool {
	label = strings.ToLower(label)
	for _, word := range words {
		if strings.Contains(label, word) {
			return true
		}
	}
	return false
}

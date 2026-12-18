package analysis

import (
	"regexp"
	"sort"
	"strings"
)

// A rare common symbol is useful for choosing another inspection site. It
// cannot justify a call, control transfer or data-flow edge by itself.
type marker struct {
	source, step, name string
	weight             int
}

var symbolPart = regexp.MustCompile(`[A-Z]+[a-z]*|[a-z]+|[0-9]+`)
var signalLiteral = regexp.MustCompile(`^(?:--|/)?[A-Za-z][A-Za-z0-9_-]{3,64}(?:=)?$`)

func (x *index) signals(fn *function, t tokens) {
	seen := map[string]bool{}
	add := func(name string, line, weight int) {
		if len(name) < 6 || len(name) > 80 || seen[name] || len(seen) > 64 {
			return
		}
		seen[name] = true
		parts := symbolPart.FindAllString(name, 10)
		if len(parts) < 2 && weight < 4 {
			return
		}
		var words []string
		for _, part := range parts {
			words = append(words, strings.ToLower(part))
		}
		key := strings.Join(words, "")
		if len(key) < 6 {
			return
		}
		id := ""
		for _, step := range fn.src.Steps {
			if step.Line <= line && line <= step.End && (line == fn.first || strings.Contains(step.Detail, name)) {
				id = step.ID
				break
			}
		}
		if id == "" {
			// Keep a precise position even for an argument hidden by expression compaction.
			if weight < 4 || len(fn.src.Steps) > 1022 {
				return
			}
			id = fn.src.add(Step{Line: line, End: line, Kind: "symbol", Function: fn.title(), File: fn.filename, Detail: "标识符 " + name, Note: "符号检索线索，未证明跨仓调用"})
		}
		m := marker{fn.src.ID, id, name, weight}
		if len(x.markers[key]) <= 16 {
			x.markers[key] = append(x.markers[key], m)
		}
		if len(words) >= 3 {
			sort.Strings(words)
			k := "~" + strings.Join(words, "/")
			m.weight--
			if len(x.markers[k]) <= 16 {
				x.markers[k] = append(x.markers[k], m)
			}
		}
	}
	add(fn.name, fn.first, 5)
	if fn.owner != "" {
		add(fn.owner, fn.first, 3)
	}
	for i := fn.open; i < fn.end; i++ {
		name := t.at(i)
		if ident(name) {
			weight := 1
			if t.at(i+1) == "(" {
				weight = 3
			}
			if len(name) > 8 && strings.Contains(name, "_") && strings.ToUpper(name) == name {
				weight = 4
			}
			if weight >= 3 || len(name) > 10 {
				add(name, t[i].line, weight)
			}
		} else if val := literal(name); len(val) >= 6 && signalLiteral.MatchString(val) {
			if strings.HasPrefix(val, "--") || strings.HasPrefix(val, "/") {
				add(strings.TrimSuffix(val, "="), t[i].line, 5)
			}
		}
	}
}

type clue struct {
	a, b  marker
	score int
}

func (g *graph) relatedSymbols(sources []Source, from, to *index) []clue {
	priority := map[string]int{}
	for i, s := range sources {
		n := 1
		if i < 8 {
			n = 3
		}
		if g.rank[s.ID] >= 200 {
			n = 6
		}
		priority[s.ID] = n
	}
	matches := map[arc]clue{}
	for key, origins := range from.markers {
		peers := to.markers[key]
		if len(origins) > 16 || len(peers) == 0 || len(peers) > 16 {
			continue
		}
		for _, a := range origins {
			if priority[a.source] == 0 {
				continue
			}
			for _, b := range peers {
				if a.weight+b.weight < 6 || len(key) < 9 && (a.weight < 4 || b.weight < 4) {
					continue
				}
				score := priority[a.source]*4 + a.weight + b.weight + min(len(key), 24) - len(origins) - len(peers)
				if score < 21 {
					continue
				}
				k := arc{a.source, b.source}
				best := matches[k]
				if score > best.score || score == best.score && a.name+" "+b.name < best.a.name+" "+best.b.name {
					matches[k] = clue{a, b, score}
				}
			}
		}
	}
	var found []clue
	for _, c := range matches {
		found = append(found, c)
	}
	sort.Slice(found, func(i, j int) bool {
		a, b := found[i], found[j]
		if a.score != b.score {
			return a.score > b.score
		}
		return a.a.source+a.b.source < b.a.source+b.b.source
	})
	return found[:min(4, len(found))]
}

package analysis

// A local binding can shadow either the Fetch API or its global receiver.
// Record lexical scopes before extracting calls so declaration order cannot
// turn uses in a temporal dead zone into external HTTP requests.
type fetchScope struct{ first, end int }

func fetchBindings(ts tokens) map[string][]fetchScope {
	found := make(map[string][]fetchScope)
	var blocks []fetchScope
	add := func(name string, scope fetchScope) {
		switch name {
		case "fetch", "window", "globalThis", "self":
			found[name] = append(found[name], scope)
		}
	}
	// A block body has an exact end. A concise arrow body ends at the
	// enclosing expression separator, skipping paired subexpressions.
	body := func(start int) fetchScope {
		if ts.at(start) == "{" && ts[start].mate > start {
			return fetchScope{start, ts[start].mate}
		}
		end := start
		for end < len(ts) && ts.at(end) != ";" && ts.at(end) != "," && ts.at(end) != ")" && ts.at(end) != "}" && ts.at(end) != "]" {
			if ts[end].mate > end {
				end = ts[end].mate
			}
			end++
		}
		return fetchScope{start, end}
	}
	for i, t := range ts {
		for len(blocks) > 0 && i >= blocks[len(blocks)-1].end {
			blocks = blocks[:len(blocks)-1]
		}
		scope := fetchScope{0, len(ts)}
		if len(blocks) > 0 {
			scope = blocks[len(blocks)-1]
		}
		switch t.text {
		case "{":
			if t.mate > i {
				blocks = append(blocks, fetchScope{i, t.mate})
			}
		case "var", "let", "const", "function", "class", "import":
			if t.text == "var" {
				scope = fetchScope{0, len(ts)}
			} // could escape a nested block
			add(ts.at(i+1), scope)
			if ts.at(i+1) == "{" || ts.at(i+1) == "[" {
				for k := i + 2; k < ts[i+1].mate; k++ {
					if ts.at(k+1) != ":" && ts.at(k+1) != "as" {
						add(ts.at(k), scope)
					}
				}
			}
		case "=>":
			if ident(ts.at(i - 1)) {
				add(ts.at(i-1), body(i+1))
			}
		case "(":
			if t.mate <= i {
				continue
			}
			next := t.mate + 1
			// TypeScript return type annotations precede a body or arrow.
			if ts.at(next) == ":" {
				for next < len(ts) && next-t.mate < 64 && ts.at(next) != "{" && ts.at(next) != "=>" && ts.at(next) != ";" {
					next++
				}
			}
			if ts.at(next) == "=>" {
				next++
			} else if ts.at(next) != "{" || controls[ts.at(i-1)] != "" && ts.at(i-1) != "catch" {
				continue
			}
			fn := body(next)
			for k := i + 1; k < t.mate; k++ {
				if k == i+1 || ts.at(k-1) == "," || ts.at(k-1) == "{" || ts.at(k-1) == "[" {
					add(ts.at(k), fn)
				}
				if ts[k].mate > k && ts.at(k) == "(" {
					k = ts[k].mate
				}
			}
		}
	}
	return found
}

func globalFetch(ts tokens, pos int, bindings map[string][]fetchScope) bool {
	name := "fetch"
	switch ts.at(pos - 1) {
	case ".", "?.":
		name = ts.at(pos - 2)
		if name != "window" && name != "globalThis" && name != "self" || ts.at(pos-3) == "." || ts.at(pos-3) == "?." {
			return false
		}
	case "->", "::":
		return false
	}
	for _, scope := range bindings[name] {
		if scope.first <= pos && pos < scope.end {
			return false
		}
	}
	return true
}

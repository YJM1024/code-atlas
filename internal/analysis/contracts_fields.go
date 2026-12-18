package analysis

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"codeatlas/internal/resource"
)

// Read GraphQL operation and SDL roots, never their nested fields. Paired
// tokens skip input objects, arguments, directives and nested selections.
func (c *contractIndex) graphQL(f file, offset int) {
	_, t := lex("document.gql", f.body)
	for i := 0; i < len(t); i++ {
		if t[i].mate > i {
			i = t[i].mate
			continue
		}
		op := strings.ToLower(t.at(i))
		if op != "query" && op != "mutation" && op != "subscription" {
			continue
		}
		client := t.at(i-1) != "type"
		if (client && t.at(i) != op) || (!client && t.at(i) != strings.ToUpper(op[:1])+op[1:]) {
			continue
		}
		j := i + 1
		for ; j < len(t) && t.at(j) != "{"; j++ {
			if t.at(j) == "(" {
				if t[j].mate < 0 {
					return
				}
				j = t[j].mate
			}
		}
		if j >= len(t) || t[j].mate < 0 {
			return
		}
		end := t[j].mate
		for k := j + 1; k < end; {
			if t[k].mate > k {
				k = t[k].mate + 1
				continue
			}
			if t.at(k) == "@" {
				k += 2
				continue
			}
			if t.at(k) == "." {
				for k < end && t.at(k) == "." {
					k++
				}
				if t.at(k) == "on" {
					k++
				}
				k++
				continue
			}
			if !ident(t.at(k)) {
				k++
				continue
			}
			if client && t.at(k+1) == ":" {
				k += 2
			}
			field := t.at(k)
			if k >= end || !ident(field) {
				break
			}
			st := Step{File: f.name, Line: offset + t[k].line, End: offset + t[k].line, Function: field, Kind: "binding"}
			k++
			if t.at(k) == "(" {
				if t[k].mate < 0 {
					break
				}
				k = t[k].mate + 1
			}
			if !client {
				if t.at(k) != ":" {
					break
				}
				k++
				if t.at(k) == "[" && t[k].mate > k {
					k = t[k].mate + 1
				} else if ident(t.at(k)) {
					k++
				} else {
					break
				}
				if t.at(k) == "!" {
					k++
				}
			}
			root := i
			if !client {
				root--
			}
			st.End = max(st.End, offset+t[k-1].line)
			c.insert(contractSite{endpoint: endpoint{resource.Lookup{Protocol: "graphql", Service: op, Method: field}, client}, at: st,
				witness: Step{File: f.name, Line: offset + t[root].line, End: offset + t[j].line}})
		}
		i = end
	}
}

var (
	dynamicCall = regexp.MustCompile(`\b(?:bus|broker|producer|consumer|channel|publisher)\.(?i:send|publish|subscribe)\s*\(`)
	fetchURL    = regexp.MustCompile(`^["'](?:https?://[\w.:-]+)?(/[\w./{}-]*)["']$`)
	fetchMethod = regexp.MustCompile(`^["']([A-Za-z]+)["']$`)
	blockScalar = regexp.MustCompile(`(?:^|[:\-]\s+)[|>][0-9+-]{0,2}\s*(?:#.*)?$`)
	requestCall = regexp.MustCompile(`\b(?:(?:requests\.request|http\.NewRequest)\s*\(|http\.NewRequestWithContext\s*\(\s*\w+\s*,)\s*["'](GET|POST|PATCH|PUT|DELETE|HEAD)["']\s*,\s*["'](?:https?://[\w.:-]+)?(/[\w./{}-]*)["']\s*[,)]`)
	envCall     = regexp.MustCompile(`\b(?:os\.Getenv|os\.LookupEnv|os\.getenv|System\.getenv|System\.getProperty|config\.get)\s*\(\s*["']([A-Za-z_][\w.-]{1,95})["']\s*[,)]`)
	messageCall = regexp.MustCompile(`\b(?:producer|consumer|broker|bus|publisher|channel)\.(Publish|Send|Subscribe|publish|send|subscribe)\s*\(\s*["']([\w.-]+)["']\s*,`)
)

// A literal prefix is insufficient: later spread or computed keys can
// replace the verb. Only accept an entire, balanced options object.
func fetchContract(t tokens, open int) (endpoint, bool) {
	end := t[open].mate
	url := fetchURL.FindStringSubmatch(t.at(open + 1))
	if end < open+2 || url == nil {
		return endpoint{}, false
	}
	method := "GET"
	if end == open+2 {
		return httpKey(method, url[1], true), true
	}
	if t.at(open+2) != "," || t.at(open+3) != "{" || t[open+3].mate != end-1 {
		return endpoint{}, false
	}
	seenMethod := false
	for i := open + 4; i < end-1; {
		key := t.at(i)
		if !ident(key) {
			if len(key) < 3 || (key[0] != '\'' && key[0] != '"') || strings.Contains(key, "\\") {
				return endpoint{}, false
			}
			key = key[1 : len(key)-1]
		}
		i++
		if key == "method" {
			m := fetchMethod.FindStringSubmatch(t.at(i + 1))
			if seenMethod || t.at(i) != ":" || m == nil {
				return endpoint{}, false
			}
			seenMethod, method = true, m[1]
			i += 2
		} else if t.at(i) == ":" {
			i++
			for i < end-1 && t.at(i) != "," {
				if t[i].mate > i {
					i = t[i].mate
				}
				i++
			}
		}
		if i < end-1 && t.at(i) != "," {
			return endpoint{}, false
		}
		i++
	}
	return httpKey(method, url[1], true), true
}

func (c *contractIndex) code(x *index, f file) {
	// Restrict extraction to explicit call forms; a bare string is not a
	// contract. The lexer has removed comments while preserving positions.
	if strings.Contains(f.body, "gql") && strings.ContainsRune(f.body, 96) {
		_, ts := lex(f.name, f.body)
		for n, t := range ts {
			if ts.at(n-1) != "gql" || len(t.text) < 2 || t.text[0] != 96 || t.text[len(t.text)-1] != 96 {
				continue
			}
			if strings.Contains(t.text, "${") {
				c.unresolved = append(c.unresolved, Step{File: f.name, Line: t.line, End: t.line})
				continue
			}
			c.graphQL(file{f.name, t.text[1 : len(t.text)-1]}, t.line-1)
		}
	}
	if strings.Contains(f.body, "ublish") || strings.Contains(f.body, "ubscribe") || strings.Contains(f.body, ".send") || strings.Contains(f.body, ".Send") {
		for _, p := range dynamicCall.FindAllStringIndex(f.body, 2049) {
			if x.quoted(f, p[0]) {
				continue
			}
			s := f.body[p[0]:]
			// Bound work on malformed or runtime-composed calls.
			if m := messageCall.FindStringIndex(s[:min(len(s), 1024)]); m == nil || m[0] != 0 {
				if len(c.unresolved) >= 256 {
					c.incomplete = true
					break
				}
				c.unresolved = append(c.unresolved, location(f, p[0], p[1], "", "unknown", ""))
			}
		}
	}
	if strings.Contains(f.body, "fetch") {
		_, ts := lex(f.name, f.body)
		bindings := fetchBindings(ts)
		for i, t := range ts {
			if t.text != "fetch" || ts.at(i+1) != "(" {
				continue
			}
			if c.incomplete || len(c.unresolved) >= 256 {
				c.incomplete = true
				break
			}
			st := Step{File: f.name, Line: t.line, End: t.line, Function: "fetch", Kind: "external_call", Detail: "固定请求"}
			if close := ts[i+1].mate; close > i {
				st.End = ts[close].line
			}
			ep, ok := fetchContract(ts, i+1)
			if !globalFetch(ts, i, bindings) {
				// A method on an arbitrary object need not implement Fetch.
				ok = false
			}
			if !ok {
				c.unresolved = append(c.unresolved, st)
				continue
			}
			c.put(ep, st, "")
		}
	}
	if strings.Contains(f.body, "NewRequest") || strings.Contains(f.body, "requests.request") {
		for _, p := range requestCall.FindAllStringSubmatchIndex(f.body, 2049) {
			if x.quoted(f, p[0]) {
				continue
			}
			method := between(f.body, p, 1)
			c.put(httpKey(method, between(f.body, p, 2), true), location(f, p[0], p[1], method, "external_call", "固定请求"), "")
		}
	}
	if strings.Contains(f.body, "getenv") || strings.Contains(f.body, "Getenv") || strings.Contains(f.body, "LookupEnv") || strings.Contains(f.body, "getProperty") || strings.Contains(f.body, "config.get") {
		for _, p := range envCall.FindAllStringSubmatchIndex(f.body, 2049) {
			if x.quoted(f, p[0]) {
				continue
			}
			key := between(f.body, p, 1)
			c.put(endpoint{resource.Lookup{Protocol: "config", Method: key}, true}, location(f, p[0], p[1], key, "config", "显式配置读取"), "")
		}
	}
	if strings.Contains(f.body, ".Publish") || strings.Contains(f.body, ".Send") || strings.Contains(f.body, ".Subscribe") || strings.Contains(f.body, ".publish") || strings.Contains(f.body, ".send") || strings.Contains(f.body, ".subscribe") {
		for _, p := range messageCall.FindAllStringSubmatchIndex(f.body, 2049) {
			verb := between(f.body, p, 1)
			if x.quoted(f, p[0]) {
				continue
			}
			topic := between(f.body, p, 2)
			ep := endpoint{resource.Lookup{Protocol: "message", Topic: topic}, !strings.EqualFold(verb, "subscribe")}
			st := location(f, p[0], p[1], verb, "binding", "固定消息主题")
			if !slices.ContainsFunc(c.byKey[ep], func(s contractSite) bool { return overlaps(st, s.at) }) {
				c.put(ep, st, "")
			}
		}
	}
}

func (c *contractIndex) config(f file) {
	type level struct {
		indent int
		name   string
		line   int
	}
	var stack []level
	scalarIndent := -1
	yaml := path.Ext(f.name) != ".properties"
	for n, line := range strings.Split(f.body, "\n") {
		raw := strings.TrimLeft(line, " ")
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		indent := len(line) - len(raw)
		if yaml {
			if scalarIndent >= 0 && indent > scalarIndent {
				continue
			}
			scalarIndent = -1
			if blockScalar.MatchString(raw) {
				scalarIndent = indent
				continue
			}
		}
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		match := propertyLine.FindStringSubmatch(raw)
		if match == nil {
			continue
		}
		key, value := match[1], strings.TrimSpace(match[2])
		if len(stack) > 0 {
			key = stack[len(stack)-1].name + "." + key
		}
		if len(key) > 96 {
			continue
		}
		if yaml && value == "" {
			stack = append(stack, level{indent, key, n + 1})
			continue
		}
		if value == "" || strings.Contains(value, "${") || strings.HasPrefix(value, "*") {
			continue
		}
		first := n + 1
		if len(stack) > 0 {
			first = stack[0].line
		}
		c.put(endpoint{resource.Lookup{Protocol: "config", Method: key}, false}, Step{File: f.name, Function: key, Line: first, End: n + 1, Kind: "declaration"}, "")
	}
}

package analysis

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

func pattern(s string) *regexp.Regexp { return regexp.MustCompile("(?s)" + s) }
func capture(f file, expr string) string {
	m := pattern(expr).FindStringSubmatch(f.body)
	if len(m) > 1 {
		return m[1]
	}
	return ""
}

func (x *index) source(file, fn, entry string) Source {
	key := strings.Join([]string{x.repo.ID, file, fn, entry}, "\x00")
	x.occurrences[key]++
	digest := sha256.Sum256([]byte(fmt.Sprintf("%s/%d", key, x.occurrences[key])))
	return Source{ID: fmt.Sprintf("S-%x", digest[:10]), Repo: x.repo.ID, Commit: x.repo.Commit, Time: x.repo.Time, URL: x.repo.URL, Entry: entry}
}
func (s *Source) add(st Step) string {
	st.ID = fmt.Sprintf("step%d", len(s.Steps)+1)
	if len(s.Steps) > 0 && st.Parent == "" {
		st.Parent = "step1"
	}
	s.Steps = append(s.Steps, st)
	return st.ID
}
func (fn *function) title() string {
	if fn.owner != "" {
		return fn.owner + "." + fn.name
	}
	return fn.name
}

var safeKey = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9.:-]{0,95}$`)

func literal(s string) string {
	if len(s) < 3 || (s[0] != '"' && s[0] != '\'' && s[0] != 96) || s[len(s)-1] != s[0] {
		return ""
	}
	return s[1 : len(s)-1]
}
func config(key, def string) string {
	if !safeKey.MatchString(key) {
		return ""
	}
	msg := "读取配置 " + key
	if _, err := strconv.ParseFloat(def, 64); err == nil && len(def) < 20 || def == "true" || def == "false" {
		msg += "，声明默认值 " + def
	}
	return msg + "，有效值待核"
}
func (t tokens) configuration(i int) string {
	switch t.at(i) {
	case "ConfigProperty", "Value":
		if t.at(i-1) != "@" || t.at(i+1) != "(" {
			break
		}
		key, def := "", ""
		for j := i + 2; j < t[i+1].mate && j < i+20; j++ {
			if t.at(j) == "name" {
				key = literal(t.at(j + 2))
			}
			if t.at(j) == "defaultValue" {
				def = literal(t.at(j + 2))
			}
			if s := literal(t.at(j)); strings.HasPrefix(s, "${") {
				key, def, _ = strings.Cut(strings.TrimSuffix(s[2:], "}"), ":")
			}
		}
		return config(key, def)
	case "getenv", "Getenv", "LookupEnv", "getProperty":
		if t.at(i+1) == "(" {
			return config(literal(t.at(i+2)), strings.Trim(t.at(i+4), "\"'"))
		}
	case "env", "environ", "ENV":
		if t.at(i+1) == "." {
			if t.at(i+2) == "get" {
				return config(literal(t.at(i+4)), strings.Trim(t.at(i+6), "\"'"))
			}
			return config(t.at(i+2), "")
		}
		if t.at(i+1) == "[" {
			return config(literal(t.at(i+2)), "")
		}
	}
	return ""
}

func (x *index) trace(f file, t tokens, fn *function) {
	s := x.source(f.name, fn.name, "函数 "+fn.title())
	add := func(line, end int, kind, detail, parent string) string {
		return s.add(Step{File: f.name, Function: fn.title(), Line: line, End: end, Kind: kind, Detail: strings.TrimSpace(detail), Parent: parent, Note: "固定提交中的静态语句，分支是否可达取决于运行条件"})
	}
	add(fn.first, t[fn.open-1].line, "entry", "声明 "+fn.title(), "")
	type scope struct {
		end    int
		parent string
	}
	var stack []scope
	lastResult := map[int]string{}
	for i := fn.open; i < fn.end; i++ {
		if len(s.Steps) >= 1024 {
			fn.clipped = true
			break
		}
		for len(stack) > 0 && stack[len(stack)-1].end <= i {
			stack = stack[:len(stack)-1]
		}
		parent := ""
		if len(stack) > 0 {
			parent = stack[len(stack)-1].parent
		}
		line := t[i].line
		k := t.at(i)
		if desc := t.configuration(i); desc != "" {
			add(line, line, "config", desc, parent)
		}
		if label := controls[k]; label != "" {
			end := t.expressionEnd(i+1, fn.end)
			detail := label + " " + t.expr(i+1, end)
			id := add(line, t[max(i, end-1)].line, k, detail, parent)
			if end < fn.end && t.at(end) == "{" && t[end].mate > end {
				stack = append(stack, scope{t[end].mate, id})
			} else if k == "if" || k == "unless" || k == "elif" || k == "else" || k == "while" || k == "for" || k == "except" || k == "rescue" {
				if strings.HasSuffix(f.name, ".rb") {
					if j := t.rubyEnd(end, fn.end, true); j >= end {
						stack = append(stack, scope{j, id})
					}
				} else if t.at(end) == ":" {
					base := indent(f.body, t[i].pos)
					j := end
					for j < fn.end && (t[j].line == t[j-1].line || indent(f.body, t[j].pos) > base) {
						j++
					}
					stack = append(stack, scope{j, id})
				} else if end < fn.end {
					stack = append(stack, scope{t.expressionEnd(end, fn.end), id})
				}
			}
			continue
		}
		if (k == "=" || k == ":=") && ident(t.at(i-1)) {
			dest := t.at(i - 1)
			if t.at(i-2) == "." && ident(t.at(i-3)) {
				dest = t.at(i-3) + "." + dest
			}
			end := t.expressionEnd(i+1, fn.end)
			expr := t.expr(i+1, end)
			if expr != "" {
				add(line, t[max(i, end-1)].line, "assign", "赋值 "+dest+" ← "+expr, parent)
			}
		}
		if !ident(k) || len(k) > 128 || t.at(i+1) != "(" || t[i+1].mate <= i || t[i+1].mate >= fn.end {
			continue
		}
		recv := ""
		if t.at(i-1) == "." || t.at(i-1) == "::" || t.at(i-1) == "->" || t.at(i-1) == "?." {
			if ident(t.at(i - 2)) {
				recv = t.at(i - 2)
			}
		}
		end := t[i+1].mate
		args := t.expr(i+1, end+1)
		label := k
		if recv != "" {
			label = recv + "." + label
		}
		step := add(line, t[end].line, "call", "调用 "+label+args, parent)
		resume := ""
		expression := 0
		for j := i - 1; j >= fn.open && t[j].line == line && j >= i-20; j-- {
			if t.at(j) == ";" || t.at(j) == "{" {
				break
			}
			expression = j
			if (t.at(j) == "=" || t.at(j) == ":=") && ident(t.at(j-1)) {
				resume = "结果表达式赋给 " + t.at(j-1)
				break
			}
			if t.at(j) == "return" {
				resume = "结果用于返回表达式"
				break
			}
			if t.at(j) == "if" || t.at(j) == "while" {
				resume = "结果用于条件判断"
				break
			}
		}
		continuation := ""
		if resume != "" {
			continuation = lastResult[expression]
			if continuation == "" {
				continuation = add(line, t[end].line, "resume", resume, step)
				lastResult[expression] = continuation
			}
		}
		fn.calls = append(fn.calls, callSite{k, recv, step, continuation})
	}
	if !fn.clipped {
		add(fn.last, fn.last, "exit", "方法体边界，正常及异常出口见上文", "")
	}
	fn.src = s
	x.signals(fn, t)
}

func (x *index) parseFile(f file, t tokens) {
	if strings.HasSuffix(f.name, ".java") {
		x.variables[f.name] = map[string]string{}
		for i := range t {
			if t.at(i) == "class" && t.at(i+2) == "implements" {
				x.satisfies[t.at(i+1)] = append(x.satisfies[t.at(i+1)], t.at(i+3))
			}
			if ident(t.at(i)) && ident(t.at(i+1)) && controls[t.at(i)] == "" {
				switch t.at(i + 2) {
				case ";", ",", ")", "=":
					x.variables[f.name][t.at(i+1)] = t.at(i)
				}
			}
		}
	}
	funcs := t.functions(f)
	for _, fn := range funcs {
		if x.steps >= 350000 {
			x.truncated = true
			return
		}
		x.trace(f, t, fn)
		x.steps += len(fn.src.Steps)
		x.funcs = append(x.funcs, fn)
	}
	// Annotations and module-level reads may precede the function body.
	for i := range t {
		desc := t.configuration(i)
		if desc == "" {
			continue
		}
		if x.steps >= 350000 {
			x.truncated = true
			return
		}
		st := location(f, t[i].pos, t[i].pos+len(t[i].text), t.at(i), "config", desc)
		s := x.source(f.name, st.Function, desc)
		s.add(st)
		if t.at(i+1) == "(" && t[i+1].mate > 0 {
			j := t[i+1].mate + 1
			if ident(t.at(j)) && ident(t.at(j+1)) {
				x.configVars[s.ID] = t.at(j + 1)
			}
		}
		key, _, _ := strings.Cut(strings.TrimPrefix(desc, "读取配置 "), "，")
		x.readKeys[key] = append(x.readKeys[key], s.ID)
		x.configs = append(x.configs, s)
		x.steps++
	}
}

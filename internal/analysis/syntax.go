package analysis

import (
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Keep byte offsets into the original file. Delimiter pairs never cross
// comments or quoted literals. Offsets remain valid after masking comments.
type token struct {
	text            string
	pos, line, mate int
}
type tokens []token

func (t tokens) at(i int) string {
	if i < 0 || i >= len(t) {
		return ""
	}
	return t[i].text
}
func ident(s string) bool {
	if s == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s)
	return r == '_' || r == '$' || unicode.IsLetter(r)
}
func word(r rune) bool { return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r) }
func lex(name, body string) (file, tokens) {
	ext := path.Ext(name)
	hash := ext == ".py" || ext == ".rb" || ext == ".thrift" || ext == ".graphql" || ext == ".gql"
	mask := []byte(body)
	line := 1
	var t tokens
	var stack []int
	for i := 0; i < len(body); {
		c := body[i]
		if c <= ' ' {
			if c == '\n' {
				line++
			}
			i++
			continue
		}
		start := i
		s := body[i:]
		multiline := !hash && strings.HasPrefix(s, "/*")
		if multiline || (hash && c == '#') || (ext != ".py" && ext != ".rb" && strings.HasPrefix(s, "//")) {
			n := strings.IndexByte(s, '\n')
			if multiline {
				n = strings.Index(s[2:], "*/")
				if n >= 0 {
					n += 4
				}
			}
			if n < 0 {
				n = len(s)
			}
			for ; i < start+n; i++ {
				if body[i] == '\n' {
					line++
				} else {
					mask[i] = ' '
				}
			}
			continue
		}
		tok := token{pos: start, line: line, mate: -1}
		r, w := utf8.DecodeRuneInString(s)
		switch {
		case c == '"' || c == '\'' || c == 96:
			q := s[:1]
			if len(s) >= 3 && s[1] == c && s[2] == c {
				q = s[:3]
			}
			i += len(q)
			for i < len(body) {
				if strings.HasPrefix(body[i:], q) {
					i += len(q)
					break
				}
				if body[i] == '\\' && i+1 < len(body) && c != 96 {
					i++
				}
				if body[i] == '\n' {
					line++
				}
				i++
			}
		case word(r):
			for i < len(body) {
				r, w = utf8.DecodeRuneInString(body[i:])
				if !word(r) {
					break
				}
				i += w
			}
		default:
			i += w
			if len(s) >= 2 {
				switch s[:2] {
				case "==", "!=", "<=", ">=", "=>", "->", "::", ":=", "&&", "||", "?.", "++", "--", "+=", "-=":
					i++
					if i < len(body) && body[i] == '=' && s[1] == '=' && (c == '!' || c == '=') {
						i++
					}
				}
			}
		}
		tok.text = body[start:i]
		switch tok.text {
		case "(", "[", "{":
			stack = append(stack, len(t))
		case ")", "]", "}":
			if len(stack) > 0 {
				j := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if strings.Index("({[", t[j].text) == strings.Index(")}]", tok.text) {
					tok.mate = j
					t[j].mate = len(t)
				}
			}
		}
		t = append(t, tok)
	}
	return file{name, string(mask)}, t
}

type function struct {
	name, owner, filename  string
	first, last, open, end int // inclusive line range and token bounds [open,end)
	src                    Source
	calls                  []callSite
	clipped                bool
}
type callSite struct{ name, receiver, step, resume string }

var controls = map[string]string{
	"if": "条件", "unless": "反向条件", "else": "其余分支", "elif": "其他条件", "elsif": "其他条件", "switch": "选择", "case": "分支", "when": "分支", "default": "默认分支", "match": "匹配",
	"for": "循环", "while": "循环", "until": "循环终止条件", "do": "循环或代码块", "break": "跳出", "continue": "继续下一轮", "next": "下一轮",
	"try": "异常保护", "catch": "捕获", "except": "捕获", "rescue": "捕获", "finally": "清理", "ensure": "清理", "defer": "延后执行",
	"throw": "抛出", "raise": "抛出", "panic": "异常终止", "return": "返回", "yield": "产出",
}

func indent(body string, pos int) int {
	i := strings.LastIndexByte(body[:pos], '\n') + 1
	n := 0
	for i+n < pos && (body[i+n] == ' ' || body[i+n] == '\t') {
		n++
	}
	return n
}

func (t tokens) functions(f file) []*function {
	ext := path.Ext(f.name)
	var funcs []*function
	owner := ""
	for i := 0; i < len(t); i++ {
		s := t.at(i)
		if s == "class" || s == "interface" || s == "struct" {
			if ident(t.at(i + 1)) {
				owner = t.at(i + 1)
			}
		}
		start, open, end := i, -1, -1
		name := s
		switch ext {
		case ".py", ".rb":
			if s != "def" {
				continue
			}
			j := i + 1
			if t.at(j+1) == "." {
				j += 2
			}
			name = t.at(j)
			j++
			if t.at(j) == "(" {
				if t[j].mate < 0 {
					continue
				}
				j = t[j].mate + 1
			}
			if ext == ".py" {
				for j < len(t) && t.at(j) != ":" && t[j].line <= t[j-1].line {
					j++
				}
				if j >= len(t) || t.at(j) != ":" {
					continue
				}
				open = j + 1
				base := indent(f.body, t[i].pos)
				end = open
				for end < len(t) && (t[end].line == t[end-1].line || indent(f.body, t[end].pos) > base) {
					end++
				}
			} else {
				for j < len(t) && t[j].line == t[j-1].line && t.at(j) != ";" {
					j++
				}
				open = j
				end = t.rubyEnd(j, len(t), false)
			}
		default:
			if s != "(" || t[i].mate < 0 {
				continue
			}
			j := t[i].mate + 1
			name = t.at(i - 1)
			start = i - 1
			if name == "function" && (t.at(i-2) == "=" || t.at(i-2) == ":" || t.at(i-2) == "async" && (t.at(i-3) == "=" || t.at(i-3) == ":")) {
				start = i - 3
				if t.at(i-2) == "async" {
					start--
				}
				name = t.at(start)
			} else if t.at(j) == "=>" && t.at(i-1) == "async" && t.at(i-2) == "=" {
				start = i - 3
				name = t.at(start)
				j++
			} else if t.at(j) == "=>" && t.at(i-1) == "=" {
				start = i - 2
				name = t.at(start)
				j++
			}
			if !ident(name) || controls[name] != "" || name == "func" || name == "function" || t.at(start-1) == "." || t.at(start-1) == "new" {
				continue
			}
			if ext == ".go" {
				if t.at(i-2) != "func" && !(t.at(i-2) == ")" && t[i-2].mate > 0 && t.at(t[i-2].mate-1) == "func") {
					continue
				}
				if t.at(i-2) == ")" {
					owner = t.at(i - 3)
				} else {
					owner = ""
				}
			}
			if ext == ".go" || t.at(j) == "throws" || t.at(j) == ":" || t.at(j) == "const" || t.at(j) == "->" || t.at(j) == "noexcept" {
				for k := 0; k < 32 && j < len(t) && t.at(j) != "{" && t.at(j) != ";" && t.at(j) != "}"; k++ {
					j++
				}
			}
			if t.at(j) != "{" || t[j].mate < 0 {
				continue
			}
			open, end = j+1, t[j].mate
		}
		if open < 0 || end < open || !ident(name) || len(name) > 128 {
			continue
		}
		last := max(open-1, end-1)
		if end < len(t) && ext != ".py" {
			last = end
		}
		funcs = append(funcs, &function{name: name, owner: owner, filename: f.name, first: t[start].line, last: t[last].line, open: open, end: end})
		i = end - 1
	}
	return funcs
}

var conditionOp = regexp.MustCompile(`^(?:[<>]=?|[!=]==?|&&|\|\||and|or|is|in)$`)

// Render only a bounded symbolic expression. Omit string values and bodies.
func (t tokens) expr(start, end int) string {
	parts := make([]string, 0, 12)
	for i := start; i < end; i++ {
		s := t.at(i)
		if s == ";" || s == "{" || s == "}" || s == ":" || (i > start && t[i].line != t[i-1].line && t.at(i-1) != "&&" && t.at(i-1) != "||") {
			break
		}
		if len(parts) == 28 || len(s) > 96 {
			parts = append(parts, "…")
			break
		}
		if s[0] == '"' || s[0] == '\'' || s[0] == 96 {
			s = "〈字面量〉"
		}
		if i > start && (conditionOp.MatchString(s) || conditionOp.MatchString(t.at(i-1)) || (ident(s) && ident(t.at(i-1)))) {
			parts = append(parts, " ")
		}
		parts = append(parts, s)
	}
	return strings.TrimSpace(strings.Join(parts, ""))
}
func (t tokens) expressionEnd(start, end int) int {
	if t.at(start) == "(" && t[start].mate > start && t[start].mate < end {
		return t[start].mate + 1
	}
	for j := start; j < end; j++ {
		if t.at(j) == ";" || t.at(j) == "{" || t.at(j) == "}" || t.at(j) == ":" || (j > start && t[j].line != t[j-1].line && t.at(j-1) != "&&" && t.at(j-1) != "||") {
			return j
		}
	}
	return end
}

func (t tokens) rubyEnd(start, limit int, branch bool) int {
	depth := 1
	for j := start; j < limit; j++ {
		switch t.at(j) {
		case "def", "do", "begin", "case", "class", "module":
			depth++
		case "if", "unless", "while", "until", "for":
			if j == 0 || t[j].line != t[j-1].line || t.at(j-1) == ";" {
				depth++
			}
		case "else", "elsif", "rescue", "ensure":
			if branch && depth == 1 {
				return j
			}
		case "end":
			depth--
		}
		if depth == 0 {
			return j
		}
	}
	return -1
}

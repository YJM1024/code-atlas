package analysis

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
)

// A receipt can support one simple conditional exit at a time. Keep typed
// literals comparable without letting their contents act as source code.
const (
	reviewScalar   = `(?:` + numeral + `|(?i:true|false)\b|"[0-9a-f]{64}")`
	reviewOperator = `(<=|>=|==|!=|<|>)`
	reviewName     = `[A-Za-z_$][A-Za-z_$0-9]*(?:\.[A-Za-z_$][A-Za-z_$0-9]*)*`
)

var (
	reviewComparison   = regexp.MustCompile(`(` + reviewName + `)\s*` + reviewOperator + `\s*(` + reviewScalar + `)|(` + reviewScalar + `)\s*` + reviewOperator + `\s*(` + reviewName + `)`)
	reviewBoolean      = regexp.MustCompile(`\bif\s*\(?\s*(!|not\s+)?(` + reviewName + `)\s*\)?\s*([{:]|return\b)`)
	reviewBooleanWords = regexp.MustCompile(`(` + reviewName + `)\s*为\s*(真|假|(?i:true|false))`)
	guardedReturn      = regexp.MustCompile(`(?i)(不会|不再|不|never\s+|not\s+)?(?:返回(?:值为|值是|值|了)?|\breturn)\s*(` + reviewScalar + `)`)
	simpleGuard        = regexp.MustCompile(`\bif$`)
	// A local definition must be the only statement before returning
	// that very name. Do not follow mutations, calls, or lexical scopes.
	immediateReturn     = regexp.MustCompile(`^\s*\)?\s*(?:\{|:)?\s*(?:([A-Za-z_]\w*)\s*:=\s*(` + reviewScalar + `)\s*[;\n]\s*)?return\s+(` + reviewScalar + `|[A-Za-z_]\w*)[\t ]*(?:$|[};\n\r])`)
	reviewLiteralReturn = regexp.MustCompile(`\breturn\s+(` + reviewScalar + `)[\t ]*(?:$|[};\n\r])`)
)

// Only use the temporary, authorized view. Source and claim use the same
// encoding. No tokens, literal data or fingerprints enter Check or Unknowns.
func verificationLiterals(file, body string) string {
	f, ts := lex(file, body)
	var b strings.Builder
	last := 0
	for _, t := range ts {
		if !strings.ContainsRune("\"'\x60", rune(t.text[0])) {
			continue
		}
		b.WriteString(f.body[last:t.pos])
		fmt.Fprintf(&b, `"%x"`, sha256.Sum256([]byte(t.text)))
		last = t.pos + len(t.text)
	}
	b.WriteString(f.body[last:])
	return b.String()
}

func reviewCondition(s string, span []int) comparison {
	value := func(i int) string { return s[span[i]:span[i+1]] }
	if span[2] >= 0 {
		return comparison{value(2), value(4), strings.ToLower(value(6))}
	}
	sign := value(10)
	switch sign[0] {
	case '<':
		sign = ">" + sign[1:]
	case '>':
		sign = "<" + sign[1:]
	}
	return comparison{value(12), sign, strings.ToLower(value(8))}
}

func normalizeBooleanGuard(s string) string {
	return reviewBoolean.ReplaceAllStringFunc(s, func(v string) string {
		m := reviewBoolean.FindStringSubmatch(v)
		value := "true"
		if m[1] != "" {
			value = "false"
		}
		return "if " + m[2] + " == " + value + " " + m[3]
	})
}

func branchExit(s string, span []int) string {
	// Match only the suffix, even when a receipt has many repeated guards.
	prefix := strings.TrimRight(s[:span[0]], " \t\r\n")
	prefix = strings.TrimRight(strings.TrimSuffix(prefix, "("), " \t\r\n")
	if !simpleGuard.MatchString(prefix[max(0, len(prefix)-3):]) {
		return ""
	}
	m := immediateReturn.FindStringSubmatch(s[span[1]:])
	if m == nil {
		return ""
	}
	if m[1] == "" {
		return strings.ToLower(m[3])
	}
	if m[1] == m[3] {
		return strings.ToLower(m[2])
	}
	return ""
}

// Compare a call's entire argument list at a single site. Ignore whitespace
// between tokens, but preserve token boundaries, order, arity and nesting.
func verificationCalls(s string) map[string]map[string]bool {
	found := make(map[string]map[string]bool)
	spans := memberCall.FindAllStringSubmatchIndex(s, -1)
	if len(spans) == 0 {
		return found
	}
	_, ts := lex("", s)
	i := 0
	for _, span := range spans {
		name := s[span[2]:span[3]]
		for i < len(ts) && ts[i].pos < span[1]-1 {
			i++
		}
		if i == len(ts) || ts[i].pos != span[1]-1 || ts[i].mate < 0 {
			continue
		}
		var args strings.Builder
		for _, tok := range ts[i+1 : ts[i].mate] {
			args.WriteString(tok.text)
			args.WriteByte(0)
		}
		if found[name] == nil {
			found[name] = make(map[string]bool)
		}
		found[name][args.String()] = true
	}
	return found
}

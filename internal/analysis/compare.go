package analysis

import (
	"math/big"
	"regexp"
	"strings"
)

// Restrict substitutions to complete, flat comparisons. These are mathematical
// projections at the expression site, not evaluations of a target language.
var decimal = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?$`)
var pair = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*|-?[0-9]+(?:\.[0-9]+)?) (<=|>=|==|!=|<|>) ([A-Za-z_][A-Za-z0-9_]*|-?[0-9]+(?:\.[0-9]+)?)$`)

func compareAt(st Step, inputs map[string]string) string {
	if len(inputs) == 0 {
		return ""
	}
	expr := ""
	switch st.Kind {
	case "if", "while":
		expr = strings.TrimPrefix(st.Detail, controls[st.Kind]+" ")
	case "assign":
		_, expr, _ = strings.Cut(st.Detail, " ← ")
	default:
		return ""
	}
	if strings.HasPrefix(expr, "(") && strings.HasSuffix(expr, ")") {
		expr = expr[1 : len(expr)-1]
	}
	used := false
	result := true
	for _, clause := range strings.Split(strings.ReplaceAll(expr, " and ", " && "), " && ") {
		m := pair.FindStringSubmatch(clause)
		if m == nil {
			return ""
		}
		var values [2]*big.Rat
		for i, term := range []string{m[1], m[3]} {
			if ident(term) {
				term = inputs[term]
				used = true
			}
			if len(term) > 32 || !decimal.MatchString(term) {
				return ""
			}
			values[i], _ = new(big.Rat).SetString(term)
		}
		cmp := values[0].Cmp(values[1])
		matches := map[string]bool{"<": cmp < 0, "<=": cmp <= 0, ">": cmp > 0, ">=": cmp >= 0, "==": cmp == 0, "!=": cmp != 0}
		result = result && matches[m[2]]
	}
	if !used {
		return ""
	}
	v := "假"
	if result {
		v = "真"
	}
	return "假设比较点的同名变量等于给定输入，按十进制数学比较为" + v + "，实际类型、精度和路径待核"
}

package analysis

import (
	"regexp"
	"strings"
)

// These are rejection checks, not an entailment proof. Only use the primary
// trace of the selected evidence, never the model's summary or neighboring
// candidate services. Exclude offsets, hashes, paths and generated labels.
var placeholder = regexp.MustCompile(`(?i)^(?:一句带条件的结论|带条件的简短结论|填入结论|待补充|待填|样例|示例结论|示例判断|实际判断|真实内容|短结论|带前提的简短结论|带条件的结论|具体判断|具体结论|依据和判断|判断|结论|示例|示例答案|待填写|省略|tbd|todo|placeholder|example|summary|fact|answer|xxx|n/a|null|\.\.\.|…|<[^<>]+>|\{[^{}]+\})[。.!！]?$|(?:请在此|此处填写|填入内容|\{\{|\$\{|<placeholder>|\[待填)`)

const numeral = `-?[0-9]+(?:\.[0-9]+)?`
const identWord = `[A-Za-z_$][A-Za-z_$0-9.]*`

var lexical = regexp.MustCompile(identWord + "|" + numeral)
var numericComparison = regexp.MustCompile(`(?:([A-Za-z_$][A-Za-z_$0-9.]*)\s*)?(<=|>=|==|!=|<|>)\s*(` + numeral + `)`)
var reverseComparison = regexp.MustCompile(`(` + numeral + `)\s*(<=|>=|==|!=|<|>)\s*(` + identWord + `)`)
var arithmetic = regexp.MustCompile(`(` + identWord + `)\s*([+*/%-])\s*(` + numeral + `)`)
var symbolicComparison = regexp.MustCompile(`(` + identWord + `)\s*(<=|>=|==|!=|<|>)\s*(` + identWord + `)`)
var literalReturn = regexp.MustCompile(`(?i)(?:返回(?:值为|值是|值|了)?|\breturn)\s*(-?[0-9]+(?:\.[0-9]+)?|true|false)(?:$|[^a-zA-Z0-9_+.*/%-])`)
var offsetReference = regexp.MustCompile(`(?:\bL|第)\s*([0-9]+)\s*(?:行|\b)`)
var wordsToSigns = strings.NewReplacer(
	"为非负数", ">=0", "为负数", "<0", "≤", "<=", "≥", ">=", "≠", "!=", "＜", "<", "＞", ">", "−", "-",
	"小于或等于", "<=", "大于或等于", ">=", "不大于", "<=", "不超过", "<=", "不高于", "<=", "最多", "<=",
	"不小于", ">=", "不低于", ">=", "至少", ">=", "大于等于", ">=", "小于等于", "<=",
	"不等于", "!=", "等于", "==", "小于", "<", "低于", "<", "少于", "<", "大于", ">", "高于", ">", "超过", ">",
)

type comparison struct{ symbol, sign, number string }

func comparisons(text string) []comparison {
	var result []comparison
	for _, m := range numericComparison.FindAllStringSubmatch(text, -1) {
		result = append(result, comparison{m[1], m[2], m[3]})
	}
	for _, m := range reverseComparison.FindAllStringSubmatch(text, -1) {
		inverse := map[string]string{">": "<", "<": ">", "<=": ">=", ">=": "<=", "==": "==", "!=": "!="}
		result = append(result, comparison{m[3], inverse[m[2]], m[1]})
	}
	for _, m := range symbolicComparison.FindAllStringSubmatch(text, -1) {
		result = append(result, comparison{m[1], m[2], m[3]})
	}
	for _, m := range arithmetic.FindAllStringSubmatch(text, -1) {
		result = append(result, comparison{m[1], m[2], m[3]})
	}
	return result
}

func (t tools) supported(text string, refs []string) bool {
	text = strings.TrimSpace(text)
	if text == "" || placeholder.MatchString(text) {
		return false
	}
	text = wordsToSigns.Replace(text)
	var numbers []string
	for _, v := range lexical.FindAllString(text, -1) {
		if !ident(v) {
			numbers = append(numbers, v)
		}
	}
	claims := comparisons(text)
	returns := literalReturn.FindAllStringSubmatch(text, -1)
	if offsetReference.MatchString(text) {
		return false
	}
	if len(numbers) == 0 && len(claims) == 0 && len(returns) == 0 {
		return true
	}
	allowed := map[string]bool{}
	returnValues := map[string]bool{}
	predicates := map[comparison]bool{}
	for _, id := range refs {
		src, ok := t.primary[id]
		if !ok {
			return false
		}
		for _, step := range src.Steps {
			switch step.Kind {
			case "entry", "exit", "symbol", "resume", "binding", "contract", "external_call":
				continue
			}
			if step.Kind == "return" {
				for _, m := range literalReturn.FindAllStringSubmatch(step.Detail, -1) {
					returnValues[strings.ToLower(m[1])] = true
				}
			}
			for _, n := range lexical.FindAllString(step.Detail, -1) {
				if !ident(n) {
					allowed[n] = true
				}
			}
			for _, cmp := range comparisons(step.Detail) {
				predicates[cmp] = true
				cmp.symbol = ""
				predicates[cmp] = true
			}
		}
	}
	for _, v := range numbers {
		if !allowed[v] {
			return false
		}
	}
	for _, m := range returns {
		if !returnValues[strings.ToLower(m[1])] {
			return false
		}
	}
	for _, cmp := range claims {
		if !predicates[cmp] {
			return false
		}
	}
	return true
}

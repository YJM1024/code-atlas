package analysis

import "strings"

// Retain lexical control scopes in the bounded model view. A call or named
// argument within a return or throw is not a second independent statement.
// These scopes do not prove runtime reachability or an actual deployment.
func observationText(src Source, fallback string) string {
	if len(src.Steps) < 2 || src.Steps[0].Kind != "entry" {
		return strings.TrimSuffix(fallback, "。关联仅表示静态线索。")
	}
	parents := map[string]Step{}
	var text []string
	prevEnd := 0
	seenExit := false
	for _, st := range src.Steps {
		parents[st.ID] = st
		switch st.Kind {
		case "entry", "exit", "symbol", "resume":
			continue
		case "call", "assign":
			if st.Line <= prevEnd {
				continue
			}
		}
		if len(text) >= 12 {
			text = append(text, "更多步骤可查 trace")
			break
		}
		parent := parents[st.Parent]
		line := st.Detail
		priorExit := seenExit
		switch st.Kind {
		case "if", "unless", "elif":
			continue
		case "raise", "throw", "return":
			prevEnd = st.End
			seenExit = true
			if st.Kind != "return" {
				line += "（异常离开此分支）"
			}
		}
		// Include enclosing conditions for nested blocks, outermost first.
		scoped := false
		for depth := 0; parent.ID != "" && depth < 16; depth++ {
			switch parent.Kind {
			case "if", "unless", "elif":
				line = parent.Detail + " 时 → " + line
				scoped = true
			case "else":
				line = "否则 → " + line
				scoped = true
			}
			parent = parents[parent.Parent]
		}
		if !scoped && priorExit && len(text) > 0 && (st.Kind == "return" || st.Kind == "throw" || st.Kind == "raise") {
			line = "独立出口（仅在执行到此处时） → " + line
		}
		text = append(text, line)
	}
	if len(text) == 0 {
		return strings.TrimSuffix(fallback, "。关联仅表示静态线索。")
	}
	return src.Repo + " · " + src.Entry + "。" + strings.Join(text, "。")
}

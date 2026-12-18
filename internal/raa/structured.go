package raa

import (
	"crypto/sha256"
	"fmt"
	"unicode/utf8"
)

// Long graph identities often differ only in their final column or slot.
// Retain that distinction without exceeding the original projection budget.
func projectedIdentity(name string) string {
	if utf8.RuneCountInString(name) <= 96 {
		return name
	}
	id := sha256.Sum256([]byte(name))
	return fmt.Sprintf("%.73s…[%x]", name, id[:10])
}

// VisibleLine is shared by the reader and the independent receipt verifier.
func VisibleLine(line string) string {
	if protected.MatchString(line) {
		return "<redacted>"
	}
	return line
}

// Augment direct symbol queries with scope-filtered semantic edges.
// The caller meters the combined material and issues no read receipt.
func (n *Navigation) structured(in Input) []string {
	if n.Graph == nil || in.Action == "resolve_endpoint" || in.Action == "resolve_config" {
		return nil
	}
	w := n.work
	var hits []string
	for _, e := range n.Graph.Query([]string{in.Query}, 96) {
		if !w.active() || !w.allowed(e.File) || w.ids[e.File] == "" || in.File != "" && in.File != e.File {
			continue
		}
		if e.TargetFile != "" && (!w.allowed(e.TargetFile) || w.ids[e.TargetFile] == "") {
			continue
		}
		switch in.Action {
		case "find_callers", "find_implementations":
			if e.Kind != "call" && e.Kind != "receiver" {
				continue
			}
		case "find_symbol":
			if e.Kind != "declare" && e.Kind != "use" {
				continue
			}
		case "trace_return":
			if e.Kind != "return" && e.Kind != "exit" && e.Kind != "result" && e.Kind != "panic" && e.Kind != "skip" {
				continue
			}
		}
		hits = append(hits, fmt.Sprintf("static %s %s %s:%d %s → %s:%d %s", e.Status, e.Kind, e.File, e.Line, projectedIdentity(e.From), e.TargetFile, e.TargetLine, projectedIdentity(e.To)))
		if len(hits) >= 8 {
			break
		}
	}
	return hits
}

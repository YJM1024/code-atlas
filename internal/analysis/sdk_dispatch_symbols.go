package analysis

import (
	"context"
	"regexp"
	"strings"

	"codeatlas/internal/resource"
)

// Generated clients and schema registrations can be outside any indexed
// function. Match compound identifiers across naming conventions, never a
// repository name suggested in free text. This only schedules inspection.
var compoundSymbol = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]{7,79}\b`)

func symbolKey(name string) string {
	if !strings.Contains(name, "_") && strings.ToLower(name[1:]) == name[1:] {
		return ""
	}
	key := strings.ToLower(strings.ReplaceAll(name, "_", ""))
	if len(key) < 8 || transportWord(key) {
		return ""
	}
	return key
}

type symbolReceipt struct {
	name, from string
}

func (r *sdkRun) receiptSymbols(source Source) map[string]symbolReceipt {
	x := r.indexes[source.Repo]
	byFile := map[string][]Step{}
	for _, read := range source.Steps {
		if read.Kind == "read" && read.ID != "" && read.ReadID != "" && r.contractAllowed(source.Repo, read.File) {
			byFile[read.File] = append(byFile[read.File], read)
		}
	}
	out := map[string]symbolReceipt{}
	for _, f := range x.files {
		reads := byFile[f.name]
		if len(reads) == 0 {
			continue
		}
		start, line := 0, 1
		for _, bounds := range compoundSymbol.FindAllStringIndex(f.body, -1) {
			pos := bounds[0]
			line += strings.Count(f.body[start:pos], "\n")
			start = pos
			if x.quoted(f, pos) {
				continue
			}
			name := f.body[pos:bounds[1]]
			key := symbolKey(name)
			if key == "" {
				continue
			}
			for _, read := range reads {
				if read.Line <= line && line <= read.End {
					if _, ok := out[key]; !ok {
						out[key] = symbolReceipt{name, source.ID + "/" + read.ID}
					}
					break
				}
			}
		}
	}
	return out
}

func (r *sdkRun) inspectIdentifiers(ctx context.Context, source Source, other *index, add func(string, string, string, []string, routePoint, int)) error {
	symbols := r.receiptSymbols(source)
	if len(symbols) == 0 {
		return nil
	}
	type hit struct {
		at     Step
		origin symbolReceipt
		count  int
	}
	hits := map[string]hit{}
	for _, f := range other.files {
		if err := resource.CheckPermission(ctx, other.repo.ID); err != nil {
			return err
		}
		if !r.contractAllowed(other.repo.ID, f.name) {
			continue
		}
		for _, bounds := range compoundSymbol.FindAllStringIndex(f.body, -1) {
			name := f.body[bounds[0]:bounds[1]]
			key := symbolKey(name)
			origin, ok := symbols[key]
			if !ok || other.quoted(f, bounds[0]) {
				continue
			}
			h := hits[key]
			if h.count == 0 {
				h.origin = origin
				h.at = location(f, bounds[0], bounds[1], name, "symbol", "共享标识符")
			}
			h.count++
			hits[key] = h
		}
	}
	best := ""
	score := 0
	target := strings.ToLower(strings.ReplaceAll(strings.Join(r.req.Hints, " ")+" "+r.req.Question, "_", ""))
	for key, h := range hits {
		n := len(key) - min(10, h.count-1)
		if strings.Contains(target, key) {
			n += 80
		} else if len(hits) == 1 && len(features(h.origin.name)) < 2 {
			// An isolated generic field has no corroborating operation
			// or user-named target. Keep the clue without spending a task.
			r.contractGap(other.repo.ID + " · 单一共享字段未能定位问题中的操作")
			continue
		}
		if n > score || n == score && key < best {
			best, score = key, n
		}
	}
	if best != "" {
		h := hits[best]
		add(other.repo.ID, h.at.Function, "符号补查", []string{h.at.Function, h.at.File}, routePoint{
			from: h.origin.from, via: "标识符 " + h.origin.name + " 与 " + h.at.Function, dest: h.at, weak: true,
		}, score)
	}
	return nil
}

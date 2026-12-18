package app

import (
	"codeatlas/internal/analysis"
	"slices"
	"strings"
	"time"
)

// Entity versions are independent from scenario and publication counters.
// Today's editor issues major revisions. Readers compare both numeric parts.
type Version struct {
	Major int `json:"major"`
	Minor int `json:"minor"`
}

func (v Version) less(other Version) bool {
	return v.Major < other.Major || v.Major == other.Major && v.Minor < other.Minor
}

type EntityRevision struct {
	Version    Version            `json:"version"`
	References map[string]Version `json:"references"`
}

func fields(f Fact) map[string]EntityRevision {
	out := map[string]EntityRevision{}
	for k, n := range f.Versions {
		r := EntityRevision{Version: Version{Major: n}, References: map[string]Version{}}
		for t, target := range f.Refs[k] {
			r.References[t] = Version{Major: target}
		}
		out[k] = r
	}
	return out
}
func monotone(current map[string]EntityRevision, prior []Fact) error {
	for key, entity := range current {
		for target, version := range entity.References {
			if dst, ok := current[target]; !ok || dst.Version != version {
				return invalid(key + " 引用版本无法定位 " + target)
			}
			for _, prev := range prior {
				old := prev.Entities[key]
				if !entity.Version.less(old.Version) && version.less(old.References[target]) {
					return invalid(key + " 对 " + target + " 的引用版本回退")
				}
			}
		}
	}
	return nil
}

func validTarget(sc *Scenario, f *Fact, selection string) bool {
	if len(selection) > 1024 {
		return false
	}
	parts := strings.Split(selection, "/")
	key := parts[0]
	if f.Versions[key] < 1 {
		return false
	}
	var claim *analysis.Result
	var sources []analysis.Source
	for i, c := range f.Conclusions {
		if key == "conclusion:"+c.ID {
			claim = &f.Conclusions[i].Result
		}
		sources = append(sources, c.Result.Sources...)
	}
	used := map[string]bool{}
	for i, part := range parts[1:] {
		kind, value, ok := strings.Cut(part, ":")
		if !ok || blank(value) || used[kind] && kind != "reply" {
			return false
		}
		used[kind] = true
		if kind != "reply" && used["reply"] {
			return false
		}
		switch kind {
		case "reply":
			if !slices.ContainsFunc(sc.Comments, func(c Comment) bool {
				return c.ID == value && c.Fact == f.ID && c.Target == strings.Join(parts[:i+1], "/")
			}) {
				return false
			}
		case "row":
			if claim == nil || !slices.ContainsFunc(claim.Rows, func(r analysis.Row) bool { return r.ID == value }) {
				return false
			}
		case "col":
			if claim == nil || !slices.ContainsFunc(claim.Columns, func(c analysis.Column) bool { return c.ID == value }) {
				return false
			}
		case "step":
			if !slices.ContainsFunc(sources, func(src analysis.Source) bool {
				return key == "source:"+src.ID && slices.ContainsFunc(src.Steps, func(step analysis.Step) bool { return step.ID == value })
			}) {
				return false
			}
		case "field":
			allowed := map[string][]string{"evidence": {"title", "detail"}, "conclusion": {"summary"}, "requirement": {"title"}, "source": {"entry", "commit"}}
			typ, _, _ := strings.Cut(key, ":")
			if !slices.Contains(allowed[typ], value) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// Structural checks establish provenance. Business meaning still needs review.
func checkSupport(r analysis.Result) []string {
	var issues []string
	for _, src := range r.Sources {
		if _, err := time.Parse(time.RFC3339, src.Time); err != nil {
			issues = append(issues, src.ID+" 缺少有效提交时间")
		}
		if strings.Contains(src.ID, "/") {
			issues = append(issues, "来源标识无效")
		}
	}
	if !slices.ContainsFunc(r.Evidence, func(e analysis.Evidence) bool { return e.ID == r.SummaryEvidence && e.ID != "" }) {
		issues = append(issues, "概述必须绑定一条可解析证据")
	}
	return issues
}

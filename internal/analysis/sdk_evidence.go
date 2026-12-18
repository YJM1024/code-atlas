package analysis

import (
	"codeatlas/internal/raa"
	"codeatlas/internal/resource"
	"codeatlas/internal/sdk"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

func signature(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

var readID = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

func readDigest(id, file string, first int, lines []string) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s %s\n", id, file)
	for i, l := range lines {
		fmt.Fprintf(h, "%d %s\n", first+i, raa.VisibleLine(l))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Verify against the authorized snapshot, independently of the injected Analyzer.
func (x *index) receipt(ctx context.Context, id string, ref sdk.Receipt) ([]string, bool) {
	if !fs.ValidPath(ref.File) || ref.File == "." || strings.ContainsRune(ref.File, '\\') || ref.Start < 1 || ref.End < ref.Start || ref.End-ref.Start >= 7400 {
		return nil, false
	}
	var lines []string
	if raw, ok := x.original[ref.File]; ok {
		all := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
		if ref.End > len(all) {
			return nil, false
		}
		lines = all[ref.Start-1 : ref.End]
	} else {
		adapter, err := resource.NewGitHubAdapter("", []resource.Repo{x.repo})
		if err != nil || x.repo.Dir == "" {
			return nil, false
		}
		rows, err := adapter.ReadFile(ctx, x.repo, ref.File, ref.Start, ref.End)
		if err != nil || len(rows) != ref.End-ref.Start+1 {
			return nil, false
		}
		for _, v := range rows {
			lines = append(lines, v.Text)
		}
	}
	if readDigest(id, ref.File, ref.Start, lines) != strings.TrimPrefix(ref.Hash, "sha256:") {
		return nil, false
	}
	return lines, true
}

func overlaps(a, b Step) bool { return a.File == b.File && a.Line <= b.End && b.Line <= a.End }

// An intersection can locate a follow-up, but it cannot prove a multi-line
// declaration when the verb, path, or other half is outside the receipt.
func coversSite(read, site Step) bool {
	return read.Kind == "read" && read.ID != "" && read.ReadID != "" &&
		read.File == site.File && read.Line <= site.Line && read.End >= site.End
}

// The SDK verified the content digest when issuing, then replaying, the
// receipt. Persist only the locator, digest and a safe structural description.
func (r *sdkRun) convert(ctx context.Context, job sdkJob, p TaskReport, report sdk.Report) (Source, error) {
	x := r.indexes[job.repo]
	s := Source{ID: "S-" + signature([]string{p.ID, p.Repo, job.entry, job.via})[:20], Repo: p.Repo, URL: x.repo.URL, Commit: p.Commit, Time: x.repo.Time, Entry: job.entry}
	if len(report.Findings) == 0 || len(report.Sources) == 0 {
		return Source{}, errSDKOutput
	}
	locations := map[string]string{}
	materials := map[string]string{}
	for _, group := range []struct {
		name  string
		items []sdk.Finding
	}{
		{"发现", report.Findings}, {"外部调用", report.ExternalCalls}, {"配置", report.ConfigurationRefs},
	} {
		for _, finding := range group.items {
			text := strings.TrimSpace(finding.Text)
			if placeholder.MatchString(text) || text == "" || len(finding.Refs) == 0 || len(text) > 8192 || strings.Contains(text, "```") {
				return Source{}, errSDKOutput
			}
			var refs []string
			for _, id := range finding.Refs {
				if _, ok := locations[id]; !ok {
					ref, found := report.Sources[id]
					if err := resource.CheckPermission(ctx, p.Repo); err != nil {
						return Source{}, err
					}
					allow, deny := r.req.SDK.scope(p.Repo)
					if !found || !readID.MatchString(id) || !raa.Allowed(ref.File, allow, deny) {
						return Source{}, errSDKOutput
					}
					lines, ok := x.receipt(ctx, id, ref)
					if !ok {
						return Source{}, errSDKOutput
					}
					materials[id] = verificationText(ref.File, lines)
					where := fmt.Sprintf("%s L%d–%d", ref.File, ref.Start, ref.End)
					point := Step{File: ref.File, Line: ref.Start, End: ref.End, Kind: "read", Detail: "本次读取已复核 " + where, ReadID: id, Digest: ref.Hash, Note: "读取回执核实位置与内容，判断语义需人工核对"}
					for _, fn := range x.funcs {
						if fn.filename == ref.File && fn.first <= ref.End && ref.Start <= fn.last {
							point.Function = fn.title()
							for _, st := range fn.src.Steps {
								if st.Line < point.Line || st.End > point.End {
									continue
								}
								if st.Kind == "if" || st.Kind == "throw" || st.Kind == "raise" || st.Kind == "return" || st.Kind == "resume" || st.Kind == "config" {
									point.Detail += fmt.Sprintf("，L%d %s", st.Line, st.Detail)
									if len(point.Detail) > 500 {
										break
									}
								}
							}
							break
						}
					}
					step := s.add(point)
					locations[id] = s.ID + "/" + step + " · " + where
				}
				if !slices.Contains(refs, locations[id]) {
					refs = append(refs, locations[id])
				}
			}
			eid := fmt.Sprintf("E-%s-%d", s.ID, len(r.out.Rows)+1)
			r.verifyFinding(p.Repo, eid, text, finding.Refs, materials)
			e := Evidence{ID: eid, Title: group.name + " · " + job.entry, Sources: []string{s.ID}, Detail: "固定提交读取依据 " + strings.Join(refs, "，")}
			r.out.Evidence = append(r.out.Evidence, e)
			if r.out.SummaryEvidence == "" {
				r.out.SummaryEvidence = e.ID
				r.out.Summary = text
			}
			r.out.Rows = append(r.out.Rows, Row{ID: "R-" + eid, Cells: map[string]string{"repo": p.Repo, "kind": group.name, "finding": text}, Evidence: map[string][]string{"*": {eid}}})
		}
	}
	for _, gap := range report.UnresolvedItems {
		if strings.TrimSpace(gap) != "" {
			r.out.Unknowns = append(r.out.Unknowns, p.Repo+" · "+gap)
		}
	}
	r.out.Sources = append(r.out.Sources, s)
	return s, nil
}

type routePoint struct {
	from, via     string
	origin, peer  string
	dest, witness Step
	reverse, weak bool
}

func (r *sdkRun) connect(job sdkJob, s Source) error {
	if len(job.routes) == 0 {
		return nil
	}
	e := Evidence{ID: "E-link-" + s.ID, Title: "补查依据 · " + job.via, Sources: []string{s.ID}}
	matched := make(map[string]bool)
	for _, route := range job.routes {
		if route.witness.File != "" && !slices.ContainsFunc(s.Steps, func(read Step) bool { return coversSite(read, route.witness) }) {
			continue
		}
		for _, read := range s.Steps {
			if !coversSite(read, route.dest) {
				continue
			}
			target := s.ID + "/" + read.ID
			matched[route.via] = true
			a, b := route.from, target
			if route.reverse {
				a, b = b, a
			}
			sid, _, _ := strings.Cut(route.from, "/")
			if !slices.Contains(e.Sources, sid) {
				e.Sources = append(e.Sources, sid)
			}
			detail := route.via + " 两端均有读取依据，实际运行绑定待核"
			if route.weak {
				detail = route.via + " 仅共享符号，未证明调用或传值"
			}
			link := Link{a, b, detail}
			if !slices.Contains(e.Links, link) {
				e.Links = append(e.Links, link)
			}
			if !route.weak && route.origin != "" && route.peer != "" {
				for _, prior := range r.out.Sources {
					if prior.ID != sid {
						continue
					}
					for _, previous := range prior.Steps {
						if previous.ID == strings.TrimPrefix(route.from, sid+"/") {
							r.verifiedReturns(&e, route, previous, read, a, b)
							break
						}
					}
				}
			}
			break
		}
	}
	for _, route := range job.routes {
		if !matched[route.via] {
			r.contractGap(s.Repo + " · " + route.via + " 未读取补查入口对应行段，跨仓关系无法核实")
		}
	}
	if len(e.Links) == 0 {
		return nil
	}
	e.Detail = fmt.Sprintf("已核对 %d 对读取位置。%s", len(e.Links), e.Links[0].Detail)
	r.out.Evidence = append(r.out.Evidence, e)
	r.out.Rows = append(r.out.Rows, Row{ID: "R-" + e.ID, Cells: map[string]string{"repo": s.Repo, "kind": "跨仓线索", "finding": e.Detail}, Evidence: map[string][]string{"*": {e.ID}}})
	return nil
}

// A second edge requires that the two actual reads include both a return
// inside the selected handler and the caller's receiving expression.
func (r *sdkRun) verifiedReturns(e *Evidence, route routePoint, old, fresh Step, from, to string) {
	g := r.graph
	client, provider := route.origin, route.peer
	if route.reverse {
		client, provider = provider, client
		old, fresh = fresh, old
	}
	ep := g.endpoints[client]
	if ep.Protocol != "grpc" && ep.Protocol != "http" && ep.Protocol != "thrift" {
		return
	}
	if slices.ContainsFunc(g.nodes[client].Steps, func(st Step) bool { return strings.Contains(st.Detail, "单向方法") }) {
		return
	}
	for _, call := range g.origins[client] {
		if call.call.resume == "" {
			continue
		}
		for _, resume := range call.fn.src.Steps {
			if resume.ID != call.call.resume || resume.Line < old.Line || resume.End > old.End || resume.File != old.File {
				continue
			}
			for _, fn := range g.handlers[provider] {
				for _, exit := range fn.src.Steps {
					if exit.Kind != "return" || exit.Line < fresh.Line || exit.End > fresh.End || exit.File != fresh.File {
						continue
					}
					l := Link{From: to, To: from, Detail: fmt.Sprintf("%s 返回候选 %s L%d → %s L%d，%s，实际分派及响应待核", ep.label(), exit.Function, exit.Line, resume.Function, resume.Line, resume.Detail)}
					if !slices.Contains(e.Links, l) {
						e.Links = append(e.Links, l)
					}
				}
			}
		}
	}
}

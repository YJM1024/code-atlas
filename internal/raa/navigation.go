package raa

import (
	"bufio"
	"bytes"
	"codeatlas/internal/semantic"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"regexp"
	"strings"
)

// Navigation delivers candidate locations only. The sole source of authoritative
// references remains a separate, scoped read through Workspace.Call.
type Navigation struct {
	Graph                *semantic.Index
	work                 *Workspace
	entries              map[string][]record
	parsed               map[string]bool
	python, script, base string
}
type record struct {
	First, Last int
	Kind, Name  string
}

func (r *record) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &[4]any{&r.First, &r.Last, &r.Kind, &r.Name})
}

var grammar = regexp.MustCompile(`(?i)\.(c|cc|cpp|cxx|h|hpp|go|rs|java|jsx?|cjs|mjs|tsx?|rb|py)$`)
var configRX = regexp.MustCompile(`(?i)config|setting|env|default|property|flag|option|\.get\(|\.ya?ml|\.toml|\.properties`)
var protocolRX = regexp.MustCompile(`(?i)route|path|http|controller|listener|handler|client|rpc|endpoint|topic|subscribe|service|request|message|command|channel|url|mapping|operation|query|mutation|/`)
var verbs = map[string]bool{"find_symbol": true, "find_callers": true, "find_implementations": true, "trace_dataflow": true, "trace_return": true, "resolve_config": true, "resolve_endpoint": true, "inspect_diff": true}

func (w *Workspace) Navigate(python, script, base string) *Navigation {
	return &Navigation{work: w, entries: map[string][]record{}, parsed: map[string]bool{}, python: python, script: script, base: base}
}

func (n *Navigation) parse(files []string, maxBytes int) error {
	w := n.work
	var batch bytes.Buffer
	var names []string
	for _, f := range files {
		if !grammar.MatchString(f) || n.parsed[f] || len(w.cache[f]) == 0 {
			continue
		}
		body := strings.Join(w.cache[f], "\n")
		if len(body) > maxBytes-batch.Len() {
			continue
		}
		if err := json.NewEncoder(&batch).Encode([2]string{f, body}); err != nil {
			return err
		}
		names = append(names, f)
		if len(names) >= 512 {
			break
		}
	}
	if len(names) == 0 {
		return nil
	}
	cmd := exec.CommandContext(w.ctx, n.python, "-I", "-B", n.script)
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	cmd.Stdin = &batch
	output, e := cmd.Output()
	if e != nil {
		return errors.New("parser unavailable")
	}
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(make([]byte, 4096), 16<<20)
	for _, f := range names {
		var rows []record
		if !scanner.Scan() || json.Unmarshal(scanner.Bytes(), &rows) != nil || rows == nil {
			return errors.New("incomplete syntax index")
		}
		n.entries[f] = rows
		n.parsed[f] = true
	}
	return scanner.Err()
}
func (n *Navigation) Prepare() error {
	w := n.work
	var files []string
	for _, f := range w.files {
		if source.MatchString(f) {
			files = append(files, f)
		}
	}
	if err := w.load(files); err != nil {
		return err
	}
	w.indexed = true
	// Bounded initial pass. Parse additional matches lazily.
	return n.parse(files, 2<<20)
}
func (n *Navigation) diff(rx *regexp.Regexp) string {
	if !commitID.MatchString(n.base) {
		return "baseline unavailable"
	}
	w := n.work
	b, err := w.git("diff", "--no-ext-diff", "--no-textconv", "--name-only", "-z", n.base, w.Req.Commit, "--").Output()
	if err != nil {
		return "diff unavailable"
	}
	var lines []string
	for _, f := range strings.Split(string(b), "\x00") {
		if w.allowed(f) && rx.MatchString(f) {
			lines = append(lines, f)
		}
	}
	return strings.Join(lines, "\n")
}

func (n *Navigation) lookup(in Input, rx *regexp.Regexp) (string, error) {
	w := n.work
	if in.Action == "inspect_diff" {
		return n.diff(rx), nil
	}
	var names []string
	matches := map[string][]int{}
	for _, f := range w.files {
		if !w.active() {
			return "", errors.New("inactive")
		}
		if in.File != "" && f != in.File {
			continue
		}
		count := 0
		for i, line := range w.cache[f] {
			if !rx.MatchString(line) {
				continue
			}
			matches[f] = append(matches[f], i+1)
			count++
			if count >= 70 {
				break
			}
		}
		if count > 0 {
			names = append(names, f)
		}
		if len(names) >= 80 {
			break
		}
	}
	if e := n.parse(names, 3<<20); e != nil {
		return "", e
	}
	hits := n.structured(in)
	for _, f := range names {
		rows := n.entries[f]
		seen := map[int]bool{}
		add := func(lo, hi int, kind, label string) {
			if seen[lo] || lo < 1 || lo > len(w.cache[f]) || len(seen) >= 7 {
				return
			}
			seen[lo] = true
			hits = append(hits, fmt.Sprintf("%s:%d-%d %s %.90s | %.150s", f, lo, hi, kind, label, strings.TrimSpace(w.cache[f][lo-1])))
		}
		for _, line := range matches[f] {
			if len(seen) >= 7 {
				break
			}
			var parent record
			var nodes []record
			for _, r := range rows {
				if r.First > line {
					break
				}
				if r.Last < line {
					continue
				}
				if r.Kind == "def" {
					parent = r
				} else {
					nodes = append(nodes, r)
				}
			}
			label := parent.Name
			switch in.Action {
			case "find_symbol", "find_implementations":
				if parent.Kind != "" && (rx.MatchString(label) || line == parent.First) {
					add(parent.First, parent.Last, "def", label)
				}
			case "resolve_endpoint", "resolve_config":
				filter := protocolRX
				if in.Action == "resolve_config" {
					filter = configRX
				}
				if filter.MatchString(path.Base(f) + " " + w.cache[f][line-1]) {
					add(line, line, "candidate", label)
				}
			default:
				for _, r := range nodes {
					if in.Action == "find_callers" && r.Kind != "call" {
						continue
					}
					if in.Action == "trace_return" && r.Kind != "return" && r.Kind != "call" {
						continue
					}
					add(r.First, r.Last, r.Kind, label+" -> "+r.Name)
				}
				if in.Action == "trace_return" && parent.Kind != "" && rx.MatchString(label) {
					for _, r := range rows {
						if r.Kind == "return" && r.First >= parent.First && r.Last <= parent.Last {
							add(r.First, r.Last, "exit", label)
						}
					}
				}
			}
		}
		if len(hits) >= 45 {
			break
		}
	}
	return strings.Join(hits, "\n"), nil
}
func (n *Navigation) Call(in Input) (string, error) {
	w := n.work
	if !verbs[in.Action] {
		return w.Call(in)
	}
	if !w.active() || w.calls >= w.Req.MaxTools || w.used >= w.Req.MaxBytes {
		return "", errors.New("inactive")
	}
	w.calls++
	ev := Event{N: w.calls, Action: in.Action, Status: "ok"}
	var out string
	if len(in.Query) > 200 || in.Query == "" && in.Action != "inspect_diff" {
		ev.Status = "invalid_pattern"
	} else if rx, e := regexp.Compile("(?i)" + in.Query); e != nil {
		ev.Status = "invalid_pattern"
	} else {
		out, e = n.lookup(in, rx)
		if e != nil {
			return "", e
		}
		if out == "" {
			ev.Status = "no_candidate_in_bounded_index"
		}
	}
	limit := min(4800, w.Req.MaxBytes-w.used)
	if len(out) > limit {
		out = out[:limit]
		out = out[:max(0, strings.LastIndex(out, "\n"))]
		ev.Status = "truncated"
	}
	w.used += len(out)
	ev.Bytes = len(out)
	ev.Hash = fmt.Sprintf("%x", sha256.Sum256([]byte(out)))
	if !w.active() {
		return "", errors.New("inactive")
	}
	if err := json.NewEncoder(w.receipt).Encode(ev); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s | remaining calls=%d bytes=%d | bounded navigation only, not evidence\n", ev.Status, w.Req.MaxTools-w.calls, w.Req.MaxBytes-w.used) + out, nil
}

// Reconstruct the exact redacted receipt from the immutable blob snapshot.
func (w *Workspace) ValidateRead(ev Event) bool {
	if !w.active() || ev.Action != "read" || ev.Start < 1 || ev.End < ev.Start || !w.allowed(ev.File) || ev.End > len(w.cache[ev.File]) {
		return false
	}
	var raw strings.Builder
	fmt.Fprintf(&raw, "r%d %s\n", ev.N, ev.File)
	for i := ev.Start; i <= ev.End; i++ {
		fmt.Fprintf(&raw, "%d %s\n", i, w.cache[ev.File][i-1])
	}
	return raw.Len() == ev.Bytes && fmt.Sprintf("%x", sha256.Sum256([]byte(raw.String()))) == ev.Hash
}

// Allowed applies the same scope and sensitive-path rules as the read tool.
func Allowed(name string, allow, deny []string) bool {
	return (&Workspace{Req: Request{Allow: allow, Deny: deny}}).allowed(name)
}

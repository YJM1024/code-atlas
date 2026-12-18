// Package raa implements the read-only tools for the single-repository trial.
package raa

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Request struct {
	Repo, Commit, Question, Model, Effort string
	Hints, Allow, Deny                    []string
	MaxBytes, MaxTools, Seconds           int
}
type Input struct {
	Action string `json:"action"`
	Query  string `json:"query"`
	File   string `json:"file"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
}
type Event struct {
	N      int    `json:"n"`
	Action string `json:"action"`
	Status string `json:"status"`
	File   string `json:"file,omitempty"`
	Start  int    `json:"start,omitempty"`
	End    int    `json:"end,omitempty"`
	Bytes  int    `json:"bytes"`
	Hash   string `json:"hash,omitempty"`
}
type Workspace struct {
	Req         Request
	ctx         context.Context
	dir         string
	receipt     io.Writer
	revoked     string
	files       []string
	ids         map[string]string
	cache       map[string][]string
	calls, used int
	indexed     bool
}

var commitID = regexp.MustCompile("^[a-f0-9]{40}$")
var source = regexp.MustCompile(`(?i)\.(c|cc|cpp|h|hpp|py|go|java|kt|kts|rs|cs|swift|rb|php|scala|mjs|jsx?|tsx?|vue|thrift|properties|ya?ml|toml|sql|graphql|gql|proto|gradle|xml|conf|sh|lua|exs?|dart|zig|clj|r|erl|m|mm|hs|cjs|md)$`)
var sensitive = regexp.MustCompile(`(?i)(^|/)(\.git|\.env[^/]*|\.codex|\.agents|secrets?|credentials?|\.ssh)(/|\.|$)`)
var protected = regexp.MustCompile(`(?i)sk-[A-Za-z0-9_-]{20,}|-----BEGIN [A-Z ]*PRIVATE KEY|(?:password|api_key|secret_key)\s*[:=]\s*["'][^"']{6,}["']`)

func valid(name string) bool {
	return name != "" && !path.IsAbs(name) && path.Clean(name) == name && name != ".." && !strings.HasPrefix(name, "../") && !strings.ContainsAny(name, "\\\n\r\t\x00") && utf8.ValidString(name)
}
func matches(name string, roots []string) bool {
	for _, base := range roots {
		if base == "." || name == base || strings.HasPrefix(name, base+"/") {
			return true
		}
	}
	return false
}
func (w *Workspace) allowed(name string) bool {
	return valid(name) && matches(name, w.Req.Allow) && !matches(name, w.Req.Deny) && !sensitive.MatchString(name)
}
func (w *Workspace) active() bool {
	if w.ctx.Err() != nil {
		return false
	}
	if w.revoked == "" {
		return true
	}
	_, err := os.Stat(w.revoked)
	return os.IsNotExist(err)
}
func (w *Workspace) git(args ...string) *exec.Cmd {
	c := exec.CommandContext(w.ctx, "git", append([]string{"--git-dir=" + w.dir, "--no-replace-objects"}, args...)...)
	c.Env = []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1"}
	return c
}
func Open(ctx context.Context, dir string, r Request, log io.Writer, revoke string) (*Workspace, error) {
	if !commitID.MatchString(r.Commit) || len(r.Allow) == 0 || r.Repo == "" || r.MaxBytes < 1 || r.MaxTools < 1 || r.Seconds < 1 {
		return nil, errors.New("invalid task")
	}
	for _, roots := range [][]string{r.Allow, r.Deny} {
		for _, p := range roots {
			if !valid(p) {
				return nil, errors.New("invalid scope")
			}
		}
	}
	w := &Workspace{ctx: ctx, dir: dir, Req: r, receipt: log, revoked: revoke, ids: map[string]string{}, cache: map[string][]string{}}
	if !w.active() {
		return nil, errors.New("inactive")
	}
	data, err := w.git("ls-tree", "-rz", "--full-tree", r.Commit).Output()
	if err != nil {
		return nil, err
	}
	for _, raw := range bytes.Split(data, []byte{0}) {
		meta, name, ok := strings.Cut(string(raw), "\t")
		if !ok || !w.allowed(name) {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) == 3 && strings.HasPrefix(fields[0], "100") && fields[1] == "blob" && commitID.MatchString(fields[2]) {
			w.files = append(w.files, name)
			w.ids[name] = fields[2]
		}
	}
	// Lower priority for generated, documentation, sample and test code, but keep it available.
	rank := regexp.MustCompile(`(?i)([/.@_-]|^)(vendor|dist|third_party|tests?|examples?|docs?|samples?|fixtures?|mock|generated|node_modules)([/.@_-]|$)`)
	sort.SliceStable(w.files, func(i, j int) bool { return !rank.MatchString(w.files[i]) && rank.MatchString(w.files[j]) })
	return w, nil
}

// Request only allowed Git blobs. No checkout, shell, filters or target project hooks.
func (w *Workspace) load(names []string) error {
	var input strings.Builder
	var need []string
	for _, name := range names {
		if _, ok := w.cache[name]; ok {
			continue
		}
		if !w.allowed(name) || w.ids[name] == "" || !w.active() {
			return errors.New("denied")
		}
		need = append(need, name)
		input.WriteString(w.ids[name] + "\n")
	}
	if len(need) == 0 {
		return nil
	}
	cmd := w.git("cat-file", "--batch")
	cmd.Stdin = strings.NewReader(input.String())
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	b := bufio.NewReader(pipe)
	var size int
	for _, name := range need {
		if !w.active() {
			return errors.New("revoked")
		}
		head, e := b.ReadString('\n')
		fs := strings.Fields(head)
		if e != nil || len(fs) != 3 || fs[0] != w.ids[name] || fs[1] != "blob" {
			return errors.New("invalid blob")
		}
		n, e := strconv.Atoi(fs[2])
		if e != nil || n < 0 || n > 2<<20 {
			if e != nil || n < 0 {
				return errors.New("invalid size")
			}
			if _, e = io.CopyN(io.Discard, b, int64(n)+1); e != nil {
				return e
			}
			w.cache[name] = nil
			continue
		}
		size += n
		if size > 96<<20 {
			return errors.New("index limit")
		}
		raw := make([]byte, n+1)
		if _, err = io.ReadFull(b, raw); err != nil {
			return err
		}
		if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
			w.cache[name] = nil
			continue
		}
		lines := strings.Split(strings.TrimSuffix(string(raw[:n]), "\n"), "\n")
		for i, l := range lines {
			lines[i] = VisibleLine(l)
		}
		w.cache[name] = lines
	}
	return cmd.Wait()
}

func (w *Workspace) Call(in Input) (string, error) {
	if !w.active() {
		return "", errors.New("inactive")
	}
	if w.calls >= w.Req.MaxTools || w.used >= w.Req.MaxBytes {
		return "", errors.New("budget exhausted")
	}
	w.calls++
	ev := Event{N: w.calls, Action: in.Action, Status: "ok"}
	limit := min(7400, w.Req.MaxBytes-w.used)
	var out strings.Builder
	write := func(s string) bool {
		if out.Len()+len(s) > limit {
			ev.Status = "truncated"
			return false
		}
		out.WriteString(s)
		return true
	}
	switch in.Action {
	case "read":
		if !w.allowed(in.File) || w.ids[in.File] == "" || in.Start < 1 || in.End < in.Start {
			ev.Status = "invalid_read"
			break
		}
		if err := w.load([]string{in.File}); err != nil {
			return "", err
		}
		lines := w.cache[in.File]
		if len(lines) < in.Start {
			ev.Status = "unavailable"
			break
		}
		ev.File = in.File
		ev.Start = in.Start
		if !write(fmt.Sprintf("r%d %s\n", w.calls, in.File)) {
			break
		}
		for i := in.Start; i <= min(in.End, len(lines)); i++ {
			if !write(fmt.Sprintf("%d %s\n", i, lines[i-1])) {
				break
			}
			ev.End = i
		}
	case "files", "search":
		if len(in.Query) > 200 {
			ev.Status = "invalid_pattern"
			break
		}
		rx, err := regexp.Compile("(?i)" + in.Query)
		if err != nil {
			ev.Status = "invalid_pattern"
			break
		}
		if in.Action == "search" && !w.indexed {
			var names []string
			for _, f := range w.files {
				if source.MatchString(f) {
					names = append(names, f)
				}
			}
			if err := w.load(names); err != nil {
				return "", err
			}
			w.indexed = true
		}
		hits := 0
	outer:
		for _, name := range w.files {
			if !w.active() {
				return "", errors.New("inactive")
			}
			if in.Action == "files" {
				if rx.MatchString(name) && !write(name+"\n") {
					break
				}
				continue
			}
			if !source.MatchString(name) {
				continue
			}
			perFile := 0
			for i, s := range w.cache[name] {
				if !rx.MatchString(s) {
					continue
				}
				if hits >= 32 {
					ev.Status = "truncated"
					break outer
				}
				if perFile >= 6 {
					ev.Status = "truncated"
					break
				}
				if !write(fmt.Sprintf("%s:%d %.175s\n", name, i+1, strings.TrimSpace(s))) {
					break outer
				}
				perFile++
				hits++
			}
		}
		if out.Len() == 0 {
			ev.Status = "no_match_in_index"
		}
	default:
		ev.Action = "invalid"
		ev.Status = "unknown_tool"
	}
	if !w.active() {
		return "", errors.New("inactive")
	}
	ev.Bytes = out.Len()
	w.used += ev.Bytes
	ev.Hash = fmt.Sprintf("%x", sha256.Sum256([]byte(out.String())))
	if err := json.NewEncoder(w.receipt).Encode(ev); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s | remaining calls=%d bytes=%d\n", ev.Status, w.Req.MaxTools-w.calls, w.Req.MaxBytes-w.used) + out.String(), nil
}
func (w *Workspace) Check() error {
	if !w.active() {
		return errors.New("inactive")
	}
	return nil
}

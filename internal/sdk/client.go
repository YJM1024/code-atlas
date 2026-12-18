package sdk

import (
	"bufio"
	"bytes"
	"codeatlas/internal/raa"
	"codeatlas/internal/resource"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type incoming struct {
	Kind   string
	Tool   raa.Input
	Model  string
	Usage  Usage
	Answer json.RawMessage
}
type resultData struct {
	Findings          []Finding
	ExternalCalls     []Finding
	ConfigurationRefs []Finding
	DiscoveredTargets []string
	UnresolvedItems   []string
}
type limits struct {
	tools, bytes, seconds, turns int
	cost                         float64
}

func (c *Client) limits(t Task) (limits, error) {
	l := limits{c.MaxTools, c.MaxBytes, c.Seconds, 10, c.MaxCost}
	if l.tools == 0 {
		l.tools = 32
	}
	if l.bytes == 0 {
		l.bytes = 80000
	}
	if l.seconds == 0 {
		l.seconds = 150
	}
	if l.cost == 0 {
		l.cost = .20
	}
	if t.MaxCost > 0 {
		l.cost = min(l.cost, t.MaxCost)
	}
	if l.tools > 32 {
		l.turns = 14
	}
	if l.tools < 1 || l.tools > 64 || l.bytes < 1 || l.bytes > 192000 || l.seconds < 1 || l.seconds > 600 || math.IsInf(l.cost, 0) || math.IsNaN(l.cost) || l.cost <= 0 || math.IsNaN(t.MaxCost) || t.MaxCost < 0 {
		return l, ErrBudget
	}
	return l, nil
}
func charge(u Usage) (float64, error) {
	if u.Input < 1 || u.Output < 0 || u.Input > 1000000 || u.Output > 1000000 || u.Cached < 0 || u.Write < 0 || u.Cached > u.Input || u.Write > u.Input-u.Cached || u.Reasoning < 0 || u.Reasoning > u.Output {
		return 0, ErrInvalid
	}
	return (2*float64(u.Input-u.Cached-u.Write) + .1*float64(u.Cached) + 2.5*float64(u.Write) + 10*float64(u.Output)) / 1e6, nil
}

var secret = regexp.MustCompile(`(?i)sk-[a-z0-9_-]{20,}|-----BEGIN [A-Z ]*PRIVATE KEY|(?:password|api_key|secret_key)\s*[:=]\s*["'][^"']{6,}["']`)

func checkAnswer(raw []byte, r *Report) error {
	var a resultData
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if secret.Match(raw) || len(raw) > 96000 || decoder.Decode(&a) != nil || a.Findings == nil || a.ExternalCalls == nil || a.ConfigurationRefs == nil || a.UnresolvedItems == nil || a.DiscoveredTargets == nil {
		return ErrInvalid
	}
	if len(a.Findings)+len(a.ExternalCalls)+len(a.ConfigurationRefs)+len(a.UnresolvedItems) == 0 {
		return ErrInvalid
	}
	for _, group := range [][]Finding{a.Findings, a.ExternalCalls, a.ConfigurationRefs} {
		for _, f := range group {
			if strings.TrimSpace(f.Text) == "" || secret.MatchString(f.Text) || len(f.Refs) == 0 {
				return ErrInvalid
			}
			for _, id := range f.Refs {
				if _, ok := r.Sources[id]; !ok {
					return ErrInvalid
				}
			}
		}
	}
	for _, group := range [][]string{a.DiscoveredTargets, a.UnresolvedItems} {
		for _, s := range group {
			if strings.TrimSpace(s) == "" || secret.MatchString(s) {
				return ErrInvalid
			}
		}
	}
	r.Findings = a.Findings
	r.ExternalCalls = a.ExternalCalls
	r.ConfigurationRefs = a.ConfigurationRefs
	r.UnresolvedItems = a.UnresolvedItems
	r.DiscoveredTargets = a.DiscoveredTargets
	return nil
}
func (c *Client) Analyze(parent context.Context, repo resource.Repo, t Task, notify func(Event)) (r Report, err error) {
	l, err := c.limits(t)
	if err != nil {
		return r, err
	}
	if strings.TrimSpace(t.Question) == "" || !filepath.IsAbs(c.Worker) || !filepath.IsAbs(c.Python) {
		return r, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(l.seconds)*time.Second)
	defer cancel()
	emit := func(stage, action, status string) {
		ev := Event{stage, action, status, r.Calls, r.Bytes, r.Turns, r.Tokens, r.Cost}
		r.Events = append(r.Events, ev)
		if notify != nil {
			notify(ev)
		}
	}
	check := func() error { _, e := resource.PinnedObjects(ctx, repo); return e }
	defer func() {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if err != nil {
			r.Findings = nil
			r.ConfigurationRefs = nil
			r.ExternalCalls = nil
			r.Sources = nil
			r.UnresolvedItems = nil
			r.DiscoveredTargets = nil
			r.Observations = nil
			emit("failed", "finish", Code(err))
		}
	}()
	dir, err := resource.PinnedObjects(ctx, repo)
	if err != nil {
		return r, err
	}
	key := os.Getenv("OPENAI_API_KEY")
	if key == "" {
		return r, ErrProvider
	}
	if t.Allow == nil {
		t.Allow = []string{"."}
	}
	var log bytes.Buffer
	req := raa.Request{Repo: repo.ID, Commit: repo.Commit, Allow: t.Allow, Deny: t.Deny, MaxTools: l.tools, MaxBytes: l.bytes, Seconds: l.seconds}
	if len(t.Allow) == 0 {
		return r, resource.ErrDenied
	}
	w, e := raa.Open(ctx, dir, req, &log, "")
	if e != nil {
		return r, resource.ErrVersion
	}
	nav := w.Navigate(c.Python, filepath.Join(filepath.Dir(c.Worker), "syntax.py"), t.BaseCommit)
	if !c.TextOnly {
		nav.Graph = t.Graph
		emit("index", "syntax", "running")
		if err = nav.Prepare(); err != nil {
			return r, resource.ErrUnavailable
		}
	}
	if err = check(); err != nil {
		return r, err
	}
	goal := map[string]any{"task": t, "repo": repo.ID, "commit": repo.Commit, "maxTools": l.tools, "maxBytes": l.bytes, "maxTurns": l.turns}
	b, _ := json.Marshal(goal)
	if len(b) > 32000 || secret.Match(b) {
		return r, resource.ErrDenied
	}
	temp, err := os.MkdirTemp("", "atlas-worker-")
	if err != nil {
		return r, resource.ErrUnavailable
	}
	defer os.Remove(temp)
	proc := exec.CommandContext(ctx, c.Python, "-I", "-B", c.Worker)
	proc.Dir = temp
	proc.Env = []string{"HOME=" + temp, "TMPDIR=" + temp, "PATH=/usr/bin:/bin", "OPENAI_API_KEY=" + key}
	pipe, e := proc.StdinPipe()
	if e != nil {
		return r, resource.ErrUnavailable
	}
	stdout, e := proc.StdoutPipe()
	if e != nil {
		return r, resource.ErrUnavailable
	}
	if e = proc.Start(); e != nil {
		return r, resource.ErrUnavailable
	}
	defer func() {
		pipe.Close()
		if proc.ProcessState == nil {
			proc.Process.Kill()
			proc.Wait()
		}
	}()
	enc := json.NewEncoder(pipe)
	if enc.Encode(map[string]any{"goal": goal, "navigation": !c.TextOnly, "turns": l.turns}) != nil {
		return r, ErrProvider
	}
	read := bufio.NewScanner(stdout)
	read.Buffer(make([]byte, 2048), 1<<20)
	r.Sources = map[string]Receipt{}
	spent := 0.0
	step := min(16, l.tools)
	lastRead := 0
	outstanding, final := false, false
	used := map[raa.Input]bool{}
	duplicates := 0
	emit("analysis", "start", "running")
	for read.Scan() {
		if err = check(); err != nil {
			return r, err
		}
		var msg incoming
		if json.Unmarshal(read.Bytes(), &msg) != nil {
			return r, ErrInvalid
		}
		response := map[string]any{}
		switch msg.Kind {
		case "permit":
			if outstanding || r.Turns >= l.turns || spent >= l.cost {
				return r, ErrBudget
			}
			// Reserve a completion allowance; the service returns actual tokens after the call.
			if spent+0.027 > l.cost {
				return r, ErrBudget
			}
			outstanding = true
		case "usage":
			if !outstanding {
				return r, ErrInvalid
			}
			outstanding = false
			u := msg.Usage
			cost, e := charge(u)
			if e != nil {
				return r, e
			}
			spent += cost
			total := spent
			r.Cost = &total
			r.Turns++
			r.Tokens += u.Input + u.Output
			r.Usage = append(r.Usage, u)
			if msg.Model != "gpt-6.2-sol" && !strings.HasPrefix(msg.Model, "gpt-6.2-sol-") {
				return r, ErrProvider
			}
			if spent > l.cost {
				return r, ErrBudget
			}
			final = final || r.Turns >= l.turns-1 || l.cost-spent < .060
			emit("analysis", "model", "ok")
		case "tool":
			if outstanding || r.Turns == 0 {
				return r, ErrInvalid
			}
			if r.Calls >= step || r.Bytes >= l.bytes || duplicates >= 3 {
				response["body"] = "stop: observation budget exhausted, finalize"
				final = true
				break
			}
			if used[msg.Tool] {
				duplicates++
			} else {
				duplicates = 0
			}
			used[msg.Tool] = true
			var body string
			var e error
			log.Reset()
			if c.TextOnly {
				body, e = w.Call(msg.Tool)
			} else {
				body, e = nav.Call(msg.Tool)
			}
			if e != nil {
				return r, resource.ErrUnavailable
			}
			if err = check(); err != nil {
				return r, err
			}
			var ev raa.Event
			if json.Unmarshal(log.Bytes(), &ev) != nil || ev.N != r.Calls+1 {
				return r, ErrInvalid
			}
			r.Calls++
			r.Bytes += ev.Bytes
			r.Observations = append(r.Observations, ev)
			if ev.Action == "read" && ev.End > 0 {
				if !w.ValidateRead(ev) {
					return r, ErrInvalid
				}
				r.Sources[fmt.Sprintf("r%d", ev.N)] = Receipt{ev.File, ev.Start, ev.End, ev.Hash}
			}
			if r.Calls >= step && step < l.tools && len(r.Sources) >= lastRead+2 && duplicates == 0 && !final {
				step = min(step*2, l.tools)
				lastRead = len(r.Sources)
			}
			final = final || r.Calls >= step || r.Bytes+256 >= l.bytes || duplicates >= 3
			response["body"] = body
			emit("analysis", ev.Action, ev.Status)
		case "answer":
			if outstanding || r.Turns < 1 {
				return r, ErrInvalid
			}
			emit("verify", "citations", "running")
			if e = checkAnswer(msg.Answer, &r); e != nil {
				return r, e
			}
			if e = check(); e != nil {
				return r, e
			}
			pipe.Close()
			if read.Scan() || read.Err() != nil || proc.Wait() != nil {
				return r, ErrInvalid
			}
			if e = check(); e != nil {
				return r, e
			}
			emit("done", "finish", "ok")
			return r, nil
		case "provider", "failure":
			return r, ErrProvider
		default:
			return r, ErrInvalid
		}
		if err = check(); err != nil {
			return r, err
		}
		response["final"] = final
		if enc.Encode(response) != nil {
			return r, ErrProvider
		}
	}
	return r, ErrProvider
}

// Package app owns the local workspace and the two workflow lifecycles.
package app

import (
	"codeatlas/internal/analysis"
	"codeatlas/internal/resource"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type Environment struct {
	InputFile
	InputDigest string          `json:"inputDigest,omitempty"`
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Revision    int             `json:"revision"`
	Repos       []resource.Repo `json:"repos"`
	Catalog     bool            `json:"catalog"`
}

type Question struct {
	ID       string   `json:"id"`
	Question string   `json:"question"`
	Entry    string   `json:"entry"`
	Group    string   `json:"group"`
	Hints    []string `json:"hints,omitempty"`
}
type Conclusion struct {
	InputKey   string          `json:"inputKey,omitempty"`
	ReusedFrom string          `json:"reusedFrom,omitempty"`
	ID         string          `json:"id"`
	Title      string          `json:"title"`
	Result     analysis.Result `json:"result"`
}
type Design struct {
	Question  string            `json:"question"`
	Entry     string            `json:"entry"`
	Inputs    map[string]string `json:"inputs,omitempty"`
	Hints     []string          `json:"hints,omitempty"`
	Questions []Question        `json:"questions,omitempty"`
	Group     string            `json:"group"`
	Columns   []string          `json:"columns"`
	MaxTasks  int               `json:"maxTasks"`
}
type Node struct {
	EnvironmentRevision int    `json:"environmentRevision,omitempty"`
	ID                  string `json:"id"`
	Version             int    `json:"version"`
	Stage               int    `json:"stage"`
	At                  string `json:"at"`
	Actor               string `json:"actor"`
	Reason              string `json:"reason"`
	Design              Design `json:"design"`
	Fact                string `json:"fact,omitempty"`
	Run                 string `json:"run,omitempty"`
}
type Run struct {
	Access      []resource.Access     `json:"access,omitempty"`
	TaskReports []analysis.TaskReport `json:"taskReports,omitempty"`
	BudgetUSD   float64               `json:"budgetUSD,omitempty"`
	ID          string                `json:"id"`
	Attempt     int                   `json:"attempt"`
	Status      string                `json:"status"`
	Message     string                `json:"message"`
	Started     string                `json:"started"`
	Finished    string                `json:"finished,omitempty"`
	Env         Environment           `json:"env"`
	Check       string                `json:"check,omitempty"`
}
type Requirement struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Children    []string `json:"children,omitempty"`
	Conclusions []string `json:"conclusions,omitempty"`
}
type Fact struct {
	ReviewItems  []ReviewItem              `json:"reviewItems,omitempty"`
	Conclusions  []Conclusion              `json:"conclusions"`
	Entities     map[string]EntityRevision `json:"entities"`
	ID           string                    `json:"id"`
	Version      int                       `json:"version"`
	Digest       string                    `json:"digest"`
	Node         string                    `json:"node"`
	At           string                    `json:"at"`
	Design       Design                    `json:"design"`
	Env          Environment               `json:"env"`
	Result       analysis.Result           `json:"result"`
	Issues       []string                  `json:"issues"`
	Base         string                    `json:"base"`
	Run          Run                       `json:"run"`
	Requirements []Requirement             `json:"requirements"`
	Versions     map[string]int            `json:"versions"`
	Refs         map[string]map[string]int `json:"refs"`
}
type Comment struct {
	ID       string `json:"id"`
	At       string `json:"at"`
	Fact     string `json:"fact"`
	Target   string `json:"target"`
	Text     string `json:"text"`
	Actor    string `json:"actor"`
	Resolved bool   `json:"resolved"`
}
type Event struct {
	Seq      int    `json:"seq"`
	At       string `json:"at"`
	Scenario string `json:"scenario"`
	Message  string `json:"message"`
}
type Check struct {
	ID       string      `json:"id"`
	Scenario string      `json:"scenario"`
	Base     string      `json:"base"`
	Status   string      `json:"status"`
	At       string      `json:"at"`
	Message  string      `json:"message"`
	Changes  []string    `json:"changes"`
	Run      string      `json:"run,omitempty"`
	Fact     string      `json:"fact,omitempty"`
	Env      Environment `json:"env"`
}
type Approval struct {
	Reviewed []string `json:"reviewed,omitempty"`
	Fact     string   `json:"fact"`
	Digest   string   `json:"digest"`
	Actor    string   `json:"actor"`
	At       string   `json:"at"`
	Version  int      `json:"version"`
}
type Scenario struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Env       string         `json:"env"`
	Revision  int            `json:"revision"`
	Version   int            `json:"version"`
	Stage     int            `json:"stage"`
	Design    Design         `json:"design"`
	Nodes     []Node         `json:"nodes"`
	Facts     []Fact         `json:"facts"`
	Comments  []Comment      `json:"comments"`
	Candidate string         `json:"candidate"`
	Baseline  string         `json:"baseline"`
	Published []string       `json:"published"`
	Approvals []Approval     `json:"approvals"`
	Run       *Run           `json:"run,omitempty"`
	Attempts  []Run          `json:"attempts"`
	Interval  int            `json:"interval"`
	Next      string         `json:"next,omitempty"`
	Versions  map[int]string `json:"versions"`
}
type State struct {
	AnalysisMode string            `json:"analysisMode,omitempty"`
	Repositories map[string]string `json:"repositories"`
	Envs         []Environment     `json:"envs"`
	Scenarios    []*Scenario       `json:"scenarios"`
	Checks       []*Check          `json:"checks"`
	Events       []Event           `json:"events"`
	Seq          int               `json:"seq"`
	Denied       []string          `json:"denied"`
}
type Action struct {
	Reviewed  []string     `json:"reviewed,omitempty"`
	Op        string       `json:"op"`
	RequestID string       `json:"requestId"`
	Scenario  string       `json:"scenario,omitempty"`
	Revision  int          `json:"revision,omitempty"`
	Name      string       `json:"name,omitempty"`
	Env       *Environment `json:"env,omitempty"`
	EnvID     string       `json:"envId,omitempty"`
	Design    *Design      `json:"design,omitempty"`
	Reason    string       `json:"reason,omitempty"`
	Stage     int          `json:"stage,omitempty"`
	Digest    string       `json:"digest,omitempty"`
	Fact      string       `json:"fact,omitempty"`
	Target    string       `json:"target,omitempty"`
	Text      string       `json:"text,omitempty"`
	Interval  int          `json:"interval,omitempty"`
	Check     string       `json:"check,omitempty"`
}
type Reply struct {
	Previews []Conclusion     `json:"previews,omitempty"`
	State    State            `json:"state"`
	ID       string           `json:"id,omitempty"`
	Preview  *analysis.Result `json:"preview,omitempty"`
	Replay   bool             `json:"replay,omitempty"`
}

func id(prefix string) string {
	b := make([]byte, 10)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return prefix + hex.EncodeToString(b)
}
func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func hash(x any) string {
	b, err := json.Marshal(x)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func clone[T any](value T) T {
	b, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	var result T
	if err = json.Unmarshal(b, &result); err != nil {
		panic(err)
	}
	return result
}
func (s *State) scenario(key string) *Scenario {
	for _, v := range s.Scenarios {
		if v.ID == key {
			return v
		}
	}
	return nil
}
func (s *State) env(key string) *Environment {
	for i, v := range s.Envs {
		if v.ID == key {
			return &s.Envs[i]
		}
	}
	return nil
}
func (s State) check(key string) *Check {
	for _, c := range s.Checks {
		if c.ID == key {
			return c
		}
	}
	return nil
}
func (s *State) event(sid, msg string) {
	s.Seq++
	s.Events = append(s.Events, Event{s.Seq, now(), sid, msg})
}
func (s *Scenario) fact(key string) *Fact {
	for i, v := range s.Facts {
		if v.ID == key {
			return &s.Facts[i]
		}
	}
	return nil
}
func (s *Scenario) enter(stage int, actor, why string) {
	s.Stage = stage
	node := Node{ID: fmt.Sprintf("N%02d", len(s.Nodes)+1), Version: s.Version, Stage: stage, Actor: actor, At: now(), Reason: why, Design: clone(s.Design)}
	if stage == 5 && s.Run != nil {
		node.Run = s.Run.ID
	}
	if stage == 6 {
		node.Fact = s.Candidate
	}
	if stage == 7 {
		node.Fact = s.Baseline
	}
	s.Nodes = append(s.Nodes, node)
}
func (s *Scenario) bump(status string) { s.Version++; s.Versions[s.Version] = status }
func invalid(s string) error           { return fmt.Errorf("%s", s) }
func blank(s string) bool              { return strings.TrimSpace(s) == "" }

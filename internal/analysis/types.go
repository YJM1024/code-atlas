// Package analysis turns read-only repository revisions into traceable claims.
package analysis

import (
	"codeatlas/internal/intel"
	"codeatlas/internal/resource"
	"context"
)

type Request struct {
	Cache      *intel.Cache `json:"-"`
	SDK        *SDKOptions
	QuestionID string
	Progress   func(TaskReport) error

	Repos         []resource.Repo
	Entry         string // repository ID to start with
	Question      string
	Inputs        map[string]string
	Hints         []string
	Catalog       bool // enable service catalog hints
	MaxTasks      int
	CatalogData   []byte
	MaxFiles      int
	MaxDepth      int
	EnvironmentID string
	Revision      int
	Model         Model
}
type Result struct {
	Insight         *Insight     `json:"insight,omitempty"`
	TaskReports     []TaskReport `json:"taskReports,omitempty"`
	ReviewRequired  bool         `json:"reviewRequired,omitempty"`
	SummaryEvidence string       `json:"summaryEvidence"`
	Summary         string       `json:"summary"`
	Columns         []Column     `json:"columns"`
	Rows            []Row        `json:"rows"`
	Evidence        []Evidence   `json:"evidence"`
	Sources         []Source     `json:"sources"`
	Unknowns        []string     `json:"unknowns"`
	Tasks           []string     `json:"tasks"`
	Engine          string       `json:"engine"`
	Metrics         Metrics      `json:"metrics"`
	Coverage        []string     `json:"coverage,omitempty"`
}
type Column struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Evidence []string `json:"evidence"`
}
type Row struct {
	ID       string              `json:"id"`
	Cells    map[string]string   `json:"cells"`
	Evidence map[string][]string `json:"evidence,omitempty"`
}
type Evidence struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Detail  string   `json:"detail"`
	Sources []string `json:"sources"`
	Links   []Link   `json:"links,omitempty"`
}
type Link struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Detail string `json:"detail"`
} // step refs as sourceID/stepID
type Source struct {
	URL    string `json:"url"`
	Time   string `json:"time"`
	ID     string `json:"id"`
	Repo   string `json:"repo"`
	Commit string `json:"commit"`
	Entry  string `json:"entry"`
	Steps  []Step `json:"steps"`
}
type Step struct {
	ReadID   string `json:"readId,omitempty"`
	Digest   string `json:"digest,omitempty"`
	Function string `json:"function"`
	Note     string `json:"note"`
	Parent   string `json:"parent,omitempty"`
	ID       string `json:"id"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	End      int    `json:"end"`
	Kind     string `json:"kind"`
	Detail   string `json:"detail"`
}

// AgentModel can request additional observations from the fixed set of
// in-scope traces. Its drafts cannot create or modify sources or links.
type AgentModel interface {
	Model
	Turn(context.Context, TurnRequest) (TurnResponse, error)
}
type TurnRequest struct {
	Instructions string            `json:"instructions"`
	Question     string            `json:"question"`
	Inputs       map[string]string `json:"inputs"`
	Round        int               `json:"round"`
	Remaining    int               `json:"remaining"`
	Observations []ToolResult      `json:"observations"`
}
type TurnResponse struct {
	Calls  []ToolCall `json:"calls,omitempty"`
	Answer *Answer    `json:"answer,omitempty"`
	Tokens *int       `json:"tokens,omitempty"`
	Cost   *float64   `json:"cost,omitempty"`
}
type ToolCall struct {
	Tool  string `json:"tool"`
	Repo  string `json:"repo"`
	Query string `json:"query"`
}
type ToolResult struct {
	Call ToolCall `json:"call"`
	Data string   `json:"data"`
}
type Answer struct {
	Summary         string   `json:"summary"`
	SummaryEvidence string   `json:"summaryEvidence"`
	Columns         []Column `json:"columns"`
	Rows            []Row    `json:"rows"`
	Unknowns        []string `json:"unknowns,omitempty"`
}
